package davstore_test

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/contacts"
	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/davstore/storetest"
)

type bench struct{ *storetest.Bench }

// add connects user 1 to a server of their own choice.
func (b bench) add(name string, s davtest.Server) int64 {
	b.T.Helper()
	id, err := b.Save(1, 0, accounts.Settings{Name: name, Enabled: true, DAV: &accounts.DAVSettings{Address: s.URL.String(), Username: s.Username}}, accounts.Passwords{DAVPassword: &s.Password})
	if err != nil {
		b.T.Fatal(err)
	}
	b.Sync.AccountChanged(b.T.Context(), id)
	return id
}

func (b bench) state(id int64) davstore.State {
	if s := b.Sync.Status(id, b.Kind); s != nil {
		return s.State
	}
	return ""
}

func (b bench) idle(id int64) {
	b.T.Helper()
	b.Wait("an account to rest", func() bool { return b.Sync.Resting(id, b.Kind) })
}

// has waits until there is an event with this UID in an account, or until it is gone.
func (b bench) has(id int64, uid string, want int) {
	b.T.Helper()
	b.Wait(uid, func() bool {
		var n int
		b.DB.QueryRow(`SELECT COUNT(*) FROM dav_objects AS o JOIN dav_collections AS c ON c.id = o.collection_id WHERE c.account_id = ? AND o.uid = ?`, id, uid).Scan(&n) //nolint:errcheck
		return n == want
	})
}

// Two servers with the same paths. One that does not answer, or refuses the login, is nothing to the other.
func TestTroubleStaysInItsAccount(t *testing.T) {
	t.Parallel()
	good, bad := davtest.NewSim(t), davtest.NewSim(t)
	good.Set("alice", "a", "Work")
	bad.Set("alice", "a", "Club")
	b := bench{storetest.New(t, good.URL, calendar.Kind, contacts.Kind)}
	b.Opts.MinBackoff = time.Millisecond
	b.Restart()
	b.Login(1, "alice", davtest.SimPassword)
	first, second := b.AccountOf(1), b.add("Club", bad.AsServer("alice"))
	b.idle(first)
	b.idle(second)
	if n := b.Count(`SELECT COUNT(DISTINCT account_id) FROM dav_collections WHERE path = '/c/alice/a/'`); n != 2 {
		t.Fatalf("the same path in %d accounts", n)
	}

	// The second one hangs, as long as this test wants.
	hang, waiting := make(chan struct{}), atomic.Bool{}
	bad.Hook = func(http.ResponseWriter, *http.Request, string) bool {
		waiting.Store(true)
		<-hang
		return false
	}
	good.Put("alice", "a", "new", davtest.Event("new", "20260105T090000Z", "New"))
	b.Now(1)
	b.Wait("the request that hangs", waiting.Load)
	b.has(first, "new", 1)
	good.Put("alice", "a", "more", davtest.Event("more", "20260105T090000Z", "More"))
	b.Now(1)
	b.has(first, "more", 1)
	b.idle(first)
	close(hang)
	b.idle(second)

	// It refuses the login, and stops after a while. The first one goes on.
	bad.Hook = func(w http.ResponseWriter, _ *http.Request, _ string) bool {
		w.WriteHeader(http.StatusUnauthorized)
		return true
	}
	b.Now(1)
	b.Wait("the second account to stop", func() bool { return b.state(second) == davstore.Stopped })
	if s := b.Sync.Status(second, contacts.Kind); s.State != davstore.Stopped {
		t.Errorf("its contacts are %s: the login is the same", s.State)
	}
	good.Put("alice", "a", "last", davtest.Event("last", "20260105T090000Z", "Last"))
	b.Now(1)
	b.has(first, "last", 1)
	if s := b.Sync.Statuses(1, b.Kind); len(s) != 2 || s[0].AccountID != first || s[0].State == davstore.Stopped || s[1].State != davstore.Stopped || s[1].LastError == nil || s[1].LastSuccess == "" {
		t.Errorf("%+v", s)
	}
	if s := b.Sync.Statuses(2, b.Kind); len(s) != 0 {
		t.Errorf("bob: %+v", s)
	}

	// A new password starts it again, and a new name does not start anything.
	bad.Hook = nil
	password := davtest.SimPassword
	if _, err := b.Accounts.Update(t.Context(), 1, second, func(*accounts.Settings) error { return nil }, accounts.Passwords{DAVPassword: &password}); err != nil {
		t.Fatal(err)
	}
	b.Sync.AccountChanged(t.Context(), second)
	b.idle(second)
	if _, err := b.Accounts.Update(t.Context(), 1, second, func(in *accounts.Settings) error { in.Name = "Choir"; return nil }, accounts.Passwords{}); err != nil {
		t.Fatal(err)
	}
	b.Sync.AccountChanged(t.Context(), second)
	if !b.Sync.Resting(second, b.Kind) {
		t.Error("everything is compared again because of a name")
	}
}

// Nothing is asked for a paused account. What is there stays.
func TestPausedAccount(t *testing.T) {
	t.Parallel()
	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "Work")
	sim.Put("alice", "a", "one", davtest.Event("one", "20260105T090000Z", "One"))
	b := bench{storetest.New(t, sim.URL, calendar.Kind, contacts.Kind)}
	b.Login(1, "alice", davtest.SimPassword)
	id := b.AccountOf(1)
	b.idle(id)
	enable := func(on bool) {
		t.Helper()
		if _, err := b.Accounts.Update(t.Context(), 1, id, func(in *accounts.Settings) error { in.Enabled = on; return nil }, accounts.Passwords{}); err != nil {
			t.Fatal(err)
		}
		b.Sync.AccountChanged(t.Context(), id)
	}
	enable(false)
	var requests atomic.Int32
	sim.Hook = func(http.ResponseWriter, *http.Request, string) bool { requests.Add(1); return false }
	sim.Put("alice", "a", "two", davtest.Event("two", "20260105T090000Z", "Two"))
	b.Now(1)
	time.Sleep(50 * time.Millisecond)
	if n := requests.Load(); n != 0 || b.state(id) != davstore.Paused {
		t.Errorf("%d requests, %s", n, b.state(id))
	}
	b.has(id, "one", 1)
	b.Restart()
	if b.state(id) != davstore.Paused || b.Sync.Status(id, b.Kind).LastError != nil {
		t.Errorf("after a restart: %+v", b.Sync.Status(id, b.Kind))
	}
	enable(true)
	b.has(id, "two", 1)
}

// Radicale and RustiCal at the same time, for one user.
func TestTwoRealServers(t *testing.T) {
	t.Parallel()
	davtest.Both(t, "frank", func(t *testing.T, radicale, rustical davtest.Server) {
		b := bench{storetest.New(t, radicale.URL.String(), calendar.Kind, contacts.Kind)}
		names := map[int64]string{}
		paths := map[int64]string{}
		b.Login(1, radicale.Username, radicale.Password)
		first := b.AccountOf(1)
		through := davtest.NewProxy(t, rustical)
		behind := rustical
		var err error
		if behind.URL, err = url.Parse(through.Through); err != nil {
			t.Fatal(err)
		}
		second := b.add("Second", behind)
		for id, s := range map[int64]davtest.Server{first: radicale, second: rustical} {
			names[id] = "Scrinium two servers " + s.Name
			paths[id] = s.MakeCalendar(t, names[id], "#112233", "VEVENT")
			if status := s.Do(t, "PUT", paths[id]+"one.ics", davtest.Event("one-"+s.Name, "20260105T090000Z", "One")); status >= 300 {
				t.Fatalf("%s: %d", s.Name, status)
			}
		}
		b.Now(1)
		b.has(first, "one-Radicale", 1)
		b.has(second, "one-RustiCal", 1)
		b.idle(first)
		b.idle(second)
		// Without the second one, the first one goes on, and the other way round is the same code.
		through.BreakIf(func(string) (bool, bool) { return true, false })
		if status := radicale.Do(t, "PUT", paths[first]+"two.ics", davtest.Event("two", "20260105T090000Z", "Two")); status >= 300 {
			t.Fatal(status)
		}
		b.Now(1)
		b.has(first, "two", 1)
		b.Wait("trouble with the second one", func() bool { return b.state(second) == davstore.Retrying })
		if s := b.Sync.Status(first, b.Kind); s.LastError != nil {
			t.Errorf("the first one: %+v", s)
		}
		if err := b.Accounts.Delete(t.Context(), 1, second); err != nil {
			t.Fatal(err)
		}
		b.Sync.AccountRemoved(second)
		b.has(second, "one-RustiCal", 0)
		b.has(first, "two", 1)
	})
}

// The login may go to the servers of its account only, also when one of them sends it elsewhere.
func TestPasswordGoesNowhereElse(t *testing.T) {
	t.Parallel()
	var strangers atomic.Int32
	other := davtest.NewSim(t)
	other.Hook = func(http.ResponseWriter, *http.Request, string) bool { strangers.Add(1); return false }
	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "Work")
	b := bench{storetest.New(t, sim.URL, calendar.Kind, contacts.Kind)}
	id := b.add("Own", sim.AsServer("alice"))
	b.idle(id)
	sim.Hook = func(w http.ResponseWriter, r *http.Request, _ string) bool {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusPermanentRedirect)
		return true
	}
	b.Now(1)
	b.Wait("the sync to notice", func() bool { return b.state(id) == davstore.Retrying })
	if s := b.Sync.Status(id, b.Kind); !strings.Contains(s.LastError.String(), "without encryption") {
		t.Errorf("%+v", s)
	}
	password := davtest.SimPassword
	if _, err := b.Save(1, 0, accounts.Settings{DAV: &accounts.DAVSettings{Address: sim.URL, Username: "alice"}}, accounts.Passwords{DAVPassword: &password}); err == nil {
		t.Error("a new account was stored")
	}
	if n := strangers.Load(); n != 0 {
		t.Errorf("the other server got %d requests with the password", n)
	}
	if ids, _ := b.Accounts.WithDAV(t.Context()); !slices.Equal(ids, []int64{id}) {
		t.Errorf("accounts: %v", ids)
	}
}
