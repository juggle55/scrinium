package calendar

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/davstore/storetest"
)

type bench struct {
	*storetest.Bench
	store *Store
}

func newBench(t *testing.T, address string) *bench {
	t.Helper()
	b := storetest.New(t, address, Kind)
	return &bench{b, NewStore(b.Store)}
}

func (b *bench) titles(userID int64) string {
	b.T.Helper()
	p, err := b.store.Events(context.Background(), userID, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), time.UTC)
	if err != nil {
		b.T.Fatal(err)
	}
	list, err := b.store.Calendars(context.Background(), userID)
	if err != nil {
		b.T.Fatal(err)
	}
	mine := map[int64]bool{}
	for _, c := range list {
		mine[c.ID] = strings.HasPrefix(c.Name, b.Only)
	}
	var out []string
	for _, e := range p.Events {
		if mine[e.CalendarID] {
			out = append(out, e.Title)
		}
	}
	return strings.Join(out, ",")
}

// waitFor syncs until the events have these titles.
func (b *bench) waitFor(want string) {
	b.T.Helper()
	b.Now(1)
	defer func() {
		if b.T.Failed() {
			b.T.Logf("titles %.300q", b.titles(1))
		}
	}()
	b.Wait("want "+want, func() bool { return b.titles(1) == want && b.Status(1).State == davstore.Idle })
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
			b.Login(1, "alice", davtest.SimPassword)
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
			b.Restart()
			b.waitFor("d")
			if n := loads.Load() - before; n != 0 {
				t.Errorf("%d unchanged events loaded again", n)
			}
		})
	}
}

func (b *bench) eventID(title string) int64 {
	b.T.Helper()
	p, err := b.store.Events(context.Background(), 1, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), time.UTC)
	if err != nil {
		b.T.Fatal(err)
	}
	for _, e := range p.Events {
		if e.Title == title {
			return e.EventID
		}
	}
	b.T.Fatalf("no event %q", title)
	return 0
}

// A token that the server does not know leads to a comparison of everything.
func TestRejectedToken(t *testing.T) {
	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "Work")
	sim.Put("alice", "a", "a", ev("a", 1))
	sim.Put("alice", "a", "b", ev("b", 2))
	b := newBench(t, sim.URL)
	b.Login(1, "alice", davtest.SimPassword)
	b.waitFor("a,b")
	b.Exec(`UPDATE dav_collections SET sync_token = 'sync-99999', seen_token = 'x'`)
	sim.Put("alice", "a", "a", "")
	b.waitFor("b")
}

// What was missed for any reason is found by the regular comparison.
func TestFullComparison(t *testing.T) {
	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "Work")
	sim.Put("alice", "a", "a", ev("a", 1))
	b := newBench(t, sim.URL)
	b.Login(1, "alice", davtest.SimPassword)
	b.waitFor("a")
	b.Exec(`UPDATE dav_objects SET path = '/c/alice/a/ghost'`)
	b.Now(1)
	time.Sleep(50 * time.Millisecond)
	if b.titles(1) != "a" || b.Count(`SELECT COUNT(*) FROM dav_objects WHERE path LIKE '%ghost'`) != 1 {
		t.Error("the quick sync compares everything")
	}
	b.Sync.Close()
	b.Opts.Full = time.Nanosecond
	b.Restart()
	b.Wait("ghost", func() bool {
		return b.Count(`SELECT COUNT(*) FROM dav_objects WHERE path LIKE '%ghost'`) == 0 && b.titles(1) == "a"
	})
	// Dropping the copy is harmless, too.
	b.Exec(`DELETE FROM dav_objects`)
	b.waitFor("a")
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
	b.Login(1, "alice", davtest.SimPassword)
	b.Wait("first batches", func() bool { return b.Count(`SELECT COUNT(*) FROM dav_objects`) >= 200 })
	b.Restart()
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
	b.Login(1, "alice", davtest.SimPassword)
	b.waitFor("good")
	list, err := b.store.Calendars(context.Background(), 1)
	if err != nil || len(list) != 1 || list[0].Unreadable != 3 {
		t.Errorf("%+v %v, want 3 unreadable", list, err)
	}

	before := multigets.Load()
	b.Restart()
	b.waitFor("good")
	if multigets.Load() != before {
		t.Error("unreadable events are loaded again")
	}
	sim.Put("alice", "a", "bad", ev("repaired", 2))
	b.waitFor("good,repaired")
	b.Sync.Close()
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
	b.Login(1, "alice", davtest.SimPassword)
	b.Login(2, "bob", davtest.SimPassword)
	b.waitFor("a")

	broken.Store(true)
	b.Now(1)
	b.Wait("retrying", func() bool { return b.Status(1).State == davstore.Retrying })
	if s := b.Status(1); s.LastError == nil || s.LastSuccess == "" || b.titles(1) != "a" {
		t.Errorf("while the server is broken: %+v %s", s, b.titles(1))
	}
	// The other user goes on.
	sim.Put("bob", "a", "b", ev("b", 2))
	b.Now(2)
	b.Wait("bob", func() bool { return b.titles(2) == "a,b" })
	broken.Store(false)
	b.Wait("recovered", func() bool { return b.Status(1).State == davstore.Idle && b.Status(1).LastError == nil })

	// A refused login stops, and nothing but a new login starts again.
	refuse.Store(true)
	b.Now(1)
	b.Wait("stopped", func() bool { return b.Status(1).State == davstore.Stopped })
	requests := alice.Load()
	b.Now(1)
	time.Sleep(100 * time.Millisecond)
	if alice.Load() != requests {
		t.Error("tries a refused login again")
	}
	refuse.Store(false)
	b.Login(1, "alice", davtest.SimPassword)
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
			once.Do(func() { b.Login(1, "bob", davtest.SimPassword) })
		}
		return false
	}
	b.Login(1, "alice", davtest.SimPassword)
	b.waitFor("bob")
	if n := b.Count(`SELECT COUNT(*) FROM dav_objects`); n != 1 {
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
		b.Only = "Sync"
		b.Login(1, s.Username, s.Password)
		b.waitFor("a,b,b")

		put(calendar, "a.ics", davtest.Event("a", "20260105T090000Z", "A"))
		if status := s.Do(t, "DELETE", calendar+"b.ics", ""); status >= 300 {
			t.Fatalf("DELETE: status %d", status)
		}
		put(calendar, "c.ics", ev("c", 6))
		b.waitFor("A,c")

		b.Exec(`UPDATE dav_collections SET sync_token = 'http://example.test/bad', seen_token = 'x'`)
		put(calendar, "c.ics", davtest.Event("c", "20260106T090000Z", "C"))
		b.Now(1)
		b.Wait("bad token", func() bool { return strings.Contains(b.titles(1), "C") && b.Status(1).State == davstore.Idle })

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
		b.Login(1, s.Username, s.Password)
		login := time.Since(start)
		b.WaitUpTo(3*time.Minute, "all", func() bool { return b.Status(1).State == davstore.Idle }) // see dav.Client.Patient
		if got := b.Count(`SELECT COUNT(*) FROM events`); got < n {
			t.Errorf("%d events, want at least %d", got, n)
		}
		first := time.Since(start)
		start = time.Now()
		b.titles(1)
		listed := time.Since(start)
		start = time.Now()
		b.Restart()
		b.Wait("compared", func() bool { return b.Status(1).State == davstore.Idle })
		t.Logf("%s: login %s, first sync %s, a year of events %s, comparing everything %s", s.Name, login, first, listed, time.Since(start))
	})
}

// The state of a collection can take a server long, so only the sync may ask for it.
func TestLoginDoesNotAskForStates(t *testing.T) {
	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "A")
	sim.Put("alice", "a", "x", ev("x", 1))
	var slow atomic.Bool
	slow.Store(true)
	sim.Hook = func(w http.ResponseWriter, r *http.Request, body string) bool {
		if r.Method == "PROPFIND" && strings.Contains(body, "sync-token") && slow.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return true
		}
		return false
	}
	b := newBench(t, sim.URL)
	b.Login(1, "alice", davtest.SimPassword)
	if n := b.Count(`SELECT COUNT(*) FROM dav_collections`); n != 1 {
		t.Errorf("%d calendars, want 1", n)
	}
	slow.Store(false)
	b.Now(1)
	b.waitFor("x")
}

// Some servers fail with one kind of question, or with one event, and answer everything else.
func TestServerFailsWithSomeRequests(t *testing.T) {
	for name, fails := range map[string]func(r *http.Request, body string) bool{
		"states": func(r *http.Request, body string) bool {
			return r.Method == "PROPFIND" && strings.Contains(body, "sync-token")
		},
		"changes":      func(_ *http.Request, body string) bool { return strings.Contains(body, "sync-collection") },
		"both":         func(_ *http.Request, body string) bool { return strings.Contains(body, "sync-") },
		"many at once": func(_ *http.Request, body string) bool { return strings.Contains(body, "multiget") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			sim := davtest.NewSim(t)
			sim.Set("alice", "a", "A")
			for i, id := range []string{"x", "y", "z"} {
				sim.Put("alice", "a", id, ev(id, i+1))
			}
			sim.Hook = func(w http.ResponseWriter, r *http.Request, body string) bool {
				if fails(r, body) {
					http.Error(w, "broken", http.StatusInternalServerError)
					return true
				}
				return false
			}
			b := newBench(t, sim.URL)
			b.Login(1, "alice", davtest.SimPassword)
			b.waitFor("x,y,z")
			b.Settle()
			sim.Put("alice", "a", "y", ev("new", 2))
			sim.Put("alice", "a", "z", "")
			b.Now(1)
			b.waitFor("x,new")
			b.Settle()
		})
	}
}

func TestServerFailsWithOneEvent(t *testing.T) {
	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "A")
	for i := range 20 {
		sim.Put("alice", "a", fmt.Sprintf("e%02d", i), ev(fmt.Sprintf("e%02d", i), i+1))
	}
	var fails, asked atomic.Int32 // fails counts down
	fails.Store(1 << 30)
	sim.Hook = func(w http.ResponseWriter, r *http.Request, body string) bool {
		if strings.Contains(r.URL.Path+body, "e07") && (r.Method == "GET" || r.Method == "REPORT") {
			asked.Add(1)
			if fails.Add(-1) >= 0 {
				http.Error(w, "broken", http.StatusInternalServerError)
				return true
			}
		}
		return false
	}
	b := newBench(t, sim.URL)
	b.Login(1, "alice", davtest.SimPassword)
	b.Settle()
	if n, unreadable := b.Count(`SELECT COUNT(*) FROM events`), b.Count(`SELECT COUNT(*) FROM dav_objects WHERE unreadable`); n != 19 || unreadable != 1 {
		t.Errorf("%d events and %d unreadable, want 19 and 1", n, unreadable)
	}
	before := asked.Load()
	b.Now(1)
	b.Settle()
	if asked.Load() != before {
		t.Error("asks for it again and again")
	}
	// Comparing everything tries it again.
	fails.Store(0)
	b.Restart()
	b.Wait("all of them", func() bool { return b.Count(`SELECT COUNT(*) FROM events`) == 20 })

	// What only fails for a moment is there soon after, and nothing of it is lost meanwhile.
	b.Settle()
	fails.Store(2)
	sim.Put("alice", "a", "e07", ev("changed", 8))
	b.Now(1)
	b.Wait("the change", func() bool { return strings.Contains(b.titles(1), "changed") })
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
	b.Login(1, "alice", davtest.SimPassword)
	b.waitFor("a,b,c")
	time.Sleep(50 * time.Millisecond) // for the sync that waitFor started
	before := requests.Load()
	b.Now(1)
	time.Sleep(100 * time.Millisecond)
	if n := requests.Load() - before; n != 1 {
		t.Errorf("%d requests, want 1", n)
	}
}

// RustiCal can hand out a token for something that is not in its answer.
func TestStoredWhileListing(t *testing.T) {
	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "A")
	sim.Put("alice", "a", "x", ev("x", 1))
	late := make(chan string, 1)
	sim.Meanwhile = func(put func(name, data string)) {
		select {
		case name := <-late:
			put(name, ev(name, 1))
		default:
		}
	}
	late <- "first"
	b := newBench(t, sim.URL)
	b.Login(1, "alice", davtest.SimPassword)
	b.waitFor("first,x")
	b.Settle()
	late <- "second"
	sim.Put("alice", "a", "y", ev("y", 1))
	b.Now(1)
	b.waitFor("first,second,x,y")
}

// Tests wait for the sync to rest. One that is still running does not, even if
// the next one is far away.
func TestRestingWhileSyncing(t *testing.T) {
	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "A")
	proxy := davtest.NewProxy(t, sim.AsServer("alice"))
	b := newBench(t, proxy.Through)
	b.Login(1, "alice", davtest.SimPassword)
	b.Settle()
	resting := make(chan bool, 1)
	proxy.Late(func(*http.Request) {
		select {
		case resting <- b.Sync.Resting(1, b.Kind):
		default:
		}
	})
	b.Now(1)
	if <-resting {
		t.Error("rests in the middle of a sync")
	}
	b.Settle()
}
