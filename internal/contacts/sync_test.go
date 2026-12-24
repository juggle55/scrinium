package contacts

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/davstore/storetest"
)

type bench struct {
	*storetest.Bench
	store *Store
}

// newBench syncs contacts and the calendar.
func newBench(t *testing.T, address string) *bench {
	t.Helper()
	b := storetest.New(t, address, Kind, calendar.Kind)
	return &bench{b, NewStore(b.Store)}
}

// names returns the contacts of a user in address books that begin with Only.
func (b *bench) names(userID int64) string {
	b.T.Helper()
	rows, err := b.DB.Query(`SELECT k.name FROM contacts k JOIN dav_collections c ON c.id = k.collection_id
		WHERE c.user_id = ? AND c.name LIKE ? || '%' ORDER BY k.name`, userID, b.Only)
	if err != nil {
		b.T.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			b.T.Fatal(err)
		}
		out = append(out, name)
	}
	return strings.Join(out, ",")
}

// waitFor syncs until there are these contacts.
func (b *bench) waitFor(want string) {
	b.T.Helper()
	b.Now(1)
	defer func() {
		if b.T.Failed() {
			b.T.Logf("contacts %.300q", b.names(1))
		}
	}()
	b.Wait("want "+want, func() bool { return b.names(1) == want && b.Status(1).State == davstore.Idle })
}

func (b *bench) books(userID int64) []AddressBook {
	b.T.Helper()
	list, err := b.store.AddressBooks(context.Background(), userID)
	if err != nil {
		b.T.Fatal(err)
	}
	return slices.DeleteFunc(list, func(a AddressBook) bool { return !strings.HasPrefix(a.Name, b.Only) })
}

func photo(size int) string {
	data := make([]byte, size)
	copy(data, "\xff\xd8\xff\xe0")
	return "PHOTO;ENCODING=b;TYPE=JPEG:" + base64.StdEncoding.EncodeToString(data)
}

func TestSyncOnRealServers(t *testing.T) {
	test := func(t *testing.T, s davtest.Server) {
		put := func(path, name, data string) {
			t.Helper()
			if status := s.Do(t, "PUT", path+name+".vcf", data); status != 201 && status != 204 {
				t.Fatalf("PUT: status %d", status)
			}
		}
		book := s.MakeAddressBook(t, "Contacts")
		put(book, "a", davtest.Contact("a", "Ada", "EMAIL;TYPE=HOME:ada@example.org", "EMAIL;TYPE=PREF:ada@work.example", "TEL:1", photo(2000)))
		put(book, "b", davtest.Contact("b", "Bo"))
		put(book, "g", davtest.Contact("g", "Group", "X-ADDRESSBOOKSERVER-KIND:group", "X-ADDRESSBOOKSERVER-MEMBER:urn:uuid:a"))
		b := newBench(t, s.URL.String())
		b.Only = "Contacts"
		b.Login(1, s.Username, s.Password)
		b.waitFor("Ada,Bo")
		if n := b.Count(`SELECT COUNT(*) FROM contacts WHERE name = 'Ada' AND has_photo AND phones = '["1"]'`); n != 1 {
			t.Error("the details of Ada are wrong")
		}
		b.Compare("first sync", s)

		put(book, "a", davtest.Contact("a", "Ada B", "EMAIL:new@example.org"))
		s.Do(t, "DELETE", book+"b.vcf", "")
		put(book, "c", davtest.Contact("c", "Cy"))
		b.waitFor("Ada B,Cy")
		if n := b.Count(`SELECT COUNT(*) FROM contact_emails WHERE addr = 'ada@example.org'`); n != 0 {
			t.Error("an old address is still there")
		}

		b.Exec(`UPDATE dav_collections SET sync_token = 'http://example.test/bad', seen_token = 'x'`)
		s.Do(t, "DELETE", book+"c.vcf", "")
		b.waitFor("Ada B")

		second := s.MakeAddressBook(t, "Contacts 2")
		put(second, "d", davtest.Contact("d", "Di"))
		b.waitFor("Ada B,Di")
		id := b.CollectionID("Contacts 2")
		rename := `<D:propertyupdate xmlns:D="DAV:"><D:set><D:prop><D:displayname>Contacts new</D:displayname></D:prop></D:set></D:propertyupdate>`
		if status := s.Do(t, "PROPPATCH", second, rename); status != 207 {
			t.Fatalf("PROPPATCH: status %d", status)
		}
		b.Now(1)
		if b.CollectionID("Contacts new") != id {
			t.Error("a renamed address book got a new id")
		}
		b.Compare("all changes", s)
		if got := b.books(1); len(got) != 2 || got[0].Contacts != 1 || got[1].Contacts != 1 || got[0].Unreadable+got[1].Unreadable != 0 {
			t.Errorf("address books %+v", got)
		}
		s.Do(t, "DELETE", second, "")
		b.waitFor("Ada B")
		if n := b.Count(`SELECT COUNT(*) FROM contact_words WHERE contact_words MATCH 'di'`); n != 0 {
			t.Error("the words of a deleted contact are still there")
		}
	}
	t.Run("Sim", func(t *testing.T) { test(t, davtest.NewSim(t).AsServer("alice")) })
	davtest.Each(t, "dave", func(t *testing.T, s davtest.Server) {
		test(t, s)
		if s.Name != "RustiCal" {
			return
		}
		for _, path := range []string{"/caldav", "/carddav"} {
			t.Run(path, func(t *testing.T) {
				book := s.MakeAddressBook(t, "Path "+path)
				if status := s.Do(t, "PUT", book+"a.vcf", davtest.Contact("a", "Ada")); status != 201 {
					t.Fatalf("PUT: status %d", status)
				}
				s.MakeCalendar(t, "Path "+path, "#aa3300", "VEVENT")
				b := newBench(t, s.URL.String()+path)
				b.Only = "Path " + path
				b.Login(1, s.Username, s.Password)
				b.waitFor("Ada")
				if n := b.Count(`SELECT COUNT(*) FROM dav_collections WHERE name = 'Path ` + path + `' AND kind = 'calendar'`); n != 1 {
					t.Errorf("%d calendars", n)
				}
			})
		}
	})
}

func TestLargePhotosOnRealServers(t *testing.T) {
	davtest.Each(t, "dave", func(t *testing.T, s davtest.Server) {
		const n, books = 200, 4
		picture := photo(1 << 20)
		var wg sync.WaitGroup
		for k := range books {
			book := s.MakeAddressBook(t, fmt.Sprint("Photos ", k))
			wg.Go(func() {
				var all strings.Builder
				for i := range n / books {
					name := fmt.Sprintf("photo-%d-%d", k, i)
					text := davtest.Contact(name, name, picture)
					if s.Name == "Radicale" {
						// It is slow with single ones, but also takes a whole address
						// book at once, which is not standard CardDAV.
						all.WriteString(text)
					} else if status := s.Do(t, "PUT", book+name+".vcf", text); status != 201 {
						t.Errorf("PUT: status %d", status)
						return
					}
				}
				if all.Len() > 0 {
					if status := s.Do(t, "PUT", book, all.String()); status != 201 {
						t.Errorf("PUT: status %d", status)
					}
				}
			})
		}
		wg.Wait()
		b := newBench(t, s.URL.String())
		start := time.Now()
		b.Login(1, s.Username, s.Password)
		b.Wait("all photos", func() bool {
			return b.Count(`SELECT COUNT(*) FROM contacts WHERE has_photo AND name LIKE 'photo-%'`) == n &&
				b.Status(1).State == davstore.Idle
		})
		t.Logf("%s: %d contacts with photos of 1 MB in %s", s.Name, n, time.Since(start))
	})
}

func TestServersWithOnlyOneKind(t *testing.T) {
	for _, books := range []bool{true, false} {
		sim := davtest.NewSim(t)
		sim.NoBooks, sim.NoCalendars = !books, books
		b := newBench(t, sim.URL)
		b.Login(1, "alice", davtest.SimPassword)
		for _, kind := range []*davstore.Kind{Kind, calendar.Kind} {
			b.Wait(kind.Name, func() bool { return b.Sync.Status(1, kind).State == davstore.Idle })
			if s := b.Sync.Status(1, kind); s.LastError != nil {
				t.Errorf("%s: %+v", kind.Name, s)
			}
		}
	}
	sim := davtest.NewSim(t)
	sim.NoBooks, sim.NoCalendars = true, true
	b := newBench(t, sim.URL)
	if err := b.Store.Save(context.Background(), 1, "alice", davtest.SimPassword); err == nil || !strings.Contains(err.Error(), "neither") {
		t.Errorf("neither of both: %v", err)
	}
}

// An error with one kind leaves the other one alone; a refused login does not.
func TestKindsAreIndependent(t *testing.T) {
	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "Work")
	sim.SetBook("alice", "b", "Friends")
	sim.Put("alice", "b", "a", davtest.Contact("a", "Ada"))
	var broken atomic.Value
	broken.Store("")
	var refuse atomic.Bool
	sim.Hook = func(w http.ResponseWriter, r *http.Request, _ string) bool {
		if refuse.Load() {
			http.Error(w, "no", http.StatusUnauthorized)
			return true
		}
		if path := broken.Load().(string); path != "" && strings.HasPrefix(r.URL.Path, path) {
			http.Error(w, "broken", http.StatusInternalServerError)
			return true
		}
		return false
	}
	b := newBench(t, sim.URL)
	b.Login(1, "alice", davtest.SimPassword)
	b.waitFor("Ada")
	state := func(kind *davstore.Kind) davstore.State { return b.Sync.Status(1, kind).State }
	b.Wait("the calendar", func() bool { return state(calendar.Kind) == davstore.Idle })

	for path, kinds := range map[string][2]*davstore.Kind{"/c/alice/a/": {calendar.Kind, Kind}, "/c/alice/b/": {Kind, calendar.Kind}} {
		sim.Put("alice", strings.Split(path, "/")[3], "new", davtest.Event("new", "20260101T090000Z", "new")) // so that the sync looks inside
		broken.Store(path)
		b.Sync.Now(1, kinds[0])
		b.Wait(kinds[0].Name+" to fail", func() bool { return state(kinds[0]) == davstore.Retrying })
		before := b.Sync.Status(1, kinds[1])
		b.Sync.Now(1, kinds[1])
		time.Sleep(50 * time.Millisecond)
		if after := b.Sync.Status(1, kinds[1]); after.State != davstore.Idle || before.State != davstore.Idle {
			t.Errorf("%s: %+v, although only the other kind is broken", kinds[1].Name, after)
		}
		broken.Store("")
		b.Wait("recovered", func() bool { return state(kinds[0]) == davstore.Idle })
	}

	refuse.Store(true)
	b.Now(1)
	b.Wait("both to stop", func() bool { return state(Kind) == davstore.Stopped && state(calendar.Kind) == davstore.Stopped })
	if b.Sync.Status(1, calendar.Kind).LastError == nil {
		t.Error("the calendar does not say why it stopped")
	}
	refuse.Store(false)
	b.Login(1, "alice", davtest.SimPassword)
	b.waitFor("Ada")
}

func TestUnreadableContacts(t *testing.T) {
	var mu sync.Mutex
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(writer(func(p []byte) (int, error) {
		mu.Lock()
		defer mu.Unlock()
		return logged.Write(p)
	}), &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(previous)

	sim := davtest.NewSim(t)
	sim.SetBook("alice", "b", "Friends")
	sim.Put("alice", "b", "good", davtest.Contact("good", "Secret Ada", "EMAIL:secret@example.org"))
	sim.Put("alice", "b", "no uid", "BEGIN:VCARD\r\nFN:Secret Bo\r\nEND:VCARD\r\n")
	sim.Put("alice", "b", "twin", davtest.Contact("good", "Secret Cy"))
	sim.Put("alice", "b", "bad", "BEGIN:VCARD\r\nFN:Secret Di\r\n")
	sim.Put("alice", "b", "large", davtest.Contact("large", "Secret El", "NOTE:"+strings.Repeat("x", 11<<20)))
	sim.Put("alice", "b", "huge", davtest.Contact("huge", "Secret Fu", "NOTE:"+strings.Repeat("x", 33<<20)))
	var multigets atomic.Int32
	sim.Hook = func(_ http.ResponseWriter, _ *http.Request, body string) bool {
		if strings.Contains(body, "addressbook-multiget") {
			multigets.Add(1)
		}
		return false
	}
	b := newBench(t, sim.URL)
	b.Login(1, "alice", davtest.SimPassword)
	b.waitFor("Secret Ada,Secret Bo,Secret Cy")
	if got := b.books(1); len(got) != 1 || got[0].Contacts != 3 || got[0].Unreadable != 3 {
		t.Errorf("%+v", got)
	}
	before := multigets.Load()
	b.Restart()
	b.waitFor("Secret Ada,Secret Bo,Secret Cy")
	if multigets.Load() != before {
		t.Error("unreadable contacts are loaded again")
	}
	sim.Put("alice", "b", "bad", davtest.Contact("bad", "Di"))
	b.waitFor("Di,Secret Ada,Secret Bo,Secret Cy")
	b.Exec(`DELETE FROM dav_objects`)
	b.Exec(`UPDATE dav_collections SET sync_token = '', seen_token = ''`)
	b.waitFor("Di,Secret Ada,Secret Bo,Secret Cy")
	b.Sync.Close()
	mu.Lock()
	defer mu.Unlock()
	if strings.Contains(strings.ToLower(logged.String()), "secret") {
		t.Errorf("the log has contents: %.500s", logged.String())
	}
}

type writer func([]byte) (int, error)

func (w writer) Write(p []byte) (int, error) { return w(p) }

// Contacts from before the index are brought into it, without their photos.
func TestIndexing(t *testing.T) {
	sim := davtest.NewSim(t)
	sim.SetBook("alice", "a", "A")
	sim.Put("alice", "a", "a", davtest.Contact("a", "Ada", photo(200_000)))
	sim.Put("alice", "a", "g", davtest.Contact("g", "Group", "KIND:group"))
	b := newBench(t, sim.URL)
	b.Login(1, "alice", davtest.SimPassword)
	b.waitFor("Ada")
	b.Settle()
	b.Exec(`DELETE FROM contact_search`)
	b.Restart()
	b.Wait("the index", func() bool { return b.Count(`SELECT COUNT(*) FROM contact_search`) == 1 })
	b.CheckIndex("after a restart")
	if n := b.Count(`SELECT length(name) + length(other) + length(numbers) FROM contact_search`); n > 100 {
		t.Errorf("%d characters in the index", n)
	}
	if err := b.Store.Delete(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	b.CheckIndex("without a login")
}
