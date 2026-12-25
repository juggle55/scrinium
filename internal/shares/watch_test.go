package shares

import (
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/events"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
	"github.com/juggle55/scrinium/internal/phrase"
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
	a, b := map[int64]seen{1: {owner: 9, grantee: bob, looks: "x"}, 2: {owner: alice, grantee: carol, looks: "y"}}, map[int64]seen{1: {owner: 9, grantee: bob, looks: "x"}, 2: {owner: alice, grantee: carol, looks: "z"}}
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

// TestNewsForGrantees passes on what happens in shared folders, and in no others.
func TestNewsForGrantees(t *testing.T) {
	s, _ := newTestStore(t)
	must(t, s.Put(t.Context(), alice, Target{Mailbox, 11}, bob, Read))
	must(t, s.Put(t.Context(), alice, Target{Account, 10}, carol, Read))
	must(t, s.Put(t.Context(), alice, Target{Mailbox, 11}, carol, Write)) // she hears of it once
	hub := events.NewHub()
	defer Watch(s, hub).Close()
	ofBob, cancelBob := hub.Subscribe(bob)
	defer cancelBob()
	ofCarol, cancelCarol := hub.Subscribe(carol)
	defer cancelCarol()
	next := func(ch <-chan events.Event) events.Event {
		t.Helper()
		select {
		case e := <-ch:
			return e
		case <-time.After(20 * time.Second):
			t.Fatal("nothing came")
			return events.Event{}
		}
	}
	in := func(mailbox int64) events.Event {
		return events.Event{Type: events.TypeMailboxChanged, Data: events.MailboxChanged{AccountID: 10, MailboxID: mailbox}}
	}
	hub.Publish(alice, in(14))
	if e := next(ofCarol); e != in(14) {
		t.Errorf("carol got %+v", e)
	}
	hub.Publish(bob, in(11)) // what bob has read himself is only for him
	if e := next(ofBob); e != in(11) {
		t.Errorf("bob got %+v", e)
	}
	previews := events.Event{Type: events.TypePreviewsLoaded, Data: events.MailboxChanged{AccountID: 10, MailboxID: 11}}
	hub.Publish(alice, previews)
	for _, ch := range []<-chan events.Event{ofBob, ofCarol} {
		if e := next(ch); e != previews {
			t.Errorf("got %+v", e)
		}
	}

	// The owner's trouble with the account, without what it is.
	state := func(state mailsync.State) {
		hub.Publish(alice, events.Event{Type: events.TypeAccountStatus, Data: mailsync.Status{AccountID: 10, State: state, LastError: phrase.WrongLogin.Say()}})
	}
	state(mailsync.Syncing)
	for _, now := range []mailsync.State{mailsync.Stopped, mailsync.Syncing} {
		state(now)
		for _, ch := range []<-chan events.Event{ofBob, ofCarol} {
			if e := next(ch); e != (events.Event{Type: events.TypeSharesChanged}) {
				t.Errorf("%s: got %+v", now, e)
			}
		}
	}
	time.Sleep(2 * watchPause)
	if len(ofBob)+len(ofCarol) > 0 {
		t.Error("something came twice")
	}
}
