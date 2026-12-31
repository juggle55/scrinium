package send

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/mail/pgp"
)

const (
	login      = 7 // the session of alice
	passphrase = "correct horse battery"
)

// giveKeys makes keys for alice and bob, who know each other.
func (e *env) giveKeys() {
	e.t.Helper()
	ctx := context.Background()
	e.must(e.keys.Generate(ctx, userID, login, "Alice", []string{"alice@example.test"}, passphrase))
	e.must(e.keys.Generate(ctx, 2, 8, "Bob", []string{"bob@example.test"}, passphrase))
	for _, from := range [][2]int64{{userID, 2}, {2, userID}} {
		list, err := e.keys.Own(ctx, from[0], 0)
		e.must(err)
		_, err = e.keys.AddOthers(ctx, from[1], []byte(list[0].Public), "", pgp.FromFile, false)
		e.must(err)
	}
}

// secret stores a draft for bob.
func (e *env) secret(change func(c *Content)) int64 {
	e.t.Helper()
	d, err := e.service.CreateDraft(context.Background(), userID, e.sender, mime.Outgoing{})
	e.must(err)
	c := Content{SenderID: e.sender, To: "bob@example.test", Subject: "Hi", Text: "Very secret", Encrypt: true, Sign: true}
	if change != nil {
		change(&c)
	}
	e.must(e.service.UpdateDraft(context.Background(), userID, d.ID, c))
	return d.ID
}

func (e *env) soon(ok func() bool) {
	e.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		e.mu.Lock()
		done := ok()
		e.mu.Unlock()
		if done {
			return
		}
	}
	e.t.Fatal("nothing has happened")
}

func (e *env) reads(user, session int64, raw string) (*mime.Message, pgp.Protection) {
	e.t.Helper()
	m, p, err := e.keys.Reveal(context.Background(), user, session, mime.Parse([]byte(raw)))
	e.must(err)
	return m, p
}

func TestSendingSealed(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.giveKeys()
	e.must(e.service.Start())
	id := e.secret(nil)
	_, err := e.service.Queue(context.Background(), userID, login, id, When{})
	e.must(err)
	e.soon(func() bool { return len(e.received) == 1 && len(e.saved) == 1 })
	for who, raw := range map[int64]string{2: e.received[0].data, userID: e.saved[0]} {
		if strings.Contains(raw, "secret") {
			t.Fatalf("everybody can read it:\n%s", raw)
		}
		m, p := e.reads(who, map[int64]int64{2: 8, userID: login}[who], raw)
		if p.State != pgp.Open || p.Signature != pgp.Valid || !strings.HasPrefix(m.Text, "Very secret") || m.Subject != "Hi" || len(m.Parts) != 1 {
			t.Errorf("for %d: %+v, %+v", who, m, p)
		}
	}
}

func TestSealedNeedsTheRightThings(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.giveKeys()
	var wrong *invalid.Error
	for name, tt := range map[string]struct {
		change  func(c *Content)
		session int64
		want    error
	}{
		"locked":              {nil, 99, pgp.ErrLocked},
		"nobody's key":        {func(c *Content) { c.To = "bob@example.test, eve@example.test" }, login, nil},
		"a blind copy":        {func(c *Content) { c.Bcc = "bob@example.test" }, login, nil},
		"only signed, locked": {func(c *Content) { c.Encrypt = false }, 99, pgp.ErrLocked},
	} {
		id := e.secret(tt.change)
		_, err := e.service.Queue(context.Background(), userID, tt.session, id, When{})
		if tt.want != nil && !errors.Is(err, tt.want) || tt.want == nil && !errors.As(err, &wrong) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if n := len(e.outbox()); n != 0 {
		t.Errorf("%d are in the outbox", n)
	}
	// Without a signature, nobody has to enter anything.
	_, err := e.service.Queue(context.Background(), userID, 99, e.secret(func(c *Content) { c.Sign = false }), When{Wait: time.Hour})
	e.must(err)
}

// A scheduled message is ready when nobody is there, with the date of that time.
func TestSealedLater(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.giveKeys()
	ctx := context.Background()
	at := time.Now().Add(time.Hour).Truncate(time.Second)
	id, err := e.service.Queue(ctx, userID, login, e.secret(nil), When{At: at})
	e.must(err)
	date := func() time.Time {
		t.Helper()
		var raw string
		e.must(e.db.QueryRow(`SELECT message FROM outbox`).Scan(&raw))
		m, p := e.reads(2, 8, raw)
		if p.State != pgp.Open || p.Signature != pgp.Valid {
			t.Errorf("%+v", p)
		}
		return m.Date
	}
	if !date().Equal(at) {
		t.Errorf("date %v, want %v", date(), at)
	}
	later := at.Add(time.Hour)
	if err := e.service.Reschedule(ctx, userID, 99, id, later); !errors.Is(err, pgp.ErrLocked) {
		t.Errorf("another time without the passphrase: %v", err)
	}
	e.must(e.service.Reschedule(ctx, userID, login, id, later))
	if !date().Equal(later) {
		t.Errorf("date %v, want %v", date(), later)
	}
	if err := e.service.Retry(ctx, userID, 99, id); !errors.Is(err, pgp.ErrLocked) {
		t.Errorf("now, without the passphrase: %v", err)
	}
	e.must(e.service.Retry(ctx, userID, login, id))
	if got := date(); time.Since(got).Abs() > time.Minute {
		t.Errorf("sent now, but from %v", got)
	}
	// Whatever goes wrong: it never goes out in another way than the user wanted.
	_, err = e.db.Exec(`UPDATE outbox SET message = x'', next_attempt_at = '2020-01-01T00:00:00.000Z'`)
	e.must(err)
	e.must(e.service.Start())
	e.soon(func() bool { list := e.outbox(); return len(list) == 1 && list[0].State == Failed })
	if len(e.received) != 0 {
		t.Errorf("it was sent: %+v", e.received)
	}
}

func TestSealedDraftCopies(t *testing.T) {
	t.Parallel()
	b := newBox(t, imap.CapUIDPlus)
	b.giveKeys()
	id := b.write("plain")
	b.mustRun()
	if got := b.onServer(); len(got) != 1 || !strings.Contains(got[0].raw, "plain") {
		t.Fatalf("%+v", got)
	}
	d, err := b.service.Draft(ctxOf(b), userID, id)
	b.must(err)
	d.Encrypt, d.Text = true, "Very secret"
	b.must(b.service.UpdateDraft(ctxOf(b), userID, id, d.Content))
	b.mustRun()
	got := b.onServer()
	if len(got) != 1 || strings.Contains(got[0].raw, "secret") {
		t.Fatalf("the copy: %+v", got)
	}
	if m, p := b.reads(userID, login, got[0].raw); p.State != pgp.Open || !strings.HasPrefix(m.Text, "Very secret") {
		t.Errorf("%+v", p)
	}
	before := got[0].uid
	b.mustRun() // nothing has changed
	if got := b.onServer(); len(got) != 1 || got[0].uid != before {
		t.Error("it was stored again, although nothing has changed")
	}

	// Without the key, there is no copy that others could read.
	list, err := b.keys.Own(ctxOf(b), userID, login)
	b.must(err)
	b.must(b.keys.DeleteOwn(ctxOf(b), userID, list[0].ID))
	d.Text = "Even more secret"
	b.must(b.service.UpdateDraft(ctxOf(b), userID, id, d.Content))
	b.mustRun()
	if d, err = b.service.Draft(ctxOf(b), userID, id); err != nil || d.Notice != CopyRefused {
		t.Errorf("notice %q, %v", d.Notice, err)
	}
	if slices.ContainsFunc(b.onServer(), func(s stored) bool { return strings.Contains(s.raw, "more secret") }) {
		t.Error("everybody can read the copy")
	}
}

func ctxOf(b *box) context.Context { return b.t.Context() }
