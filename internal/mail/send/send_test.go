package send

import (
	"context"
	"database/sql"
	"errors"
	"github.com/juggle55/scrinium/internal/mail/rich"
	"io"
	"log"
	"net"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/mail/pgp"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
	"github.com/juggle55/scrinium/internal/secrets"
)

const userID, password = 1, "secret-password"

// env is an SMTP server whose answers the test chooses, a stand-in for the
// Sent folder, and the service.
type env struct {
	t       *testing.T
	db      *sql.DB
	store   *accounts.Store
	hub     *events.Hub
	service *Service
	keys    *pgp.Service
	account int64
	sender  int64

	mu       sync.Mutex
	login    error
	mail     error
	rcpt     map[string]error
	data     func() error // called when the message has arrived
	received []received
	logins   int
	saveErr  error
	saved    []string
}

type received struct {
	from string
	to   []string
	data string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, hub: events.NewHub(), rcpt: map[string]error{}}
	srv := smtp.NewServer(e)
	srv.Domain, srv.AllowInsecureAuth, srv.ErrorLog = "test", true, log.New(io.Discard, "", 0)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	e.must(err)
	go srv.Serve(l) //nolint:errcheck
	t.Cleanup(func() { srv.Close() })

	e.db, err = db.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	e.must(err)
	t.Cleanup(func() { e.db.Close() })
	_, err = e.db.Exec(`INSERT INTO users (id, name, password_hash) VALUES (1, 'alice', 'x'), (2, 'bob', 'x')`)
	e.must(err)
	box, err := secrets.New(make([]byte, 32))
	e.must(err)
	e.store, e.keys = accounts.NewStore(e.db, box), pgp.New(e.db, box)
	a, err := e.store.Create(context.Background(), userID, accounts.Settings{Enabled: true, Mail: &accounts.MailSettings{Email: "alice@example.test", Username: "alice", SaveSent: true, IMAPHost: "127.0.0.1", IMAPPort: 1, IMAPSecurity: connect.None, SMTPHost: "127.0.0.1", SMTPPort: l.Addr().(*net.TCPAddr).Port, SMTPSecurity: connect.None}}, accounts.MailPassword(password))
	e.must(err)
	e.account, e.sender = a.ID, a.Senders()[0].ID
	e.newService()
	return e
}

func (e *env) newService() {
	s := NewService(e.db, e.store, e, e.keys, e.hub, Options{
		MaxUpload: 1000, MinBackoff: 20 * time.Millisecond, MaxBackoff: 50 * time.Millisecond, Grace: 200 * time.Millisecond})
	e.service = s
	e.t.Cleanup(s.Close)
}

func (e *env) must(err error) {
	e.t.Helper()
	if err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) set(f func()) { e.mu.Lock(); defer e.mu.Unlock(); f() }

var errPanics = errors.New("panics")

func (e *env) SaveSent(_ context.Context, _ int64, raw []byte, _ string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.saveErr == errPanics {
		panic(e.saveErr)
	}
	if e.saveErr == nil {
		e.saved = append(e.saved, string(raw))
	}
	return e.saveErr
}

func (e *env) OpenDrafts(context.Context, int64) (*mailsync.DraftFolder, error) {
	return nil, errors.New("no drafts here")
}

func (e *env) NewSession(*smtp.Conn) (smtp.Session, error) { return &session{env: e}, nil }

type session struct {
	env *env
	msg received
}

func (s *session) Reset()                   { s.msg = received{} }
func (s *session) Logout() error            { return nil }
func (s *session) AuthMechanisms() []string { return []string{sasl.Plain} }
func (s *session) Auth(string) (sasl.Server, error) {
	return sasl.NewPlainServer(func(_, _, _ string) error {
		s.env.mu.Lock()
		defer s.env.mu.Unlock()
		s.env.logins++
		return s.env.login
	}), nil
}
func (s *session) Mail(from string, _ *smtp.MailOptions) error {
	s.env.mu.Lock()
	defer s.env.mu.Unlock()
	s.msg.from = from
	return s.env.mail
}
func (s *session) Rcpt(to string, _ *smtp.RcptOptions) error {
	s.env.mu.Lock()
	defer s.env.mu.Unlock()
	s.msg.to = append(s.msg.to, to)
	return s.env.rcpt[to]
}
func (s *session) Data(r io.Reader) error {
	b, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	s.msg.data = string(b)
	s.env.mu.Lock()
	answer := s.env.data
	s.env.mu.Unlock()
	if answer != nil {
		if err := answer(); err != nil {
			return err
		}
	}
	s.env.mu.Lock()
	defer s.env.mu.Unlock()
	s.env.received = append(s.env.received, s.msg)
	return nil
}

// draft stores a complete draft.
func (e *env) draft(to string) int64 {
	e.t.Helper()
	ctx := context.Background()
	d, err := e.service.CreateDraft(ctx, userID, e.sender, mime.Outgoing{})
	e.must(err)
	e.must(e.service.UpdateDraft(ctx, userID, d.ID, Content{SenderID: e.sender, To: to, Subject: "Hi", Text: "Hello"}))
	return d.ID
}

func (e *env) queue(to string) (draftID, id int64) {
	e.t.Helper()
	draftID = e.draft(to)
	id, err := e.service.Queue(context.Background(), userID, 0, draftID, When{})
	e.must(err)
	return draftID, id
}

func (e *env) outbox() []Item {
	e.t.Helper()
	list, err := e.service.Outbox(context.Background(), userID)
	e.must(err)
	return list
}

// attempts is how often the only message in the outbox was tried without success.
func (e *env) attempts() (n int) {
	e.t.Helper()
	e.must(e.db.QueryRow(`SELECT attempts FROM outbox`).Scan(&n))
	return n
}

// wait returns the outbox as soon as ok accepts it.
func (e *env) wait(what string, ok func([]Item) bool) []Item {
	e.t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(2 * time.Millisecond) {
		list := e.outbox()
		if ok(list) {
			return list
		}
		if time.Now().After(deadline) {
			e.t.Fatalf("%s: outbox = %+v", what, list)
		}
	}
}

func empty(list []Item) bool { return len(list) == 0 }
func in(state State) func([]Item) bool {
	return func(list []Item) bool { return len(list) == 1 && list[0].State == state }
}

func (e *env) drafts() int {
	var n int
	e.must(e.db.QueryRow(`SELECT COUNT(*) FROM drafts`).Scan(&n))
	return n
}

func TestSend(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	id := e.draft("")
	_, err := e.service.AddUpload(ctx, userID, id, mime.Attachment{Name: "a.txt", Type: "text/plain", Data: []byte("file")})
	e.must(err)
	e.must(e.service.UpdateDraft(ctx, userID, id, Content{SenderID: e.sender, To: "Bob <bob@x.test>", Cc: "carol@x.test, BOB@x.test",
		Bcc: "secret@x.test", Subject: "Hi", Text: "Hello"}))
	_, err = e.service.Queue(ctx, userID, 0, id, When{})
	e.must(err)
	if _, err := e.service.Queue(ctx, userID, 0, id, When{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("sent twice: %v", err)
	}
	if err := e.service.UpdateDraft(ctx, userID, id, Content{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("changed after sending: %v", err)
	}
	e.must(e.service.Start())
	e.wait("sent", empty)

	if len(e.received) != 1 || len(e.saved) != 1 || e.drafts() != 0 {
		t.Fatalf("%d received, %d saved, %d drafts left", len(e.received), len(e.saved), e.drafts())
	}
	m := e.received[0]
	if m.from != "alice@example.test" || !slices.Equal(m.to, []string{"bob@x.test", "carol@x.test", "secret@x.test"}) {
		t.Errorf("envelope = %+v", m)
	}
	if strings.Contains(m.data, "secret") || strings.Contains(m.data, "Bcc") {
		t.Errorf("shows the blind copy:\n%s", m.data)
	}
	if e.saved[0] != "Bcc: <secret@x.test>\r\n"+m.data {
		t.Errorf("saved another message:\n%s", e.saved[0])
	}
	p := mime.Parse([]byte(m.data))
	if p.Text != "Hello\n" || len(p.Parts) != 1 || string(p.Parts[0].Data) != "file" || !strings.HasSuffix(p.MessageID, "@example.test") {
		t.Errorf("message = %+v", p)
	}
}

func TestTemporaryFailureThenSuccess(t *testing.T) {
	e := newEnv(t)
	tries := 0
	e.data = func() error {
		if tries++; tries < 3 {
			return &smtp.SMTPError{Code: 451, Message: "Try later"}
		}
		return nil
	}
	e.queue("bob@x.test")
	e.must(e.service.Start())
	list := e.wait("failed once", func(l []Item) bool { return empty(l) || l[0].Error != nil })
	if len(list) == 1 && !strings.Contains(list[0].Error.String(), "Try later") {
		t.Errorf("error = %q", list[0].Error)
	}
	e.wait("sent", empty)
	if tries != 3 || len(e.received) != 1 {
		t.Errorf("%d tries, %d received", tries, len(e.received))
	}
}

func TestPermanentFailureThenEdit(t *testing.T) {
	e := newEnv(t)
	e.rcpt["typo@x.test"] = &smtp.SMTPError{Code: 550, Message: "No such user"}
	draft, id := e.queue("bob@x.test, typo@x.test")
	e.must(e.service.Start())
	list := e.wait("refused", in(Failed))
	if want := "The server does not accept the recipient typo@x.test. Nobody has received the message. It says: No such user"; list[0].Error.String() != want {
		t.Errorf("error = %q", list[0].Error)
	}
	time.Sleep(100 * time.Millisecond) // longer than the backoff
	if e.logins != 1 || len(e.received) != 0 {
		t.Errorf("%d attempts, %d received", e.logins, len(e.received))
	}

	ctx := context.Background()
	if _, err := e.service.Edit(ctx, 2, id); !errors.Is(err, ErrNotFound) {
		t.Errorf("bob edits: %v", err)
	}
	got, err := e.service.Edit(ctx, userID, id)
	e.must(err)
	d, err := e.service.Draft(ctx, userID, got)
	e.must(err)
	if got != draft || d.Text != "Hello" || len(e.outbox()) != 0 {
		t.Errorf("draft = %+v", d)
	}
	e.must(e.service.UpdateDraft(ctx, userID, got, Content{SenderID: e.sender, To: "bob@x.test"}))
	_, err = e.service.Queue(ctx, userID, 0, got, When{})
	e.must(err)
	e.wait("sent", empty)
}

func TestWrongPasswordIsNotRepeated(t *testing.T) {
	e := newEnv(t)
	e.login = &smtp.SMTPError{Code: 535, Message: "Bad credentials"}
	_, id := e.queue("bob@x.test")
	e.must(e.service.Start())
	e.wait("refused", in(Failed))
	e.set(func() { e.login = nil })
	e.must(e.service.Retry(context.Background(), userID, 0, id))
	e.wait("sent", empty)
	if e.logins != 2 {
		t.Errorf("%d logins", e.logins)
	}
}

// The server got the message, but its answer never arrives.
func TestUnclearIsNotRepeated(t *testing.T) {
	e := newEnv(t)
	proxy := e.breakingProxy()
	_, id := e.queue("bob@x.test")
	e.must(e.service.Start())
	e.wait("unclear", in(Unclear))
	time.Sleep(100 * time.Millisecond)
	if e.logins != 1 || len(e.saved) != 0 {
		t.Errorf("%d attempts, %d saved", e.logins, len(e.saved))
	}
	proxy.set(false)
	e.must(e.service.Retry(context.Background(), userID, 0, id))
	e.wait("sent", empty)
	a, b := mime.Parse([]byte(e.received[0].data)), mime.Parse([]byte(e.received[1].data))
	if a.MessageID != b.MessageID { // it lets servers drop the second one
		t.Error("the message id changed")
	}
}

type proxy struct {
	mu       sync.Mutex
	breaking bool
}

func (p *proxy) set(b bool) { p.mu.Lock(); p.breaking = b; p.mu.Unlock() }

// breakingProxy closes the connection instead of passing on the answer that
// follows the end of a message.
func (e *env) breakingProxy() *proxy {
	e.t.Helper()
	p := &proxy{breaking: true}
	var port int
	e.must(e.db.QueryRow(`SELECT smtp_port FROM mail_settings`).Scan(&port))
	l, err := net.Listen("tcp", "127.0.0.1:0")
	e.must(err)
	e.t.Cleanup(func() { l.Close() })
	_, err = e.db.Exec(`UPDATE mail_settings SET smtp_port = ?`, l.Addr().(*net.TCPAddr).Port)
	e.must(err)
	go func() {
		for {
			client, err := l.Accept()
			if err != nil {
				return
			}
			server, err := net.DialTCP("tcp", nil, &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: port})
			if err != nil {
				return
			}
			go io.Copy(server, client) //nolint:errcheck
			go func() {
				defer client.Close()
				defer server.Close()
				buf, inData := make([]byte, 4096), false
				for {
					n, err := server.Read(buf)
					if err != nil {
						return
					}
					p.mu.Lock()
					broken := p.breaking && inData
					p.mu.Unlock()
					if broken {
						return
					}
					inData = strings.HasPrefix(string(buf[:n]), "354")
					client.Write(buf[:n]) //nolint:errcheck
				}
			}()
		}
	}()
	return p
}

func TestRestart(t *testing.T) {
	e := newEnv(t)
	e.queue("bob@x.test")
	e.service.Close() // never started
	e.newService()
	hold := make(chan struct{})
	e.data = func() error { <-hold; return nil }
	e.must(e.service.Start())
	e.wait("handing over", in(Sending))
	if err := e.service.Discard(context.Background(), userID, e.outbox()[0].ID); !errors.Is(err, ErrBusy) {
		t.Errorf("discard while sending: %v", err)
	}
	if err := e.service.Discard(context.Background(), 2, e.outbox()[0].ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("bob's discard while sending: %v", err)
	}
	e.service.Close() // waits for the grace period, then gives up
	close(hold)
	e.newService()
	if list := e.wait("after the interruption", in(Unclear)); list[0].Error == nil {
		t.Error("no explanation")
	}

	// A crash leaves the state behind that was stored last.
	_, err := e.db.Exec(`UPDATE outbox SET state = 'sending', error_text = ''`)
	e.must(err)
	e.must(e.service.Start())
	list := e.wait("after a crash", in(Unclear))

	// Before migration 0012 there was only the text. 0043 makes this of it.
	_, err = e.db.Exec(`UPDATE outbox SET error_text = '[{"text":"Old text."}]'`)
	e.must(err)
	if old := e.outbox()[0].Error; old.String() != "Old text." || old[0].Code != "" {
		t.Errorf("old error = %+v", old)
	}
	e.must(e.service.Discard(context.Background(), userID, list[0].ID))
	if len(e.outbox()) != 0 || e.drafts() != 0 {
		t.Error("not discarded")
	}
}

func TestStoppingDoesNotCountAsFailure(t *testing.T) {
	e := newEnv(t)
	l, err := net.Listen("tcp", "127.0.0.1:0") // accepts, but never says anything
	e.must(err)
	defer l.Close()
	_, err = e.db.Exec(`UPDATE mail_settings SET smtp_port = ?`, l.Addr().(*net.TCPAddr).Port)
	e.must(err)
	e.queue("bob@x.test")
	e.must(e.service.Start())
	e.wait("connecting", in(Sending))
	e.service.Close()
	if list := e.outbox(); !in(Queued)(list) || e.attempts() != 0 || list[0].Error != nil {
		t.Errorf("outbox = %+v", list)
	}
}

func TestOnlyTheCopyIsRepeated(t *testing.T) {
	for _, saveErr := range []error{errors.New("no"), errPanics} {
		t.Run(saveErr.Error(), func(t *testing.T) { testCopyIsRepeated(t, saveErr) })
	}
}

func testCopyIsRepeated(t *testing.T, saveErr error) {
	e := newEnv(t)
	e.saveErr = saveErr
	e.queue("bob@x.test")
	e.must(e.service.Start())
	e.wait("copy failed twice", func(l []Item) bool { return in(Sent)(l) && e.attempts() > 1 })
	if e.drafts() != 0 {
		t.Error("the draft of a sent message is still there")
	}
	id, err := e.outbox()[0].ID, ErrBusy
	for errors.Is(err, ErrBusy) { // it is just being tried again
		_, err = e.service.Edit(context.Background(), userID, id)
	}
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("edited a sent message: %v", err)
	}
	e.set(func() { e.saveErr = nil })
	e.wait("copied", empty)
	if len(e.received) != 1 || len(e.saved) != 1 {
		t.Errorf("%d received, %d saved", len(e.received), len(e.saved))
	}
}

func TestNoCopyIfTheProviderSavesIt(t *testing.T) {
	e := newEnv(t)
	_, err := e.db.Exec(`UPDATE mail_settings SET save_sent = 0`)
	e.must(err)
	e.queue("bob@x.test")
	e.must(e.service.Start())
	e.wait("sent", empty)
	if len(e.received) != 1 || len(e.saved) != 0 || e.drafts() != 0 {
		t.Errorf("%d received, %d saved, %d drafts", len(e.received), len(e.saved), e.drafts())
	}
}

func TestAccountWithUnsentMessages(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	_, id := e.queue("bob@x.test")
	other := e.draft("carol@x.test")
	if err := e.store.Delete(ctx, userID, e.account); !errors.Is(err, accounts.ErrUnsent) {
		t.Fatalf("delete: %v", err)
	}
	e.must(e.service.Discard(ctx, userID, id))
	e.must(e.store.Delete(ctx, userID, e.account))
	d, err := e.service.Draft(ctx, userID, other)
	e.must(err)
	if d.AccountID != 0 || d.To != "carol@x.test" {
		t.Errorf("draft = %+v", d)
	}
	var wrong *invalid.Error
	if _, err := e.service.Queue(ctx, userID, 0, other, When{}); !errors.As(err, &wrong) {
		t.Errorf("sent without an account: %v", err)
	}
}

func TestDrafts(t *testing.T) {
	e := newEnv(t)
	ctx, s := context.Background(), e.service
	d, err := s.CreateDraft(ctx, userID, e.sender, mime.Outgoing{Subject: "Fwd: x", Attachments: []mime.Attachment{{Name: "../a", Data: nil}}})
	e.must(err)
	if len(d.Attachments) != 1 || d.Attachments[0].Name != "a" || d.AccountID != e.account {
		t.Errorf("draft = %+v", d)
	}
	list, err := s.Drafts(ctx, userID)
	e.must(err)
	if len(list) != 0 {
		t.Error("an untouched draft is listed")
	}
	u, err := s.AddUpload(ctx, userID, d.ID, mime.Attachment{Name: "b", Data: make([]byte, 900)})
	e.must(err)
	if _, err := s.AddUpload(ctx, userID, d.ID, mime.Attachment{Name: "c", Data: make([]byte, 101)}); !errors.Is(err, ErrTooLarge) {
		t.Errorf("limit: %v", err)
	}
	if list, err = s.Drafts(ctx, userID); err != nil || len(list) != 1 {
		t.Errorf("drafts = %+v, %v", list, err)
	}

	const bob = 2
	for name, err := range map[string]error{
		"update":        s.UpdateDraft(ctx, bob, d.ID, Content{}),
		"delete":        s.DeleteDraft(ctx, bob, d.ID),
		"delete upload": s.DeleteUpload(ctx, bob, u.ID),
		"upload":        func() error { _, err := s.AddUpload(ctx, bob, d.ID, mime.Attachment{}); return err }(),
		"read":          func() error { _, err := s.Draft(ctx, bob, d.ID); return err }(),
		"send":          func() error { _, err := s.Queue(ctx, bob, 0, d.ID, When{}); return err }(),
	} {
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("bob's %s: %v", name, err)
		}
	}
	b, err := s.CreateDraft(ctx, bob, e.sender, mime.Outgoing{}) // alice's account
	e.must(err)
	if b.AccountID != 0 {
		t.Error("bob can use alice's account")
	}

	e.must(s.DeleteUpload(ctx, userID, u.ID))
	e.must(s.DeleteDraft(ctx, userID, d.ID))
	var left int
	e.must(e.db.QueryRow(`SELECT COUNT(*) FROM uploads`).Scan(&left))
	if left != 0 {
		t.Error("attachments outlive their draft")
	}

	for _, c := range []Content{{To: ""}, {To: "nobody"}, {To: "a@x.test", Cc: "x"}, {To: "a@x.test", Bcc: "ü@x.test"}} {
		c.SenderID = e.sender
		id := e.draft("x")
		e.must(s.UpdateDraft(ctx, userID, id, c))
		var wrong *invalid.Error
		if _, err := s.Queue(ctx, userID, 0, id, When{}); !errors.As(err, &wrong) {
			t.Errorf("%+v: %v", c, err)
		}
	}
}

func (e *env) addSender(in accounts.NewSender) int64 {
	e.t.Helper()
	s, err := e.store.AddSender(context.Background(), userID, e.account, in)
	e.must(err)
	return s.ID
}

func TestSendFromAnotherAddress(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	shop := e.addSender(accounts.NewSender{Address: "shop@other.test", Name: "Müller, Jörg", Signature: "Jörg"})
	d, err := e.service.CreateDraft(ctx, userID, shop, mime.Outgoing{Text: "\n\nBob wrote:\n> Hi\n"})
	e.must(err)
	if d.Text != "\n\n-- \nJörg\n\nBob wrote:\n> Hi\n" || d.SenderID != shop || d.AccountID != e.account {
		t.Errorf("draft = %+v", d)
	}
	d.To = "bob@x.test"
	e.must(e.service.UpdateDraft(ctx, userID, d.ID, d.Content))
	_, err = e.service.Queue(ctx, userID, 0, d.ID, When{})
	e.must(err)
	e.must(e.service.Start())
	e.wait("sent", empty)
	m := mime.Parse([]byte(e.received[0].data))
	if e.received[0].from != "shop@other.test" || m.From[0] != (mime.Address{Name: "Müller, Jörg", Addr: "shop@other.test"}) || !strings.HasSuffix(m.MessageID, "@other.test") {
		t.Errorf("sent from %s, %+v, id %s", e.received[0].from, m.From, m.MessageID)
	}
	if strings.Count(m.Text, "Jörg") != 1 {
		t.Errorf("text = %q", m.Text)
	}
}

func TestRemovedSender(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	shop := e.addSender(accounts.NewSender{Address: "shop@x.test"})
	waiting, later := e.draft("bob@x.test"), e.draft("bob@x.test")
	for _, id := range []int64{waiting, later} {
		e.must(e.service.UpdateDraft(ctx, userID, id, Content{SenderID: shop, To: "bob@x.test"}))
	}
	item, err := e.service.Queue(ctx, userID, 0, waiting, When{})
	e.must(err)
	e.must(e.store.RemoveSender(ctx, userID, e.account, shop))
	d, err := e.service.Draft(ctx, userID, later)
	e.must(err)
	if d.SenderID != 0 || d.AccountID != e.account {
		t.Errorf("draft = %+v", d.Content)
	}
	e.must(e.service.UpdateDraft(ctx, userID, later, d.Content)) // as the browser does while typing
	var wrong *invalid.Error
	if _, err := e.service.Queue(ctx, userID, 0, later, When{}); !errors.As(err, &wrong) {
		t.Errorf("sent from some other address: %v", err)
	}
	d.SenderID = e.sender
	e.must(e.service.UpdateDraft(ctx, userID, later, d.Content))
	_, err = e.service.Queue(ctx, userID, 0, later, When{})
	e.must(err)

	// What waits in the outbox goes out as it is.
	e.must(e.service.Start())
	e.wait("sent", empty)
	if e.received[0].from != "shop@x.test" || e.received[1].from != "alice@example.test" {
		t.Errorf("item %d: received %+v", item, e.received)
	}
}

// Whoever sees that a message has failed can change it, and hears of it when that
// is possible.
func TestResultIsShownAfterTheAttempt(t *testing.T) {
	e := newEnv(t)
	_, id := e.queue("bob@x.test")
	s := e.service
	_, err := e.db.Exec(`UPDATE outbox SET state = 'failed'`)
	e.must(err)
	s.active[id] = e.account
	if !in(Sending)(e.outbox()) {
		t.Errorf("outbox = %+v during the attempt", e.outbox())
	}
	delete(s.active, id)
	if !in(Failed)(e.outbox()) {
		t.Errorf("outbox = %+v after the attempt", e.outbox())
	}

	_, err = e.db.Exec(`UPDATE outbox SET state = 'queued'`)
	e.must(err)
	e.mail = &smtp.SMTPError{Code: 550, Message: "No"}
	var last atomic.Int64
	e.hub.Listen(func(_ int64, ev events.Event) {
		if ev.Type == events.TypeOutboxChanged {
			s.mu.Lock()
			defer s.mu.Unlock()
			last.Store(int64(len(s.active)) + 1)
		}
	})
	e.must(s.Start())
	e.wait("failed", in(Failed))
	for deadline := time.Now().Add(5 * time.Second); last.Load() != 1; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the last event came before the attempt was over")
		}
	}
}

func TestSenderIsRefused(t *testing.T) {
	enhanced := smtp.EnhancedCode{5, 7, 1}
	for name, set := range map[string]func(e *env, err error){
		"MAIL": func(e *env, err error) { e.mail = err },
		"RCPT": func(e *env, err error) { e.rcpt["bob@x.test"] = err },
		"DATA": func(e *env, err error) { e.data = func() error { return err } },
	} {
		for _, refusal := range []*smtp.SMTPError{
			{Code: 554, EnhancedCode: smtp.EnhancedCode{5, 7, 60}, Message: "SMTP; Client does not have permissions to send as this sender"},
			{Code: 554, EnhancedCode: smtp.EnhancedCode{5, 2, 0}, Message: "STOREDRV.Submission.Exception:SendAsDeniedException"},
			{Code: 553, EnhancedCode: enhanced, Message: "<shop@x.test>: Sender address rejected: not owned by user alice"},
		} {
			t.Run(name+" "+refusal.Message[:8], func(t *testing.T) {
				e := newEnv(t)
				ctx := context.Background()
				shop := e.addSender(accounts.NewSender{Address: "shop@x.test"})
				id := e.draft("bob@x.test")
				content := Content{SenderID: shop, To: "bob@x.test", Text: "Hello"}
				e.must(e.service.UpdateDraft(ctx, userID, id, content))
				_, err := e.service.Queue(ctx, userID, 0, id, When{})
				e.must(err)
				set(e, refusal)
				e.must(e.service.Start())
				list := e.wait("failed", in(Failed))
				if list[0].Error[0].Code != "senderRefused" || !strings.Contains(list[0].Error.String(), "shop@x.test") {
					t.Errorf("error = %s", list[0].Error)
				}
				e.set(func() { e.mail, e.data = nil, nil; clear(e.rcpt) })
				back, err := e.service.Edit(ctx, userID, list[0].ID)
				e.must(err)
				content.SenderID = e.sender
				e.must(e.service.UpdateDraft(ctx, userID, back, content))
				_, err = e.service.Queue(ctx, userID, 0, back, When{})
				e.must(err)
				e.wait("sent", empty)
				if len(e.received) != 1 || e.received[0].from != "alice@example.test" {
					t.Errorf("received %+v", e.received)
				}
			})
		}
	}
}

// A draft with nothing but a signature is not worth a place in the list.
func TestOnlyASignature(t *testing.T) {
	e := newEnv(t)
	ctx, s := context.Background(), e.service
	shop := e.addSender(accounts.NewSender{Address: "shop@x.test", Signature: "Shop\nTel. 1"})
	listed := func() bool {
		list, err := s.Drafts(ctx, userID)
		e.must(err)
		return len(list) > 0
	}
	d, err := s.CreateDraft(ctx, userID, shop, mime.Outgoing{})
	e.must(err)
	update := func(c Content) { e.t.Helper(); e.must(s.UpdateDraft(ctx, userID, d.ID, c)) }
	for _, step := range []struct {
		what string
		c    Content
		want bool
	}{
		{"another address", Content{SenderID: e.sender}, false},
		{"and back", Content{SenderID: shop, Text: "\n\n-- \nShop\nTel. 1"}, false},
		{"a text", Content{SenderID: shop, Text: "x\n\n-- \nShop\nTel. 1"}, true},
		{"no text again", Content{SenderID: shop, Text: "\n\n-- \nShop\nTel. 1"}, false},
		{"an edited signature", Content{SenderID: shop, Text: "\n\n-- \nShop\nTel. 2"}, true},
		{"a subject", Content{SenderID: shop, Subject: "x"}, true},
	} {
		if update(step.c); listed() != step.want {
			t.Errorf("%s: listed %v", step.what, !step.want)
		}
	}
	update(Content{SenderID: shop})
	_, err = s.AddUpload(ctx, userID, d.ID, mime.Attachment{Name: "a"})
	e.must(err)
	if update(Content{SenderID: e.sender}); !listed() {
		t.Error("a draft with a file is not listed")
	}
	e.must(s.DeleteDraft(ctx, userID, d.ID))

	d, err = s.CreateDraft(ctx, userID, shop, mime.Outgoing{To: []mime.Address{{Addr: "bob@x.test"}}, InReplyTo: "a@x", Text: "\n\nBob wrote:\n> Hi\n"})
	e.must(err)
	if update(Content{SenderID: e.sender, To: d.To, Text: "\n\nBob wrote:\n> Hi\n"}); listed() {
		t.Error("an answer with another address counts as edited")
	}
	if update(Content{SenderID: e.sender, To: d.To, Text: "Yes\n\nBob wrote:\n> Hi\n"}); !listed() {
		t.Error("an edited answer is not listed")
	}
}

func TestOthersCannotSendFromMyAddress(t *testing.T) {
	e := newEnv(t)
	const bob = 2
	d, err := e.service.CreateDraft(context.Background(), bob, 0, mime.Outgoing{})
	e.must(err)
	e.must(e.service.UpdateDraft(context.Background(), bob, d.ID, Content{SenderID: e.sender, AccountID: e.account, To: "x@x.test"}))
	got, err := e.service.Draft(context.Background(), bob, d.ID)
	e.must(err)
	var wrong *invalid.Error
	if _, err := e.service.Queue(context.Background(), bob, 0, d.ID, When{}); !errors.As(err, &wrong) || got.SenderID != 0 || got.AccountID != 0 {
		t.Errorf("draft %+v, %v", got.Content, err)
	}
}

// Everyone gets a letter of their own, and the Sent folder one copy.
func TestLetters(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	to := func(addr string) mime.Outgoing {
		return mime.Outgoing{To: []mime.Address{{Addr: addr}}, Subject: "Hi", Text: "x", Calendar: "BEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n", Method: "REQUEST"}
	}
	letters := []Letter{{Outgoing: to("bob@x.test"), Others: []mime.Address{{Addr: "carol@x.test"}}}, {Outgoing: to("carol@x.test"), NoCopy: true}}
	var wrong *invalid.Error
	if err := e.service.QueueLetters(ctx, 2, e.sender, letters...); !errors.As(err, &wrong) || len(e.outbox()) != 0 {
		t.Errorf("bob writes as alice: %v", err)
	}
	e.must(e.service.QueueLetters(ctx, userID, e.sender, letters...))
	if list := e.outbox(); len(list) != 2 || list[0].Editable {
		t.Errorf("outbox = %+v", list)
	}
	e.must(e.service.Start())
	e.wait("sent", empty)
	if len(e.received) != 2 || !slices.Equal(e.received[0].to, []string{"bob@x.test"}) || !slices.Equal(e.received[1].to, []string{"carol@x.test"}) || strings.Contains(e.received[0].data, "carol") {
		t.Errorf("received %+v", e.received)
	}
	if len(e.saved) != 1 || !strings.HasPrefix(e.saved[0], "Bcc: <carol@x.test>\r\n") {
		t.Errorf("saved %q", e.saved)
	}
}

func TestFormattedDraft(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	e.must(func() error {
		_, err := e.db.Exec(`UPDATE senders SET signature = 'Ada' WHERE id = ?`, e.sender)
		return err
	}())
	quoted := rich.FromText("\n\nBob wrote:\n> Hi")
	d, err := e.service.CreateDraft(ctx, userID, e.sender, mime.Outgoing{Text: "ignored", Rich: &quoted, InReplyTo: "a@x"})
	e.must(err)
	if d.Rich == nil || d.Text != "\n\n-- \nAda\n\nBob wrote:\n> Hi" || d.Rich.Text() != d.Text {
		t.Fatalf("draft = %q %v", d.Text, d.Rich)
	}
	edited := func() (n int) {
		e.must(e.db.QueryRow(`SELECT edited FROM drafts WHERE id = ?`, d.ID).Scan(&n))
		return n
	}
	e.must(e.service.UpdateDraft(ctx, userID, d.ID, d.Content))
	if edited() != 0 {
		t.Error("changed without a change")
	}
	// The same words, but bold. The browser's plain text does not count.
	c := d.Content
	b := rich.FromText("Hello <b>")
	b[0].Spans[0].Bold = true
	c.Rich, c.Text, c.To = &b, "something else", "bob@x.test"
	e.must(e.service.UpdateDraft(ctx, userID, d.ID, c))
	got, err := e.service.Draft(ctx, userID, d.ID)
	e.must(err)
	if got.Text != "*Hello <b>*" || got.Rich == nil || !(*got.Rich)[0].Spans[0].Bold || edited() != 1 {
		t.Errorf("stored %q %v", got.Text, got.Rich)
	}
	too := make(rich.Doc, maxBlocks+1)
	c.Rich = &too
	if err := e.service.UpdateDraft(ctx, userID, d.ID, c); err == nil {
		t.Error("too long, but stored")
	}
	_, err = e.service.Queue(ctx, userID, 0, d.ID, When{})
	e.must(err)
	e.must(e.service.Start())
	e.wait("sent", empty)
	m := mime.Parse([]byte(e.received[0].data))
	if !strings.Contains(m.HTML, "<strong>Hello &lt;b&gt;</strong>") || strings.TrimSpace(m.Text) != "*Hello <b>*" {
		t.Errorf("sent %q, %q", m.HTML, m.Text)
	}

	// Back to plain text.
	id := e.draft("bob@x.test")
	plain, err := e.service.Draft(ctx, userID, id)
	e.must(err)
	if plain.Rich != nil {
		t.Error("a plain draft is formatted")
	}
}

// TestUnsubscribingCountsOnceSent has a newsletter end by mail, and not with the draft.
func TestUnsubscribingCountsOnceSent(t *testing.T) {
	for _, saveSent := range []bool{true, false} {
		e := newEnv(t)
		_, err := e.db.Exec(`UPDATE mail_settings SET save_sent = ?`, saveSent)
		e.must(err)
		_, err = e.db.Exec(`UPDATE senders SET signature = 'My signature'`)
		e.must(err)
		e.must(e.service.Start())
		ctx := context.Background()
		const list = "list:news.shop.test"
		done := func() *accounts.Unsubscribed {
			t.Helper()
			u, err := e.store.Unsubscribed(ctx, userID, list)
			e.must(err)
			return u
		}
		create := func() int64 {
			t.Helper()
			d, err := e.service.CreateUnsubscribing(ctx, userID, e.sender, mime.UnsubscribeMail{To: "off@shop.test", Subject: "End", Text: "now"}, list)
			e.must(err)
			if d.Text != "now" || d.Subject != "End" || d.To != "off@shop.test" || d.SenderID != e.sender {
				t.Errorf("draft %+v", d)
			}
			return d.ID
		}
		e.must(e.service.DeleteDraft(ctx, userID, create()))
		draft := create()
		id, err := e.service.Queue(ctx, userID, 0, draft, When{Wait: time.Hour})
		e.must(err)
		if done() != nil {
			t.Error("it counts before it was sent")
		}
		if _, err := e.service.Edit(ctx, userID, id); err != nil || done() != nil {
			t.Errorf("taken back: %v %+v", err, done())
		}
		_, err = e.service.Queue(ctx, userID, 0, draft, When{})
		e.must(err)
		e.wait("sent", empty)
		if u := done(); u == nil || u.Way != accounts.ByMail || u.At == "" {
			t.Errorf("sent: %+v", u)
		}
		// Only what was really done counts for more than a page that was opened.
		e.must(e.store.SetUnsubscribed(ctx, userID, list, accounts.ByPage))
		if done().Way != accounts.ByMail {
			t.Error("the page has taken its place")
		}
		e.must(e.store.SetUnsubscribed(ctx, userID, list, accounts.OneClick))
		if done().Way != accounts.OneClick {
			t.Error("one click does not count")
		}
	}
}
