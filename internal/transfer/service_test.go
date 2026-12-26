package transfer

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/contacts"
	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/davstore/storetest"
	"github.com/juggle55/scrinium/internal/events"
)

type bench struct {
	*storetest.Bench
	s *Service
}

func newBench(t *testing.T, address string) *bench {
	t.Helper()
	b := storetest.New(t, address, calendar.Kind, contacts.Kind)
	s := NewService(b.Store, b.Sync, events.NewHub(), calendar.NewEditor(calendar.NewStore(b.Store), b.Sync), calendar.NewTaskEditor(calendar.NewStore(b.Store), b.Sync), contacts.NewEditor(contacts.NewStore(b.Store), b.Sync))
	s.Waits = []time.Duration{time.Millisecond, 10 * time.Millisecond}
	t.Cleanup(s.Close)
	return &bench{b, s}
}

// synced waits for a sync of both kinds.
func (b *bench) synced() {
	b.T.Helper()
	for _, kind := range []*davstore.Kind{calendar.Kind, contacts.Kind} {
		b.Sync.Now(1, kind)
		b.Wait("a sync", func() bool { return b.Sync.Resting(1, kind) })
	}
}

func (b *bench) collection(kind *davstore.Kind, name string) int64 {
	b.T.Helper()
	var id int64
	b.Wait("the collection "+name, func() bool {
		b.DB.QueryRow(`SELECT id FROM dav_collections WHERE user_id = 1 AND kind = ? AND name = ?`, kind.Name, name).Scan(&id) //nolint:errcheck
		return id != 0
	})
	return id
}

// uids returns what the copy has, with the fingerprints.
func (b *bench) content(id int64) map[string]string {
	b.T.Helper()
	out := map[string]string{}
	if err := b.Store.Each(context.Background(), id, func(_ int64, data string) error {
		kind := calendar.Kind
		if strings.HasPrefix(data, "BEGIN:VCARD") {
			kind = contacts.Kind
		}
		uid, _, _ := kind.Read(data)
		sum, _ := printOf(kind, data)
		out[uid] = fmt.Sprintf("%x", sum[:6])
		return nil
	}); err != nil {
		b.T.Fatal(err)
	}
	return out
}

func (b *bench) read(files ...string) *Import {
	b.T.Helper()
	var list []Upload
	for i, f := range files {
		list = append(list, Upload{fmt.Sprint("file", i), []byte(f)})
	}
	i, err := b.s.Read(1, list)
	if err != nil {
		b.T.Fatal(err)
	}
	return i
}

func (b *bench) preview(i *Import, targets ...Target) string {
	b.T.Helper()
	list, err := b.s.Preview(context.Background(), 1, i.ID, targets)
	if err != nil {
		b.T.Fatal(err)
	}
	var out []string
	for _, p := range list {
		out = append(out, fmt.Sprintf("%d new %d same %d different %d elsewhere %d twice", p.New, p.Same, p.Different, p.Elsewhere, p.Twice))
	}
	return strings.Join(out, ", ")
}

func (b *bench) finish() *Import {
	b.T.Helper()
	b.Wait("the import", func() bool { s := b.s.Current(1).State; return s != Running && s != Undoing })
	return b.s.Current(1)
}

func (b *bench) start(i *Import, replace bool, targets ...Target) *Import {
	b.T.Helper()
	if _, err := b.s.Start(context.Background(), 1, i.ID, Start{targets, replace}); err != nil {
		b.T.Fatal(err)
	}
	return b.finish()
}

func (b *bench) undo(i *Import) *Import {
	b.T.Helper()
	if _, err := b.s.Undo(1, i.ID); err != nil {
		b.T.Fatal(err)
	}
	return b.finish()
}

func (b *bench) export(kind *davstore.Kind, id int64) string {
	b.T.Helper()
	e, err := b.s.Collection(context.Background(), 1, kind, id, time.Now())
	if err != nil {
		b.T.Fatal(err)
	}
	var out strings.Builder
	if err := e.Write(context.Background(), &out); err != nil {
		b.T.Fatal(err)
	}
	return out.String()
}

func same(a, b map[string]string) bool { return fmt.Sprint(a) == fmt.Sprint(b) }

var sampleEvents = []string{
	event("one@x", "One, with; signs", "DESCRIPTION:a\\nb\\, c\\; d \\\\ e", "X-OTHER;X-A=1:kept", "LOCATION:"),
	event("series", "Series", "RRULE:FREQ=WEEKLY;COUNT=10", "EXDATE:20260112T090000Z", "BEGIN:VALARM", "ACTION:DISPLAY", "TRIGGER:-PT15M", "DESCRIPTION:x", "END:VALARM"),
	event("series", "Moved", "RECURRENCE-ID:20260119T090000Z"),
	event("people/with a slash", "Meeting", "ORGANIZER;CN=Me:mailto:me@example.org", `ATTENDEE;CN="Lee, Ann";PARTSTAT=ACCEPTED:mailto:ann@example.org`, "ATTENDEE:mailto:bob@example.org"),
	"BEGIN:VEVENT\r\nDTSTART;TZID=Europe/Berlin:20260601T100000\r\nDTEND;TZID=Europe/Berlin:20260601T110000\r\nSUMMARY:Neither a UID nor a stamp nor a zone\r\nEND:VEVENT\r\n",
	"BEGIN:VEVENT\r\nUID:day\r\nDTSTAMP:20260101T000000Z\r\nDTSTART;VALUE=DATE:20260704\r\nSUMMARY:Ünïcödé 🎉 " + strings.Repeat("long ", 40) + "\r\nEND:VEVENT\r\n",
}

var sampleContacts = []string{
	contact("c1", "Ann", "item1.TEL;TYPE=CELL:0171 1234567", "item1.X-ABLABEL:Boat", "NOTE:a\\nb\\, c", "X-OTHER:kept", "CATEGORIES:a,b"),
	contact("", "Without a UID", "EMAIL;TYPE=INTERNET,HOME:w@example.org"),
	"BEGIN:VCARD\r\nVERSION:2.1\r\nN;CHARSET=UTF-8;ENCODING=QUOTED-PRINTABLE:M=C3=BCller;J=C3=B6rg\r\nTEL;CELL:030 1234567\r\nEND:VCARD\r\n",
	"BEGIN:VCARD\r\nVERSION:4.0\r\nUID:urn:uuid:4\r\nFN:Four\r\nTEL;VALUE=uri;TYPE=\"voice,cell\":tel:+1-555\r\nEND:VCARD\r\n",
	contact("list", "Friends", "X-ADDRESSBOOKSERVER-KIND:group", "X-ADDRESSBOOKSERVER-MEMBER:urn:uuid:c1"),
	contact("photo", "Photo", "PHOTO;ENCODING=b;TYPE=JPEG:"+strings.Repeat("/9j/4AAQSkZJRgABAQ", 30)+"AA=="),
}

// TestThereAndBack is what matters most: import, export, delete, import again.
func TestThereAndBack(t *testing.T) {
	davtest.Each(t, "frank", func(t *testing.T, server davtest.Server) {
		b := newBench(t, server.URL.String())
		names := [2]string{fmt.Sprint("Cal ", time.Now().UnixNano()), fmt.Sprint("Book ", time.Now().UnixNano())}
		calPath, bookPath := server.MakeCalendar(t, names[0], "#aa3300", "VEVENT"), server.MakeAddressBook(t, names[1])
		b.Login(1, server.Username, server.Password)
		cal, book := b.collection(calendar.Kind, names[0]), b.collection(contacts.Kind, names[1])
		b.synced()
		targets := []Target{{CollectionID: cal}, {CollectionID: book}}
		files := []string{calendarOf("", sampleEvents...), strings.Join(sampleContacts, "")}

		// Something from another program, at its own path.
		if status := server.Do(t, "PUT", calPath+"other@program.ics", davtest.Event("other@program", "20260301T090000Z", "Other")); status != http.StatusCreated {
			t.Fatal(status)
		}
		b.synced()

		i := b.read(files...)
		if got := b.preview(i, targets...); got != "5 new 0 same 0 different 0 elsewhere 0 twice, 6 new 0 same 0 different 0 elsewhere 0 twice" {
			t.Fatal(got)
		}
		i = b.start(i, false, targets...)
		if i.State != Done || i.Added != 11 || i.RefusedCount > 0 || !i.CanUndo {
			t.Fatalf("%+v", i)
		}
		if got := b.preview(b.read(files...), targets...); got != "0 new 5 same 0 different 0 elsewhere 0 twice, 0 new 6 same 0 different 0 elsewhere 0 twice" {
			t.Error("a second time:", got)
		}
		events, people := b.content(cal), b.content(book)
		if len(events) != 6 || len(people) != 6 {
			t.Fatalf("%d events, %d contacts", len(events), len(people))
		}
		b.synced()
		if !same(events, b.content(cal)) || !same(people, b.content(book)) {
			t.Error("the sync finds something else")
		}

		saved := []string{b.export(calendar.Kind, cal), b.export(contacts.Kind, book)}
		// Deleted in another program, one by one.
		for _, c := range []struct {
			id   int64
			path string
		}{{cal, calPath}, {book, bookPath}} {
			rows, err := b.DB.Query(`SELECT path FROM dav_objects WHERE collection_id = ?`, c.id)
			if err != nil {
				t.Fatal(err)
			}
			paths, err := collect(rows)
			if err != nil {
				t.Fatal(err)
			}
			for _, path := range paths {
				if status := server.Do(t, "DELETE", path, ""); status >= 300 {
					t.Fatalf("DELETE %s: %d", path, status)
				}
			}
		}
		b.synced()
		if n := len(b.content(cal)) + len(b.content(book)); n != 0 {
			t.Fatalf("%d are left", n)
		}
		i = b.start(b.read(saved...), false, targets...)
		if i.State != Done || i.Added != 12 || i.RefusedCount > 0 {
			t.Fatalf("%+v", i)
		}
		if got := b.content(cal); !same(events, got) {
			t.Errorf("events were\n%v\nand are\n%v", events, got)
		}
		if got := b.content(book); !same(people, got) {
			t.Errorf("contacts were\n%v\nand are\n%v", people, got)
		}

		i = b.undo(i)
		if i.State != Undone || i.Kept != 0 || i.CanUndo || len(b.content(cal))+len(b.content(book)) != 0 {
			t.Errorf("%+v", i)
		}
		b.synced()
		if n := len(b.content(cal)) + len(b.content(book)); n != 0 {
			t.Errorf("%d are left on the server", n)
		}
	})
}

func collect(rows *sql.Rows) (out []string, err error) {
	defer rows.Close()
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// TestReplaceAndUndo changes what exists, on both servers.
func TestReplaceAndUndo(t *testing.T) {
	davtest.Each(t, "frank", func(t *testing.T, server davtest.Server) {
		b := newBench(t, server.URL.String())
		name := fmt.Sprint("Book ", time.Now().UnixNano())
		server.MakeAddressBook(t, name)
		b.Login(1, server.Username, server.Password)
		book := b.collection(contacts.Kind, name)
		b.synced()
		into := Target{CollectionID: book}
		first := contact("a", "Ann", "TEL:0301234567") + contact("b", "Bob", "TEL:0307654321")
		b.start(b.read(first), false, into)
		before := b.content(book)

		// Ann comes without her UID, and is found by her number.
		file := contact("", "Ann", "TEL:+49 30 1234567", "NOTE:new") + contact("b", "Bob", "TEL:0307654321") + contact("c", "Cid", "TEL:1")
		i := b.read(file)
		if got := b.preview(i, into); got != "1 new 1 same 1 different 0 elsewhere 0 twice" {
			t.Fatal(got)
		}
		if i = b.start(i, false, into); i.Added != 1 || i.Replaced != 0 || b.content(book)["a"] != before["a"] {
			t.Errorf("%+v", i)
		}
		b.undo(i)
		if i = b.start(b.read(file), true, into); i.Added != 1 || i.Replaced != 1 || b.content(book)["a"] == before["a"] {
			t.Errorf("%+v", i)
		}
		if i = b.undo(i); i.Kept != 0 || !same(before, b.content(book)) {
			t.Errorf("%+v\n%v\n%v", i, before, b.content(book))
		}

		// A new address book goes away with what was in it.
		made := name + " new"
		i = b.start(b.read(contact("z", "Zoe", "TEL:1")), false, Target{NewName: made})
		if i.State != Done || i.Added != 1 || len(b.content(b.collection(contacts.Kind, made))) != 1 {
			t.Fatalf("%+v", i)
		}
		b.undo(i)
		var n int
		b.DB.QueryRow(`SELECT COUNT(*) FROM dav_collections WHERE name = ?`, made).Scan(&n) //nolint:errcheck
		if n != 0 {
			t.Error("the new address book is still there")
		}
	})
}

func simBench(t *testing.T) (*bench, *davtest.Sim, Target) {
	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "Work")
	b := newBench(t, sim.URL)
	b.Login(1, "alice", davtest.SimPassword)
	b.Login(2, "alice", davtest.SimPassword)
	id := b.collection(calendar.Kind, "Work")
	b.synced()
	return b, sim, Target{CollectionID: id}
}

func manyEvents(n int) string {
	var list []string
	for i := range n {
		list = append(list, event(fmt.Sprint("m", i), fmt.Sprint("Title ", i)))
	}
	return calendarOf("", list...)
}

func TestBreaksOff(t *testing.T) {
	b, sim, into := simBench(t)
	var puts, broken atomic.Int32
	sim.Hook = func(w http.ResponseWriter, r *http.Request, _ string) bool {
		if r.Method == "PUT" && puts.Add(1) == 120 {
			broken.Store(1)
		}
		if broken.Load() == 1 {
			panic(http.ErrAbortHandler)
		}
		return false
	}
	i := b.start(b.read(manyEvents(300)), false, into)
	if i.State != Stopped || i.Error == nil || i.Added != 119 || !i.CanUndo {
		t.Fatalf("%+v", i)
	}
	broken.Store(0)
	// The same file goes on.
	if i = b.start(i, false, into); i.State != Done || i.Added < 181 {
		t.Fatalf("%+v", i)
	}
	b.synced()
	if n := len(b.content(into.CollectionID)); n != 300 {
		t.Errorf("%d events", n)
	}
	if i = b.undo(i); i.State != Undone || i.Kept != 0 || len(b.content(into.CollectionID)) != 0 {
		t.Errorf("%+v, %d left", i, len(b.content(into.CollectionID)))
	}
}

func TestStop(t *testing.T) {
	b, sim, into := simBench(t)
	reached := make(chan struct{})
	var puts atomic.Int32
	sim.Hook = func(_ http.ResponseWriter, r *http.Request, _ string) bool {
		if r.Method == "PUT" && puts.Add(1) == 50 {
			close(reached)
		}
		return false
	}
	i := b.read(manyEvents(2000))
	if _, err := b.s.Start(context.Background(), 1, i.ID, Start{Targets: []Target{into}}); err != nil {
		t.Fatal(err)
	}
	<-reached
	if _, err := b.s.Read(1, []Upload{{"x", []byte(manyEvents(1))}}); err == nil {
		t.Error("a second import at the same time")
	}
	if _, err := b.s.Undo(1, i.ID); err == nil {
		t.Error("undoing what is running")
	}
	if err := b.s.Stop(1, i.ID); err != nil {
		t.Fatal(err)
	}
	i = b.finish()
	if i.State != Stopped || i.Error != nil || i.Added < 49 || i.Added >= 2000 {
		t.Errorf("%+v", i)
	}
	if n := len(b.content(into.CollectionID)); n != i.Added {
		t.Errorf("%d in the copy, %d stored", n, i.Added)
	}
	b.synced()
	if n := len(b.content(into.CollectionID)); n != i.Added {
		t.Errorf("%d on the server, %d stored", n, i.Added)
	}
	if b.s.Current(2) != nil {
		t.Error("another user sees it")
	}
	if _, err := b.s.Undo(2, i.ID); err == nil {
		t.Error("another user undoes it")
	}
}

// The user was deleted while their import runs.
func TestForget(t *testing.T) {
	b, sim, into := simBench(t)
	reached, goOn := make(chan struct{}), make(chan struct{})
	var puts atomic.Int32
	sim.Hook = func(_ http.ResponseWriter, r *http.Request, _ string) bool {
		if r.Method == "PUT" && puts.Add(1) == 5 {
			close(reached)
			<-goOn
		}
		return false
	}
	i := b.read(manyEvents(2000))
	if _, err := b.s.Start(context.Background(), 1, i.ID, Start{Targets: []Target{into}}); err != nil {
		t.Fatal(err)
	}
	<-reached
	b.s.Forget(1)
	b.s.Forget(2) // has none
	if _, ok := b.s.Owner(i.ID); ok || b.s.Current(1) != nil {
		t.Error("it is still there")
	}
	close(goOn)
	b.s.done.Wait()
	if n := puts.Load(); n > 10 {
		t.Errorf("it went on until entry %d", n)
	}
	if b.s.Current(1) != nil {
		t.Error("it has come back")
	}
	b.read(manyEvents(1)) // nothing is in the way
	b.s.Forget(1)
	if b.s.Current(1) != nil {
		t.Error("one that waits is still there")
	}
}

func TestRefusedAndChanged(t *testing.T) {
	b, sim, into := simBench(t)
	sim.Set("alice", "b", "Other")
	sim.Put("alice", "b", "there.ics", davtest.Event("there", "20260301T090000Z", "There"))
	b.synced()
	sim.Hook = func(w http.ResponseWriter, r *http.Request, body string) bool {
		if r.Method == "PUT" && strings.Contains(body, "Bad") {
			http.Error(w, "no", http.StatusForbidden)
			return true
		}
		return false
	}
	file := calendarOf("", event("bad", "Bad"), event("good", "Good"), event("there", "There"), event("meanwhile", "Mine"), event("late", "Late"))
	i := b.read(file)
	if got := b.preview(i, into); got != "4 new 0 same 0 different 1 elsewhere 0 twice" {
		t.Error(got)
	}
	// The copy does not know these yet.
	sim.Put("alice", "a", "x.ics", davtest.Event("meanwhile", "20260301T090000Z", "Theirs"))
	i = b.start(i, true, into)
	if i.State != Done || i.Added != 2 || i.RefusedCount != 2 || i.Refused[0].Title != "Bad" || i.Refused[1].Title != "Mine" {
		t.Fatalf("%+v", i)
	}
	// Someone changes one before the user undoes the import.
	var path string
	b.DB.QueryRow(`SELECT path FROM dav_objects WHERE uid = 'late'`).Scan(&path) //nolint:errcheck
	sim.Put("alice", "a", path[strings.LastIndex(path, "/")+1:], davtest.Event("late", "20260301T090000Z", "Changed"))
	i = b.undo(i)
	b.synced()
	content := b.content(into.CollectionID)
	if i.Kept != 1 || content["late"] == "" || content["good"] != "" || content["meanwhile"] == "" {
		t.Errorf("%+v %v", i, content)
	}
}

// TestSyncWaits makes sure that the sync does not start again after each entry.
func TestSyncWaits(t *testing.T) {
	b, sim, into := simBench(t)
	var lists, total atomic.Int32
	sim.Hook = func(_ http.ResponseWriter, r *http.Request, _ string) bool {
		total.Add(1)
		if r.Method == "PROPFIND" {
			lists.Add(1)
		}
		return false
	}
	b.start(b.read(manyEvents(500)), false, into)
	b.synced()
	if lists.Load() > 12 {
		t.Errorf("%d lists, %d requests", lists.Load(), total.Load())
	}
}

// TestSyncTakesTurns shows what others have changed during a long import.
func TestSyncTakesTurns(t *testing.T) {
	b, sim, into := simBench(t)
	b.s.SyncEvery = 0
	var puts atomic.Int32
	reached, seen := make(chan struct{}), make(chan struct{})
	sim.Hook = func(_ http.ResponseWriter, r *http.Request, _ string) bool {
		if r.Method == "PUT" {
			switch puts.Add(1) {
			case 50:
				close(reached)
			case 250:
				<-seen
			}
		}
		return false
	}
	i := b.read(manyEvents(300))
	if _, err := b.s.Start(context.Background(), 1, i.ID, Start{Targets: []Target{into}}); err != nil {
		t.Fatal(err)
	}
	<-reached
	sim.Put("alice", "a", "theirs.ics", davtest.Event("theirs", "20260301T090000Z", "Theirs"))
	b.Wait("the change of someone else", func() bool { return b.content(into.CollectionID)["theirs"] != "" })
	close(seen)
	if i = b.finish(); i.State != Done || i.Added != 300 {
		t.Errorf("%+v", i)
	}
}

func TestEverything(t *testing.T) {
	b, sim, into := simBench(t)
	sim.SetBook("alice", "book", "Work")
	b.synced()
	b.start(b.read(calendarOf("", sampleEvents...), strings.Join(sampleContacts, "")), false, into, Target{CollectionID: b.collection(contacts.Kind, "Work")})
	e, err := b.s.Everything(context.Background(), 1, time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := e.Write(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range archive.File {
		names = append(names, f.Name)
		if r, err := f.Open(); err != nil {
			t.Error(err)
		} else if _, err := io.Copy(io.Discard, r); err != nil {
			t.Error(err)
		}
	}
	if e.Name != "Scrinium 2026-12-24.zip" || strings.Join(names, ",") != "Work.ics,Work.vcf" {
		t.Errorf("%s: %v", e.Name, names)
	}
	i, err := b.s.Read(1, []Upload{{"x", out.Bytes()}})
	if err != nil {
		t.Fatal(err)
	}
	if i.Sources[0].Name != "Work" || i.Sources[0].Entries != 5 || i.Sources[1].Entries != 6 || i.ProblemCount > 0 {
		t.Errorf("%+v", i)
	}
	if _, err := b.s.Collection(context.Background(), 2, calendar.Kind, into.CollectionID, time.Now()); err == nil {
		t.Error("another user's calendar")
	}
}

// TestImportTasks has a file with events and tasks, as an export of a calendar with both.
func TestImportTasks(t *testing.T) {
	sim := davtest.NewSim(t)
	sim.Set("alice", "work", "Work")
	b := newBench(t, sim.URL)
	b.Login(1, "alice", davtest.SimPassword)
	work := b.collection(calendar.Kind, "Work")
	b.Settle()
	task := davtest.Task("t1", "Bins", "DUE;VALUE=DATE:20260301", "RRULE:FREQ=WEEKLY", "X-OTHER:kept")
	file := strings.Replace(davtest.Event("e1", "20260302T090000Z", "Meeting"), "END:VCALENDAR\r\n", "", 1) + task[strings.Index(task, "BEGIN:VTODO"):]
	i := b.read(file)
	if len(i.Sources) != 2 || i.Sources[0].Kind != Events || i.Sources[1].Kind != Tasks || i.Sources[1].Entries != 1 || i.Sources[0].Others != 0 {
		t.Fatalf("%+v", i.Sources)
	}
	into, list := Target{CollectionID: work}, Target{NewName: "Todo", Color: "#112233"}
	if got := b.preview(i, into, list); got != "1 new 0 same 0 different 0 elsewhere 0 twice, 1 new 0 same 0 different 0 elsewhere 0 twice" {
		t.Error(got)
	}
	b.start(i, false, into, list)
	b.Settle()
	todo := b.collection(calendar.Kind, "Todo")
	out := b.export(calendar.Kind, todo)
	if !strings.Contains(out, "SUMMARY:Bins") || !strings.Contains(out, "X-OTHER:kept") || strings.Contains(out, "Meeting") || b.Count(`SELECT COUNT(*) FROM tasks`) != 1 {
		t.Errorf("%s", out)
	}
	// The export of the list is the same again, and a change in it is one.
	again := Target{CollectionID: todo}
	if got := b.preview(b.read(out), again); got != "0 new 1 same 0 different 0 elsewhere 0 twice" {
		t.Error(got)
	}
	if got := b.preview(b.read(strings.Replace(out, "Bins", "Paper", 1)), again); got != "0 new 0 same 1 different 0 elsewhere 0 twice" {
		t.Error(got)
	}
	// A list of tasks takes no events.
	b.Exec(fmt.Sprintf(`UPDATE dav_collections SET events = 0 WHERE id = %d`, todo))
	if _, err := b.s.Preview(context.Background(), 1, b.read(file).ID, []Target{again, again}); !errors.Is(err, davstore.ErrWrongUse) {
		t.Errorf("%v", err)
	}
}
