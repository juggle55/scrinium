package davstore_test

import (
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/davstore/storetest"
)

// A minute takes a fifth of a second here, so an hour is long enough to see that nothing happens.
func TestPace(t *testing.T) {
	t.Parallel()
	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "Work")
	var requests atomic.Int32
	var broken atomic.Bool
	sim.Hook = func(w http.ResponseWriter, _ *http.Request, _ string) bool {
		requests.Add(1)
		if broken.Load() {
			w.WriteHeader(http.StatusInternalServerError)
		}
		return broken.Load()
	}
	b := bench{storetest.New(t, sim.URL, calendar.Kind)}
	b.Accounts.Minute = time.Second / 5
	b.Opts = davstore.Options{MinBackoff: time.Hour}
	b.Restart()
	choose := func(minutes string) {
		t.Helper()
		b.Exec(`UPDATE user_settings SET sync_dav_minutes = ` + minutes + ` WHERE user_id = 1`)
	}
	asked := func(n int32) {
		t.Helper()
		before := requests.Load()
		b.Wait("requests", func() bool { return requests.Load() >= before+n })
	}
	quiet := func(when string) {
		t.Helper()
		time.Sleep(200 * time.Millisecond) // for what has begun
		before := requests.Load()
		time.Sleep(600 * time.Millisecond)
		if n := requests.Load() - before; n != 0 {
			t.Errorf("%s: %d requests", when, n)
		}
	}

	choose("60")
	b.Login(1, "alice", davtest.SimPassword)
	b.Wait("the first sync", func() bool { return b.Status(1).State == davstore.Idle })
	quiet("every hour")
	before := requests.Load()
	b.Now(1)
	b.Wait("the refresh", func() bool { return requests.Load() > before })
	quiet("after a refresh")

	// At once, and not after the hour that has begun.
	choose("1")
	b.Sync.PaceChanged(1)
	asked(4)
	b.Exec(`UPDATE accounts SET sync_dav_minutes = 60`)
	b.Sync.PaceChanged(2) // someone else
	b.Sync.PaceChanged(1)
	quiet("an account of its own")

	// Whatever was chosen, an error waits as long as before.
	b.Exec(`UPDATE accounts SET sync_dav_minutes = 0`)
	broken.Store(true)
	b.Sync.PaceChanged(1)
	b.Wait("the error", func() bool { return b.Status(1).State == davstore.Retrying })
	b.Sync.PaceChanged(1)
	quiet("after an error")
	broken.Store(false)
	b.Now(1)
	asked(3)
}
