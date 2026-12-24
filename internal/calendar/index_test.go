package calendar

import (
	"context"
	"testing"

	"github.com/juggle55/scrinium/internal/dav/davtest"
)

// Events from before the index are brought into it, also with an interruption,
// and nothing stays behind.
func TestIndexing(t *testing.T) {
	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "A")
	for _, name := range []string{"one", "two", "three"} {
		sim.Put("alice", "a", name, ev(name, 1))
	}
	b := newBench(t, sim.URL)
	b.Login(1, "alice", davtest.SimPassword)
	b.waitFor("one,three,two")
	b.Settle()
	b.CheckIndex("first sync")
	for _, before := range []string{`DELETE FROM event_texts`, `DELETE FROM event_texts WHERE id = (SELECT MAX(id) FROM event_texts)`} {
		b.Exec(before)
		b.Restart()
		b.Wait("the index", func() bool { return b.Count(`SELECT COUNT(*) FROM event_texts`) == 3 })
		b.CheckIndex("after a restart")
		b.Settle()
	}
	if err := b.Store.Delete(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	if n := b.Count(`SELECT COUNT(*) FROM event_search`); n != 0 {
		t.Errorf("%d texts are left without a login", n)
	}
	b.CheckIndex("without a login")
}
