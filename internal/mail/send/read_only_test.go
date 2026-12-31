package send

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/mail/mime"
)

// readOnly makes the account read-only, or ends that.
func (e *env) readOnly(on bool) {
	e.t.Helper()
	_, err := e.store.Update(context.Background(), userID, e.account, func(s *accounts.Settings) error { s.ReadOnly = on; return nil }, accounts.Passwords{})
	e.must(err)
	e.service.AccountChanged(userID, e.account)
}

// writable adds an account that can send.
func (e *env) writable() accounts.Account {
	e.t.Helper()
	a, err := e.store.Get(context.Background(), userID, e.account)
	e.must(err)
	other := a.Settings()
	other.Mail.Email, other.ReadOnly = "other@example.test", false
	a, err = e.store.Create(context.Background(), userID, other, accounts.MailPassword(password))
	e.must(err)
	return a
}

func TestReadOnlyAccountSendsNothing(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	draft := e.draft("bob@x.test")
	_, now := e.queue("bob@x.test")
	_, later := e.schedule("bob@x.test", time.Now().Add(time.Hour))
	letter := Letter{Outgoing: mime.Outgoing{To: []mime.Address{{Addr: "bob@x.test"}}, Subject: "Answer", Text: "Yes"}}
	e.must(e.service.QueueLetters(ctx, userID, e.sender, letter))
	e.readOnly(true)

	for what, err := range map[string]error{
		"now":    second(e.service.Queue(ctx, userID, 0, draft, When{})),
		"later":  second(e.service.Queue(ctx, userID, 0, draft, When{At: time.Now().Add(time.Hour)})),
		"letter": e.service.QueueLetters(ctx, userID, e.sender, letter),
		"retry":  e.service.Retry(ctx, userID, 0, now),
		"time":   e.service.Reschedule(ctx, userID, 0, later, time.Now().Add(2*time.Hour)),
	} {
		if !errors.Is(err, accounts.ErrReadOnly) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if err := e.service.Retry(ctx, 2, 0, now); !errors.Is(err, ErrNotFound) {
		t.Errorf("of someone else: %v", err)
	}
	for _, i := range e.outbox() {
		if i.State != Queued || i.Blocked == nil || i.Blocked[0].Code != "waitsForWriting" {
			t.Errorf("in the outbox: %+v", i)
		}
	}

	// It also counts for what was put there before, and for what is due later.
	e.must(e.service.Start())
	failed := func(n int) func([]Item) bool {
		return func(list []Item) bool {
			return len(slices.DeleteFunc(slices.Clone(list), func(i Item) bool { return i.State != Failed })) == n
		}
	}
	e.wait("what was to go out now", failed(2))
	e.shift(later, time.Now().Add(-time.Second))
	e.service.poke()
	for _, i := range e.wait("what was to go out later", failed(3)) {
		if i.Error == nil || i.Error[0].Code != "accountReadOnly" {
			t.Errorf("reason: %+v", i.Error)
		}
	}
	e.set(func() {
		if len(e.received) != 0 || e.logins != 0 {
			t.Errorf("%d messages, %d logins", len(e.received), e.logins)
		}
	})

	// The user can still take a message out, and send it from another address.
	back, err := e.service.Edit(ctx, userID, later)
	e.must(err)
	d, err := e.service.Draft(ctx, userID, back)
	e.must(err)
	if d.SenderID != 0 {
		t.Errorf("the draft proposes sender %d", d.SenderID)
	}
	other := e.writable()
	e.must(e.service.UpdateDraft(ctx, userID, back, Content{SenderID: other.Senders()[0].ID, To: "bob@x.test", Subject: "From the other one"}))
	_, err = e.service.Queue(ctx, userID, 0, back, When{})
	e.must(err)
	e.wait("from the other address", func(list []Item) bool { return len(list) == 2 })
	e.set(func() {
		if len(e.received) != 1 || e.received[0].from != "other@example.test" {
			t.Errorf("received %+v", e.received)
		}
	})

	// Switching back needs nothing, but what has failed waits for the user.
	e.readOnly(false)
	if d, err := e.service.Draft(ctx, userID, draft); err != nil || d.SenderID != e.sender {
		t.Errorf("the draft has lost its sender: %+v, %v", d.Content, err)
	}
	e.wait("still there", failed(2))
	e.must(e.service.Retry(ctx, userID, 0, now))
	e.wait("sent after switching back", func(list []Item) bool { return len(list) == 1 })
}

func second[T any](_ T, err error) error { return err }

// TestSentCopyWaits is about a message that was sent right before the account became
// read-only: only the copy is missing.
func TestSentCopyWaits(t *testing.T) {
	b := newBox(t, imap.CapUIDPlus)
	ctx := context.Background()
	id, err := b.service.Queue(ctx, userID, 0, b.write("one"), When{})
	b.must(err)
	b.must(b.service.storeSuccess(ctx, message{id: id, userID: userID}, true))
	b.readOnly(true)
	b.service.attempt(ctx, id)
	if list := b.outbox(); len(list) != 1 || list[0].State != Sent || list[0].Error[0].Code != "accountReadOnly" {
		t.Errorf("outbox = %+v", list)
	}
	b.folder = "Sent"
	b.expect("")
	b.readOnly(false)
	b.service.attempt(ctx, id)
	b.expect("one")
	if list := b.outbox(); len(list) != 0 {
		t.Errorf("outbox = %+v", list)
	}
}

// TestDraftsStayAwayFromAReadOnlyAccount is about the copies, which are made in the
// background and never ask who may do it.
func TestDraftsStayAwayFromAReadOnlyAccount(t *testing.T) {
	eachServer(t, func(t *testing.T, b *box) {
		ctx := context.Background()
		id, sent, gone := b.write("one"), b.write("sent"), b.write("gone")
		b.mustRun()
		b.expect("one, sent, gone")
		b.put(foreignVersion("theirs@x", "theirs"))
		b.synced()
		b.expectList("gone", "one", "sent", "theirs elsewhere")
		b.readOnly(true)
		b.mark(b.uids()[0], true) // another program deletes the copy of the first one
		b.synced()
		before := b.uids()
		// As the browser stores it: without the address, but still in the account.
		change := func(id int64, subject string) {
			t.Helper()
			b.must(b.service.UpdateDraft(ctx, userID, id, Content{AccountID: b.account, To: "bob@x.test", Subject: subject, Text: "Hello"}))
		}
		change(id, "two")
		b.must(b.service.CloseDraft(ctx, userID, id))
		b.must(b.service.DeleteDraft(ctx, userID, gone))
		_, err := b.db.Exec(`DELETE FROM drafts WHERE id = ?`, sent)
		b.must(err)
		change(b.write("three"), "three, too")
		b.mustRun()
		b.must(b.service.Start()) // the same by itself
		b.service.pokeCopies()
		b.must(b.service.CloseDraft(ctx, userID, id))
		b.service.Close()
		if got := b.uids(); !slices.Equal(got, before) {
			t.Errorf("on the server: %v, want %v (%s)", got, before, b.subjects())
		}
		// Those of other programs cannot be gone on with, so they are not proposed.
		b.expectList("two", "three, too")

		// Drafts from another account are copied there, and leave this one alone.
		b.must(b.service.UpdateDraft(ctx, userID, id, Content{SenderID: b.unreachable(), Subject: "two"}))
		if b.run() == nil {
			t.Error("copied to nowhere")
		}
		if got := b.uids(); !slices.Equal(got, before) {
			t.Errorf("after changing the sender: %v, want %v", got, before)
		}

		b.readOnly(false)
		b.must(b.service.UpdateDraft(ctx, userID, id, Content{SenderID: b.sender, To: "bob@x.test", Subject: "four"}))
		b.mustRun()
		b.synced()
		got := []string{}
		for _, m := range b.onServer() {
			got = append(got, m.Subject)
		}
		slices.Sort(got)
		if want := []string{"four", "theirs", "three, too"}; !slices.Equal(got, want) {
			t.Errorf("after switching back: %q, want %q", got, want)
		}
	})
}

// unreachable is the address of an account whose server does not answer.
func (b *box) unreachable() (senderID int64) {
	b.t.Helper()
	a, err := b.store.Create(context.Background(), userID, accounts.Settings{Enabled: true, Mail: &accounts.MailSettings{Email: "b@example.test", Username: "b", SaveDrafts: true, IMAPHost: "127.0.0.1", IMAPPort: 1, IMAPSecurity: connect.None, SMTPHost: "127.0.0.1", SMTPPort: 1, SMTPSecurity: connect.None}}, accounts.MailPassword("x"))
	b.must(err)
	return a.Senders()[0].ID
}
