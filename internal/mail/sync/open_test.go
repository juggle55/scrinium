package mailsync

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/mime"
)

func (e *env) locate(subject string) cache.Location {
	e.t.Helper()
	var id int64
	e.must(e.db.QueryRow(`SELECT id FROM messages WHERE subject = ?`, subject).Scan(&id))
	l, err := e.cache.Locate(context.Background(), userID, id)
	e.must(err)
	return l
}

func TestOpenAndMarkSeen(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.deliver("INBOX", "one", "")
	e.deliver("INBOX", "two", "")
	e.start(password)
	e.eventuallyList("INBOX", "two* one*")
	e.eventuallyState(Idle)

	l := e.locate("one")
	m, err := e.manager.Open(ctx, l)
	e.must(err)
	if m.Subject != "one" || strings.TrimSpace(m.Text) != "Hello" {
		t.Errorf("got %q %q", m.Subject, m.Text)
	}
	if got := e.list("INBOX"); got != "two* one*" {
		t.Errorf("opening changed flags: %s", got)
	}
	var snippet string
	e.must(e.db.QueryRow(`SELECT snippet FROM messages WHERE subject = 'one'`).Scan(&snippet))
	if snippet != "Hello" {
		t.Errorf("snippet = %q", snippet)
	}

	e.must(e.manager.MarkSeen(ctx, userID, l))
	if got := e.list("INBOX"); got != "two* one" {
		t.Errorf("cache after MarkSeen: %s", got)
	}
	found, err := e.client("INBOX").UIDSearch(&imap.SearchCriteria{Flag: []imap.Flag{imap.FlagSeen}}, nil).Wait()
	e.must(err)
	if uids := found.AllUIDs(); len(uids) != 1 || uint32(uids[0]) != l.UID {
		t.Errorf("seen on the server: %v", uids)
	}

	// Messages that arrive while the folder is already open.
	e.deliver("INBOX", "three", "")
	e.eventuallyList("INBOX", "three* two* one")
	_, err = e.manager.Open(ctx, e.locate("three"))
	e.must(err)

	// A dead connection is replaced; opened messages do not need one.
	e.must(e.srv.Close())
	_, err = e.manager.Open(ctx, l)
	e.must(err)
	if _, err := e.manager.Open(ctx, e.locate("two")); err == nil {
		t.Error("opened a message without a server")
	}
	e.serve(e.addr.String())
	_, err = e.manager.Open(ctx, e.locate("two"))
	e.must(err)

	gone := e.locate("two")
	gone.UID = 99
	if _, err := e.manager.Open(ctx, gone); !errors.Is(err, ErrGone) {
		t.Errorf("unknown UID: %v", err)
	}
	gone = e.locate("two")
	gone.UIDValidity++
	if _, err := e.manager.Open(ctx, gone); !errors.Is(err, ErrGone) {
		t.Errorf("other UIDVALIDITY: %v", err)
	}
	gone.Size = MaxMessageSize + 1
	if _, err := e.manager.Open(ctx, gone); !errors.Is(err, ErrTooLarge) {
		t.Errorf("large message: %v", err)
	}
}

func TestChangedAccountForgetsOpenedMessages(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.deliver("INBOX", "one", "")
	e.start(password)
	e.eventuallyList("INBOX", "one*")
	l := e.locate("one")
	_, err := e.manager.Open(ctx, l)
	e.must(err)

	wrong := "wrong"
	e.must(e.manager.Change(e.account.ID, func() error {
		_, err := e.store.Update(ctx, userID, e.account.ID, func(*accounts.Settings) error { return nil }, &wrong)
		return err
	}))
	if _, err := e.manager.Open(ctx, l); err == nil {
		t.Error("the message is still open after the password changed")
	}
}

func TestOpenedMessagesAreLimited(t *testing.T) {
	o := newOpener(nil)
	conn := o.account(1)
	for i := range 10 {
		o.remember(openKey{accountID: 1, uid: uint32(i)}, &mime.Message{Text: strings.Repeat("x", openCacheSize/4)}, conn)
	}
	if o.size > openCacheSize || o.recent.Len() != 3 || o.lookup(openKey{accountID: 1, uid: 9}) == nil || o.lookup(openKey{accountID: 1}) != nil {
		t.Errorf("%d messages, %d bytes", o.recent.Len(), o.size)
	}
	o.remember(openKey{accountID: 1, uid: 50}, &mime.Message{Text: "x"}, &openConn{})
	if o.lookup(openKey{accountID: 1, uid: 50}) != nil {
		t.Error("remembered a message from an outdated connection")
	}
	o.forget(1)
	if o.size != 0 || o.recent.Len() != 0 {
		t.Errorf("after forget: %d bytes", o.size)
	}
}
