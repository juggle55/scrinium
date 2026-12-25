package shares

import (
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/events"
)

// TestWatcher changes what is shared behind the back of the store, as the sync does.
func TestWatcher(t *testing.T) {
	s, exec := newTestStore(t)
	for _, target := range targets {
		must(t, s.Put(t.Context(), alice, target, bob, Write))
	}
	hub := events.NewHub()
	w := Watch(s, hub)
	defer w.Close()
	ofBob, cancelBob := hub.Subscribe(bob)
	defer cancelBob()
	ofCarol, cancelCarol := hub.Subscribe(carol)
	defer cancelCarol()
	for _, change := range []string{
		`UPDATE accounts SET display_name = 'Home' WHERE id = 10`,
		`UPDATE accounts SET read_only = 1 WHERE id = 10`,
		`UPDATE dav_collections SET user_read_only = 1 WHERE id = 12`,
		`UPDATE dav_collections SET name = 'Family' WHERE id = 13`,
		`UPDATE shares SET permission = 'read' WHERE mailbox_id = 11`,
		`DELETE FROM mailboxes WHERE id = 11`,
		`DELETE FROM dav_collections WHERE id = 12`,
		`UPDATE users SET locked = 1 WHERE id = 2`,
		`UPDATE users SET locked = 0 WHERE id = 2`,
		`UPDATE users SET name = 'alicia' WHERE id = 1`,
		`DELETE FROM accounts WHERE id = 10`,
	} {
		exec(change)
		hub.Publish(alice, events.Event{Type: events.TypeMailboxChanged})
		select {
		case e := <-ofBob:
			if e.Type != events.TypeSharesChanged {
				t.Errorf("%s: %+v", change, e)
			}
		case <-time.After(20 * time.Second):
			t.Fatalf("%s: bob hears nothing", change)
		}
	}
	select {
	case e := <-ofCarol:
		t.Errorf("carol has no share, but got %+v", e)
	default:
	}
}

func TestChanged(t *testing.T) {
	a, b := map[int64]seen{1: {9, bob, "x"}, 2: {alice, carol, "y"}}, map[int64]seen{1: {9, bob, "x"}, 2: {alice, carol, "z"}}
	if got := changed(a, a); len(got) != 0 {
		t.Errorf("nothing changed: %v", got)
	}
	if got := changed(a, b); len(got) != 2 || !got[carol] || !got[alice] {
		t.Errorf("got %v", got)
	}
	if got := changed(a, nil); len(got) != 4 {
		t.Errorf("got %v", got)
	}
}
