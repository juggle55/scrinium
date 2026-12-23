package calendar

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/secrets"
)

type bench struct {
	t     *testing.T
	db    *sql.DB
	store *Store
	sync  *Syncer
	opts  Options
	only  string // if set, titles leaves out calendars with other beginnings of the name
}

// newBench has the users 1 and 2.
func newBench(t *testing.T, address string) *bench {
	t.Helper()
	database, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	for _, name := range []string{"one", "two"} {
		if err := auth.New(database).AddUser(context.Background(), name, "correct horse battery"); err != nil {
			t.Fatal(err)
		}
	}
	box, err := secrets.New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	b := &bench{t: t, db: database, store: NewStore(database, box, u), opts: Options{Poll: time.Hour, MinBackoff: 10 * time.Millisecond}}
	b.restart()
	return b
}

func (b *bench) restart() {
	b.t.Helper()
	if b.sync != nil {
		b.sync.Close()
	}
	b.sync = NewSyncer(b.store, events.NewHub(), b.opts)
	if err := b.sync.Start(); err != nil {
		b.t.Fatal(err)
	}
	b.t.Cleanup(b.sync.Close)
}

func (b *bench) login(userID int64, name, password string) {
	b.t.Helper()
	if err := b.store.Save(context.Background(), userID, name, password); err != nil {
		b.t.Fatal(err)
	}
	b.sync.LoginChanged(userID)
}

func (b *bench) titles(userID int64) string {
	b.t.Helper()
	p, err := b.store.Events(context.Background(), userID, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), time.UTC)
	if err != nil {
		b.t.Fatal(err)
	}
	list, err := b.store.Calendars(context.Background(), userID)
	if err != nil {
		b.t.Fatal(err)
	}
	mine := map[int64]bool{}
	for _, c := range list {
		mine[c.ID] = strings.HasPrefix(c.Name, b.only)
	}
	var out []string
	for _, e := range p.Events {
		if mine[e.CalendarID] {
			out = append(out, e.Title)
		}
	}
	return strings.Join(out, ",")
}

func (b *bench) wait(what string, ok func() bool) {
	b.t.Helper()
	for deadline := time.Now().Add(20 * time.Second); !ok(); time.Sleep(3 * time.Millisecond) {
		if time.Now().After(deadline) {
			b.t.Fatalf("%s: titles %.300q, status %+v", what, b.titles(1), b.sync.Status(1))
		}
	}
}

// waitFor syncs until the events have these titles.
func (b *bench) waitFor(want string) {
	b.t.Helper()
	b.sync.Now(1)
	b.wait("want "+want, func() bool { return b.titles(1) == want && b.sync.Status(1).State == Idle })
}

func ev(name string, day int) string {
	return davtest.Event(name, fmt.Sprintf("202601%02dT090000Z", day), name)
}

func TestSync(t *testing.T) {
	for name, prepare := range map[string]func(*davtest.Sim){
		"tokens": func(*davtest.Sim) {}, "no tokens": func(s *davtest.Sim) { s.NoSync = true }, "pages": func(s *davtest.Sim) { s.PageSize = 1 },
	} {
		t.Run(name, func(t *testing.T) {
			sim := davtest.NewSim(t)
			prepare(sim)
			var loads atomic.Int32
			sim.Hook = func(_ http.ResponseWriter, _ *http.Request, body string) bool {
				loads.Add(int32(strings.Count(body, "<D:href>")))
				return false
			}
			sim.Set("alice", "a", "Work")
			sim.Put("alice", "a", "a@x y.ics", ev("a", 1))
			sim.Put("alice", "a", "b.ics", ev("b", 2))
			sim.Put("alice", "a", "task.ics", "BEGIN:VCALENDAR\r\nBEGIN:VTODO\r\nUID:t\r\nEND:VTODO\r\nEND:VCALENDAR\r\n")
			b := newBench(t, sim.URL)
			b.login(1, "alice", davtest.SimPassword)
			b.waitFor("a,b")
			id := b.eventID("b")

			sim.Put("alice", "a", "b.ics", ev("B", 3))
			sim.Put("alice", "a", "c.ics", ev("c", 4))
			sim.Put("alice", "a", "a@x y.ics", "")
			b.waitFor("B,c")
			if b.eventID("B") != id {
				t.Error("a changed event got a new id")
			}
			sim.Set("alice", "n", "New")
			sim.Put("alice", "n", "d.ics", ev("d", 5))
			b.waitFor("B,c,d")
			sim.Remove("alice", "a")
			b.waitFor("d")

			before := loads.Load()
			b.restart()
			b.waitFor("d")
			if n := loads.Load() - before; n != 0 {
				t.Errorf("%d unchanged events loaded again", n)
			}
		})
	}
}

func (b *bench) eventID(title string) int64 {
	b.t.Helper()
	p, err := b.store.Events(context.Background(), 1, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), time.UTC)
	if err != nil {
		b.t.Fatal(err)
	}
	for _, e := range p.Events {
		if e.Title == title {
			return e.EventID
		}
	}
	b.t.Fatalf("no event %q", title)
	return 0
}

// A token that the server does not know leads to a comparison of everything.
func TestRejectedToken(t *testing.T) {
	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "Work")
	sim.Put("alice", "a", "a", ev("a", 1))
	sim.Put("alice", "a", "b", ev("b", 2))
	b := newBench(t, sim.URL)
	b.login(1, "alice", davtest.SimPassword)
	b.waitFor("a,b")
	b.exec(`UPDATE dav_collections SET sync_token = 'sync-99999', seen_token = 'x'`)
	sim.Put("alice", "a", "a", "")
	b.waitFor("b")
}

func (b *bench) exec(query string) {
	b.t.Helper()
	if _, err := b.db.Exec(query); err != nil {
		b.t.Fatal(err)
	}
}

// What was missed for any reason is found by the regular comparison.
func TestFullComparison(t *testing.T) {
	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "Work")
	sim.Put("alice", "a", "a", ev("a", 1))
	b := newBench(t, sim.URL)
	b.login(1, "alice", davtest.SimPassword)
	b.waitFor("a")
	b.exec(`UPDATE dav_objects SET path = '/c/alice/a/ghost'`)
	b.sync.Now(1)
	time.Sleep(50 * time.Millisecond)
	if b.titles(1) != "a" || b.count(`SELECT COUNT(*) FROM dav_objects WHERE path LIKE '%ghost'`) != 1 {
		t.Error("the quick sync compares everything")
	}
	b.sync.Close()
	b.opts.Full = time.Nanosecond
	b.restart()
	b.wait("ghost", func() bool {
		return b.count(`SELECT COUNT(*) FROM dav_objects WHERE path LIKE '%ghost'`) == 0 && b.titles(1) == "a"
	})
	// Dropping the copy is harmless, too.
	b.exec(`DELETE FROM dav_objects`)
	b.waitFor("a")
}

func (b *bench) count(query string) (n int) {
	b.t.Helper()
	if err := b.db.QueryRow(query).Scan(&n); err != nil {
		b.t.Fatal(err)
	}
	return n
}

func TestInterruptedFirstSync(t *testing.T) {
	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "Work")
	var want []string
	for i := range 350 {
		name := fmt.Sprintf("e%03d", i)
		want = append(want, name)
		sim.Put("alice", "a", name, davtest.Event(name, "20260102T090000Z", name))
	}
	var multigets, loaded atomic.Int32
	sim.Hook = func(w http.ResponseWriter, _ *http.Request, body string) bool {
		if !strings.Contains(body, "calendar-multiget") {
			return false
		}
		if n := multigets.Add(1); n == 3 || n == 4 {
			panic(http.ErrAbortHandler) // the connection breaks
		}
		loaded.Add(int32(strings.Count(body, "<D:href>")))
		return false
	}
	b := newBench(t, sim.URL)
	b.login(1, "alice", davtest.SimPassword)
	b.wait("first batches", func() bool { return b.count(`SELECT COUNT(*) FROM dav_objects`) >= 200 })
	b.restart()
	b.waitFor(strings.Join(want, ","))
	if loaded.Load() != 350 {
		t.Errorf("%d events loaded, want each once", loaded.Load())
	}
}

func TestUnreadableEvents(t *testing.T) {
	var logged bytes.Buffer
	var mu sync.Mutex
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(writer(func(p []byte) (int, error) {
		mu.Lock()
		defer mu.Unlock()
		return logged.Write(p)
	}), &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(previous)

	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "Work")
	sim.Put("alice", "a", "good", ev("good", 1))
	sim.Put("alice", "a", "bad", davtest.Event("bad", "secret-time", "secret-title"))
	sim.Put("alice", "a", "huge", davtest.Event("huge", "20260102T090000Z", strings.Repeat("secret", 6_000_000)))
	sim.Put("alice", "a", "missing", ev("missing", 3))
	var multigets atomic.Int32
	sim.Hook = func(w http.ResponseWriter, _ *http.Request, body string) bool {
		if strings.Contains(body, "calendar-multiget") {
			multigets.Add(1)
			if strings.Count(body, "<D:href>") == 1 && strings.Contains(body, "/missing<") {
				w.WriteHeader(207)
				io.WriteString(w, `<multistatus xmlns="DAV:"/>`) //nolint:errcheck
				return true
			}
		}
		return false
	}
	b := newBench(t, sim.URL)
	b.login(1, "alice", davtest.SimPassword)
	b.waitFor("good")
	list, err := b.store.Calendars(context.Background(), 1)
	if err != nil || len(list) != 1 || list[0].Unreadable != 3 {
		t.Errorf("%+v %v, want 3 unreadable", list, err)
	}

	before := multigets.Load()
	b.restart()
	b.waitFor("good")
	if multigets.Load() != before {
		t.Error("unreadable events are loaded again")
	}
	sim.Put("alice", "a", "bad", ev("repaired", 2))
	b.waitFor("good,repaired")
	b.sync.Close()
	mu.Lock()
	defer mu.Unlock()
	if strings.Contains(logged.String(), "secret") {
		t.Errorf("the log has contents: %.500s", logged.String())
	}
}

type writer func([]byte) (int, error)

func (w writer) Write(p []byte) (int, error) { return w(p) }

func TestSyncErrors(t *testing.T) {
	sim := davtest.NewSim(t)
	for _, user := range []string{"alice", "bob"} {
		sim.Set(user, "a", "Work")
		sim.Put(user, "a", "a", ev("a", 1))
	}
	var refuse, broken atomic.Bool
	var alice atomic.Int32
	sim.Hook = func(w http.ResponseWriter, r *http.Request, _ string) bool {
		user, _, _ := r.BasicAuth()
		if user != "alice" {
			return false
		}
		alice.Add(1)
		switch {
		case refuse.Load():
			http.Error(w, "no", http.StatusUnauthorized)
		case broken.Load():
			http.Error(w, "broken", http.StatusInternalServerError)
		default:
			return false
		}
		return true
	}
	b := newBench(t, sim.URL)
	b.login(1, "alice", davtest.SimPassword)
	b.login(2, "bob", davtest.SimPassword)
	b.waitFor("a")

	broken.Store(true)
	b.sync.Now(1)
	b.wait("retrying", func() bool { return b.sync.Status(1).State == Retrying })
	if s := b.sync.Status(1); s.LastError == nil || s.LastSuccess == "" || b.titles(1) != "a" {
		t.Errorf("while the server is broken: %+v %s", s, b.titles(1))
	}
	// The other user goes on.
	sim.Put("bob", "a", "b", ev("b", 2))
	b.sync.Now(2)
	b.wait("bob", func() bool { return b.titles(2) == "a,b" })
	broken.Store(false)
	b.wait("recovered", func() bool { return b.sync.Status(1).State == Idle && b.sync.Status(1).LastError == nil })

	// A refused login stops, and nothing but a new login starts again.
	refuse.Store(true)
	b.sync.Now(1)
	b.wait("stopped", func() bool { return b.sync.Status(1).State == Stopped })
	requests := alice.Load()
	b.sync.Now(1)
	time.Sleep(100 * time.Millisecond)
	if alice.Load() != requests {
		t.Error("tries a refused login again")
	}
	refuse.Store(false)
	b.login(1, "alice", davtest.SimPassword)
	b.waitFor("a")
}

// A login that changes during a sync must not leave events of the old one.
func TestLoginChangesDuringSync(t *testing.T) {
	sim := davtest.NewSim(t)
	for _, user := range []string{"alice", "bob"} {
		sim.Set(user, "a", "Work")
		sim.Put(user, "a", "a", ev(user, 1))
	}
	b := newBench(t, sim.URL)
	var once sync.Once
	sim.Hook = func(_ http.ResponseWriter, r *http.Request, body string) bool {
		if user, _, _ := r.BasicAuth(); user == "alice" && strings.Contains(body, "calendar-multiget") {
			once.Do(func() { b.login(1, "bob", davtest.SimPassword) })
		}
		return false
	}
	b.login(1, "alice", davtest.SimPassword)
	b.waitFor("bob")
	if n := b.count(`SELECT COUNT(*) FROM dav_objects`); n != 1 {
		t.Errorf("%d objects, want 1", n)
	}
}

func TestSyncOnRealServers(t *testing.T) {
	davtest.Each(t, "bob", func(t *testing.T, s davtest.Server) {
		put := func(path, name, data string) {
			t.Helper()
			if status := s.Do(t, "PUT", path+name, data); status != 201 && status != 204 {
				t.Fatalf("PUT: status %d", status)
			}
		}
		calendar := s.MakeCalendar(t, "Sync", "#aa3300", "VEVENT")
		put(calendar, "a.ics", ev("a", 1))
		put(calendar, "b.ics", davtest.Event("b", "20260102T090000Z", "b", "RRULE:FREQ=DAILY;COUNT=2"))
		b := newBench(t, s.URL.String())
		b.only = "Sync"
		b.login(1, s.Username, s.Password)
		b.waitFor("a,b,b")

		put(calendar, "a.ics", davtest.Event("a", "20260105T090000Z", "A"))
		if status := s.Do(t, "DELETE", calendar+"b.ics", ""); status >= 300 {
			t.Fatalf("DELETE: status %d", status)
		}
		put(calendar, "c.ics", ev("c", 6))
		b.waitFor("A,c")

		b.exec(`UPDATE dav_collections SET sync_token = 'http://example.test/bad', seen_token = 'x'`)
		put(calendar, "c.ics", davtest.Event("c", "20260106T090000Z", "C"))
		b.sync.Now(1)
		b.wait("bad token", func() bool { return strings.Contains(b.titles(1), "C") && b.sync.Status(1).State == Idle })

		second := s.MakeCalendar(t, "Sync 2", "#00aa00", "VEVENT")
		put(second, "d.ics", ev("d", 7))
		b.waitFor("A,C,d")
		s.Do(t, "DELETE", second, "")
		b.waitFor("A,C")
	})
}

func TestManyEventsOnRealServers(t *testing.T) {
	davtest.Each(t, "bob", func(t *testing.T, s davtest.Server) {
		const n = 5000
		s.MakeFullCalendar(t, n)
		b := newBench(t, s.URL.String())
		start := time.Now()
		b.login(1, s.Username, s.Password)
		b.wait("all", func() bool { return b.sync.Status(1).State == Idle })
		if got := b.count(`SELECT COUNT(*) FROM events`); got < n {
			t.Errorf("%d events, want at least %d", got, n)
		}
		first := time.Since(start)
		start = time.Now()
		b.titles(1)
		listed := time.Since(start)
		start = time.Now()
		b.restart()
		b.wait("compared", func() bool { return b.sync.Status(1).State == Idle })
		t.Logf("%s: first sync %s, a year of events %s, comparing everything %s", s.Name, first, listed, time.Since(start))
	})
}

// Without changes, a sync is a single request.
func TestQuietSync(t *testing.T) {
	sim := davtest.NewSim(t)
	for _, name := range []string{"a", "b", "c"} {
		sim.Set("alice", name, name)
		sim.Put("alice", name, "x", ev(name, 1))
	}
	var requests atomic.Int32
	sim.Hook = func(http.ResponseWriter, *http.Request, string) bool {
		requests.Add(1)
		return false
	}
	b := newBench(t, sim.URL)
	b.login(1, "alice", davtest.SimPassword)
	b.waitFor("a,b,c")
	time.Sleep(50 * time.Millisecond) // for the sync that waitFor started
	before := requests.Load()
	b.sync.Now(1)
	time.Sleep(100 * time.Millisecond)
	if n := requests.Load() - before; n != 1 {
		t.Errorf("%d requests, want 1", n)
	}
}
