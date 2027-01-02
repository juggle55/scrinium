package mailsync

import (
	"bytes"
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/secrets"
)

const (
	username, password = "alice", "secret-password"
	userID             = 1
)

// env is a mail server, a database and a running manager.
type env struct {
	t       *testing.T
	db      *sql.DB
	user    *imapmemserver.User // changes made here look like another mail client
	addr    *net.TCPAddr
	srv     *imapserver.Server
	store   *accounts.Store
	cache   *cache.Store
	hub     *events.Hub
	manager *Manager
	account accounts.Account
	caps    []imap.Cap // of the server, besides IDLE
	// noIdle leaves IDLE out of what the server can. It has to be set before start.
	noIdle bool
	// patience is how long to wait for something, 10 seconds if it is 0.
	patience time.Duration
	gmail    atomic.Bool // says that it has labels
	// onSearch runs before the server searches, if set.
	onSearch func(*imap.SearchCriteria)
	// afterSearch runs once after a search of all messages, when the server knows its answer but has not given it yet.
	afterSearch atomic.Pointer[func()]
	// onRename and onMove do the same for these. The server refuses if they return an error.
	onRename func(from, to string) error
	onMove   func() error
	// onSelect can change what the server says about a folder that is opened.
	onSelect func(mailbox string, data *imap.SelectData)
	// validity is the UIDVALIDITY of all folders, if set. Some servers give the same to several.
	validity atomic.Uint32
	// onStore runs after flags were changed.
	onStore func(flags *imap.StoreFlags) error
	// afterList runs once, when the server knows its answer but has not given it yet.
	afterList atomic.Pointer[func()]
	commands  struct {
		sync.Mutex
		names []string // of folders that were created, renamed, deleted and so on
	}

	// badSearch replaces what the server answers to searches, if set.
	badSearch atomic.Pointer[string]

	connMu sync.Mutex
	conns  []net.Conn // accepted by the server, oldest first
}

// recorder is a listener that remembers its connections.
type recorder struct {
	net.Listener
	env *env
}

func (r recorder) Accept() (net.Conn, error) {
	c, err := r.Listener.Accept()
	if err == nil {
		r.env.connMu.Lock()
		r.env.conns = append(r.env.conns, c)
		r.env.connMu.Unlock()
		c = badConn{c, r.env}
	}
	return c, err
}

type badConn struct {
	net.Conn
	env *env
}

var searchAnswer = regexp.MustCompile(`\* SEARCH[^\r]*`)

func (c badConn) Write(b []byte) (int, error) {
	if c.env.noIdle && bytes.Contains(b, []byte("CAPABILITY")) { // the library always has it
		_, err := c.Conn.Write(bytes.ReplaceAll(b, []byte(" IDLE"), nil))
		return len(b), err
	}
	if c.env.gmail.Load() {
		_, err := c.Conn.Write(bytes.ReplaceAll(b, []byte("CAPABILITY IMAP4rev1"), []byte("CAPABILITY IMAP4rev1 X-GM-EXT-1")))
		return len(b), err
	}
	if bad := c.env.badSearch.Load(); bad != nil {
		_, err := c.Conn.Write(searchAnswer.ReplaceAllLiteral(b, []byte(*bad)))
		return len(b), err
	}
	return c.Conn.Write(b)
}

func newEnv(t *testing.T) *env {
	t.Helper()
	return newEnvWith(t, imap.CapUIDPlus)
}

func newEnvWith(t *testing.T, caps ...imap.Cap) *env {
	t.Helper()
	e := &env{t: t, caps: caps, user: imapmemserver.NewUser(username, password), hub: events.NewHub()}
	e.must(e.user.Create("INBOX", nil))
	e.serve("127.0.0.1:0")

	var err error
	e.db, err = db.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	e.must(err)
	t.Cleanup(func() { e.db.Close() })
	_, err = e.db.Exec(`INSERT INTO users (id, name, password_hash) VALUES (1, 'alice', 'x')`)
	e.must(err)
	box, err := secrets.New(make([]byte, 32))
	e.must(err)
	e.store, e.cache = accounts.NewStore(e.db, box), cache.NewStore(e.db)
	e.manager = NewManager(e.store, e.cache, e.hub, Options{Poll: 100 * time.Millisecond, MinBackoff: 20 * time.Millisecond})
	return e
}

type searchHook struct {
	imapserver.Session
	env *env
}

func (s searchHook) Move(w *imapserver.MoveWriter, set imap.NumSet, dest string) error {
	if f := s.env.onMove; f != nil {
		if err := f(); err != nil {
			return err
		}
	}
	return s.Session.(imapserver.SessionMove).Move(w, set, dest)
}

func (s searchHook) Store(w *imapserver.FetchWriter, set imap.NumSet, flags *imap.StoreFlags, o *imap.StoreOptions) error {
	err := s.Session.Store(w, set, flags, o)
	if f := s.env.onStore; f != nil && err == nil {
		err = f(flags)
	}
	return err
}

func (s searchHook) Select(name string, o *imap.SelectOptions) (*imap.SelectData, error) {
	data, err := s.Session.Select(name, o)
	if v := s.env.validity.Load(); v != 0 && err == nil {
		data.UIDValidity = v
	}
	if f := s.env.onSelect; f != nil && err == nil {
		f(name, data)
	}
	return data, err
}

func (s searchHook) Status(name string, o *imap.StatusOptions) (*imap.StatusData, error) {
	data, err := s.Session.Status(name, o)
	if v := s.env.validity.Load(); v != 0 && err == nil && o.UIDValidity {
		data.UIDValidity = v
	}
	return data, err
}

func (s searchHook) List(w *imapserver.ListWriter, ref string, patterns []string, o *imap.ListOptions) error {
	err := s.Session.List(w, ref, patterns, o)
	if f := s.env.afterList.Swap(nil); f != nil {
		(*f)()
	}
	return err
}

func (s searchHook) note(what string) {
	s.env.commands.Lock()
	defer s.env.commands.Unlock()
	s.env.commands.names = append(s.env.commands.names, what)
}

func (s searchHook) Create(name string, o *imap.CreateOptions) error {
	s.note("create " + name)
	return s.Session.Create(name, o)
}

func (s searchHook) Delete(name string) error {
	s.note("delete " + name)
	return s.Session.Delete(name)
}

func (s searchHook) Subscribe(name string) error {
	s.note("subscribe " + name)
	return s.Session.Subscribe(name)
}

func (s searchHook) Rename(from, to string, o *imap.RenameOptions) error {
	s.note("rename " + from + " to " + to)
	if f := s.env.onRename; f != nil {
		if err := f(from, to); err != nil {
			return err
		}
	}
	return s.Session.Rename(from, to, o)
}

func (s searchHook) Search(kind imapserver.NumKind, c *imap.SearchCriteria, o *imap.SearchOptions) (*imap.SearchData, error) {
	if f := s.env.onSearch; f != nil {
		f(c)
	}
	all := reflect.DeepEqual(*c, imap.SearchCriteria{}) // the search changes it
	data, err := s.Session.Search(kind, c, o)
	if all {
		if f := s.env.afterSearch.Swap(nil); f != nil {
			(*f)()
		}
	}
	return data, err
}

func (e *env) serve(addr string) {
	mem := imapmemserver.New()
	mem.AddUser(e.user)
	caps := imap.CapSet{imap.CapIMAP4rev1: {}}
	for _, c := range e.caps {
		caps[c] = struct{}{}
	}
	e.srv = imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return searchHook{mem.NewSession(), e}, nil, nil
		},
		Caps:         caps,
		InsecureAuth: true,
		Logger:       log.New(io.Discard, "", 0),
	})
	l, err := net.Listen("tcp", addr)
	e.must(err)
	e.addr = l.Addr().(*net.TCPAddr)
	go e.srv.Serve(recorder{l, e}) //nolint:errcheck
	srv := e.srv
	e.t.Cleanup(func() { srv.Close() })
}

// start adds the account and starts syncing.
func (e *env) start(password string) {
	e.t.Helper()
	e.startAs(username, password)
}

func (e *env) startAs(username, password string) {
	e.t.Helper()
	var err error
	e.account, err = e.store.Create(context.Background(), userID, accounts.Settings{Enabled: true, Mail: &accounts.MailSettings{Email: "alice@example.test", Username: username, IMAPHost: "127.0.0.1", IMAPPort: e.addr.Port, IMAPSecurity: connect.None, SMTPHost: "127.0.0.1", SMTPPort: 25, SMTPSecurity: connect.None}}, accounts.MailPassword(password))
	e.must(err)
	e.must(e.manager.Start())
	e.t.Cleanup(e.manager.Close)
}

func (e *env) must(err error) {
	e.t.Helper()
	if err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) deliver(mailbox, subject, extra string) {
	e.t.Helper()
	body := "From: Bob <bob@example.test>\r\nTo: alice@example.test\r\nSubject: " + subject + "\r\n" +
		"Message-ID: <" + strings.ReplaceAll(subject, " ", "-") + "@test>\r\n" + extra + "\r\nHello\r\n"
	_, err := e.user.Append(mailbox, literal{strings.NewReader(body), int64(len(body))},
		&imap.AppendOptions{Time: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)})
	e.must(err)
}

type literal struct {
	io.Reader
	size int64
}

func (l literal) Size() int64 { return l.size }

// client logs in like another mail program and opens a mailbox.
func (e *env) client(mailbox string) *imapclient.Client {
	e.t.Helper()
	c, err := imapclient.DialInsecure(e.addr.String(), nil)
	e.must(err)
	e.t.Cleanup(func() { c.Close() })
	e.must(c.Login(username, password).Wait())
	_, err = c.Select(mailbox, nil).Wait()
	e.must(err)
	return c
}

// list describes a cached mailbox, newest message first, unread ones with "*".
func (e *env) list(mailbox string) string {
	rows, err := e.db.Query(`SELECT m.subject || iif(m.seen, '', '*') FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id
		WHERE b.name = ? ORDER BY m.uid DESC`, mailbox)
	e.must(err)
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		e.must(rows.Scan(&s))
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

func (e *env) eventually(what string, got func() string, want string) {
	e.t.Helper()
	deadline := time.Now().Add(cmp.Or(e.patience, 10*time.Second))
	for {
		g := got()
		if g == want {
			return
		}
		if time.Now().After(deadline) {
			e.t.Fatalf("%s = %q, want %q (status %+v)", what, g, want, e.manager.Status(e.account.ID))
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (e *env) eventuallyList(mailbox, want string) {
	e.t.Helper()
	e.eventually(mailbox, func() string { return e.list(mailbox) }, want)
}

func (e *env) eventuallyState(want State) {
	e.t.Helper()
	e.eventually("state", func() string { return string(e.manager.Status(e.account.ID).State) }, string(want))
}

// TestArrivesWhileTheFolderIsOpened has a server that contradicts itself, as GreenMail does then: there
// is no message, but the next UID counts one. Nobody waits for the next look at all folders.
func TestArrivesWhileTheFolderIsOpened(t *testing.T) {
	e := newEnv(t)
	e.manager = NewManager(e.store, e.cache, e.hub, Options{Poll: time.Hour, MinBackoff: 20 * time.Millisecond})
	var once sync.Once
	e.onSelect = func(mailbox string, data *imap.SelectData) {
		if mailbox == "INBOX" {
			once.Do(func() {
				e.deliver("INBOX", "one", "")
				data.NumMessages, data.UIDNext = 0, 2
			})
		}
	}
	e.start(password)
	e.eventuallyState(Idle)
	e.deliver("INBOX", "two", "") // the server reports it, and there is one more than expected
	e.eventuallyList("INBOX", "two* one*")
}

func TestNewChangedAndExpungedMessages(t *testing.T) {
	e := newEnv(t)
	e.deliver("INBOX", "one", "")
	e.deliver("INBOX", "two", "")
	updates, _ := e.hub.Subscribe(userID)
	e.start(password)
	e.eventuallyList("INBOX", "two* one*")
	e.eventuallyState(Idle)

	e.deliver("INBOX", "three", "")
	e.eventuallyList("INBOX", "three* two* one*")

	other := e.client("INBOX")
	e.must(other.Store(imap.UIDSetNum(1), &imap.StoreFlags{Op: imap.StoreFlagsAdd, Flags: []imap.Flag{imap.FlagSeen}}, nil).Close())
	e.eventuallyList("INBOX", "three* two* one")

	e.must(other.Store(imap.UIDSetNum(2), &imap.StoreFlags{Op: imap.StoreFlagsAdd, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close())
	e.must(other.Expunge().Close())
	e.eventuallyList("INBOX", "three* one")

	// One gone and one new at the same time: the count stays the same.
	e.must(other.Store(imap.UIDSetNum(1), &imap.StoreFlags{Op: imap.StoreFlagsAdd, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close())
	e.must(other.Expunge().Close())
	e.deliver("INBOX", "four", "")
	e.eventuallyList("INBOX", "four* three*")

	types := map[events.Type]bool{}
	for len(updates) > 0 {
		types[(<-updates).Type] = true
	}
	if !types[events.TypeMailboxChanged] || !types[events.TypeAccountStatus] {
		t.Errorf("events = %v", types)
	}
}

func TestLargeMailboxIsBackfilled(t *testing.T) {
	e := newEnv(t)
	const n = 2*batchSize + 50
	for i := range n {
		e.deliver("INBOX", fmt.Sprint("m", i), "")
	}
	e.start(password)
	e.eventuallyState(Idle)
	if got := len(strings.Fields(e.list("INBOX"))); got != n {
		t.Errorf("%d messages cached, want %d", got, n)
	}
	e.deliver("INBOX", "new", "")
	e.eventually("newest", func() string { return strings.Fields(e.list("INBOX"))[0] }, "new*")
}

func TestUIDValidityChange(t *testing.T) {
	e := newEnv(t)
	e.must(e.user.Create("Work", nil))
	e.deliver("Work", "old", "")
	e.start(password)
	e.eventuallyList("Work", "old*")

	// Same name and same UID, but a different mailbox.
	e.must(e.user.Delete("Work"))
	e.must(e.user.Create("Work", nil))
	e.deliver("Work", "replacement", "")
	e.eventuallyList("Work", "replacement*")
}

func TestFolderRenamedAndRoles(t *testing.T) {
	e := newEnv(t)
	for _, name := range []string{"Gesendet", "Papierkorb", "Work", "Work/Archive"} {
		e.must(e.user.Create(name, nil))
	}
	e.deliver("Work", "plan", "")
	e.start(password)
	e.eventuallyList("Work", "plan*")

	e.must(e.user.Rename("Work", "Office", nil))
	e.eventuallyList("Office", "plan*")
	e.eventuallyList("Work", "")

	boxes, err := e.cache.Mailboxes(context.Background(), userID)
	e.must(err)
	roles := map[string]cache.Role{}
	for _, b := range boxes {
		roles[b.Name] = b.Role
	}
	if roles["INBOX"] != "inbox" || roles["Gesendet"] != "sent" || roles["Papierkorb"] != "trash" || roles["Office"] != "" {
		t.Errorf("roles = %v", roles)
	}
	if _, ok := roles["Work"]; ok {
		t.Error("the old name is still there")
	}
}

func TestEnvelopeData(t *testing.T) {
	e := newEnv(t)
	e.deliver("INBOX", "=?windows-1252?Q?F=FCr_10_=80?=", "References: <root@test>\r\n <middle@test>\r\nIn-Reply-To: <middle@test>\r\n"+
		"Content-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\nContent-Type: text/plain\r\n\r\nx\r\n"+
		"--b\r\nContent-Type: application/pdf\r\nContent-Disposition: attachment; filename=a.pdf\r\n\r\nx\r\n--b--\r\n")
	e.deliver("INBOX", "8bit \xdcber", "")
	e.start(password)
	e.eventuallyList("INBOX", "8bit Über* Für 10 €*")

	var thread, from, to string
	var received db.Time
	var attachments bool
	e.must(e.db.QueryRow(`SELECT thread_key, from_name || '|' || from_addr, to_json, received_at, has_attachments FROM messages WHERE uid = 1`).
		Scan(&thread, &from, &to, &received, &attachments))
	if thread != "root@test" || from != "Bob|bob@example.test" || to != `[{"name":"","addr":"alice@example.test"}]` ||
		received.Seconds() != "2026-12-01T12:00:00Z" || !attachments {
		t.Errorf("got %q %q %q %q %v", thread, from, to, received, attachments)
	}
}

func TestWrongPasswordStopsUntilEdited(t *testing.T) {
	e := newEnv(t)
	e.deliver("INBOX", "one", "")
	e.start("wrong-password")
	e.eventuallyState(Stopped)
	if s := e.manager.Status(e.account.ID); !strings.Contains(s.LastError.String(), "refused the login") {
		t.Errorf("status = %+v", s)
	}

	good := password
	_, err := e.store.Update(context.Background(), userID, e.account.ID, func(*accounts.Settings) error { return nil }, accounts.MailPassword(good))
	e.must(err)
	e.manager.Refresh(e.account.ID)
	e.eventuallyList("INBOX", "one*")
	e.eventuallyState(Idle)
}

func TestReconnectsAndCatchesUp(t *testing.T) {
	e := newEnv(t)
	e.deliver("INBOX", "one", "")
	e.start(password)
	e.eventuallyState(Idle)

	e.must(e.srv.Close())
	e.eventuallyState(Retrying)
	e.deliver("INBOX", "two", "")
	e.serve(e.addr.String())
	e.eventuallyList("INBOX", "two* one*")
	e.eventually("error", func() string { return e.manager.Status(e.account.ID).LastError.String() }, "")
}

// Nothing is due for an hour, and the server announces nothing.
func TestSyncNow(t *testing.T) {
	e := newEnv(t)
	e.noIdle = true
	e.manager = NewManager(e.store, e.cache, e.hub, Options{Poll: time.Hour, MinBackoff: time.Hour})
	e.must(e.user.Create("Work", nil))
	e.start(password)
	e.eventuallyState(Idle)
	updates, cancel := e.hub.Subscribe(userID)
	defer cancel()

	e.deliver("INBOX", "one", "")
	e.deliver("Work", "two", "")
	e.manager.SyncNow(userID + 1)
	if s := e.manager.Status(e.account.ID); s.State != Idle {
		t.Errorf("another user made it %s", s.State)
	}
	e.manager.SyncNow(userID)
	e.eventuallyList("INBOX", "one*")
	e.eventuallyList("Work", "two*")
	e.eventuallyState(Idle)
	first := State("")
	for first == "" && len(updates) > 0 {
		if s, ok := (<-updates).Data.(Status); ok {
			first = s.State
		}
	}
	if first != Syncing { // what turns the button
		t.Errorf("the first new state is %q", first)
	}

	// After an error, it tries again without waiting.
	e.must(e.srv.Close())
	e.manager.SyncNow(userID) // without IDLE, only a round notices
	e.eventuallyState(Retrying)
	e.deliver("Work", "three", "")
	e.serve(e.addr.String())
	e.manager.SyncNow(userID)
	e.eventuallyList("Work", "three* two*")
	e.eventuallyState(Idle)
}

// More attempts with a wrong password could lock the account.
func TestSyncNowLeavesRefusedLogins(t *testing.T) {
	e := newEnv(t)
	e.start("wrong-password")
	e.eventuallyState(Stopped)
	e.connMu.Lock()
	before := len(e.conns)
	e.connMu.Unlock()
	e.manager.SyncNow(userID)
	e.connMu.Lock()
	defer e.connMu.Unlock()
	if s := e.manager.Status(e.account.ID); s.State != Stopped || len(e.conns) != before {
		t.Errorf("%s, %d connections instead of %d", s.State, len(e.conns), before)
	}
}

// GreenMail hangs up after 30 seconds of silence.
func TestQuietConnectionMayBeClosed(t *testing.T) {
	e := newEnv(t)
	e.must(e.user.Create("Work", nil))
	e.start(password)
	e.eventuallyState(Idle)
	updates, _ := e.hub.Subscribe(userID)

	e.connMu.Lock()
	e.conns[1].Close() // the first one watches the inbox
	e.connMu.Unlock()
	e.deliver("Work", "later", "")
	e.eventuallyList("Work", "later*")
	for len(updates) > 0 {
		if s, ok := (<-updates).Data.(Status); ok && s.LastError != nil {
			t.Errorf("reported as an error: %+v", s)
		}
	}
}

func TestPauseAndDelete(t *testing.T) {
	e := newEnv(t)
	e.start(password)
	e.eventuallyState(Idle)
	enable := func(on bool) {
		_, err := e.store.Update(context.Background(), userID, e.account.ID,
			func(s *accounts.Settings) error { s.Enabled = on; return nil }, accounts.Passwords{})
		e.must(err)
		e.manager.Refresh(e.account.ID)
	}
	enable(false)
	e.eventuallyState(Paused)
	e.deliver("INBOX", "while paused", "")
	time.Sleep(200 * time.Millisecond)
	if got := e.list("INBOX"); got != "" {
		t.Errorf("synced %q while paused", got)
	}
	enable(true)
	e.eventuallyList("INBOX", "while paused*")

	e.must(e.store.Delete(context.Background(), userID, e.account.ID))
	e.manager.Refresh(e.account.ID)
	if n := len(e.manager.workers); n != 0 {
		t.Errorf("%d workers left", n)
	}
}

// Two users with an account each, and one of them has another one that is paused.
func TestRemoveUser(t *testing.T) {
	for _, how := range []string{"fails", "works", "another process"} {
		t.Run(how, func(t *testing.T) {
			e := newEnv(t)
			_, err := e.db.Exec(`INSERT INTO users (id, name, password_hash) VALUES (2, 'bob', 'x')`)
			e.must(err)
			e.start(password)
			in := e.account.Settings()
			var ofBob []int64
			for _, enabled := range []bool{true, false} {
				in.Enabled = enabled
				a, err := e.store.Create(t.Context(), 2, in, accounts.MailPassword(password))
				e.must(err)
				e.manager.Refresh(a.ID)
				ofBob = append(ofBob, a.ID)
			}
			state := func(id int64) func() string { return func() string { return string(e.manager.Status(id).State) } }
			e.eventuallyState(Idle)
			e.eventually("bob's account", state(ofBob[0]), string(Idle))
			e.eventually("the paused one", state(ofBob[1]), string(Paused))

			want, workers := errors.New("no"), 2
			remove := func() ([]int64, error) {
				if n := len(e.manager.workers); n != 1 {
					t.Errorf("%d workers while the user is deleted", n)
				}
				if how == "fails" {
					return nil, want
				}
				_, err := e.db.Exec(`DELETE FROM users WHERE id = 2`)
				return ofBob, err
			}
			switch how {
			case "works":
				want, workers = nil, 1
				fallthrough
			case "fails":
				if err := e.manager.RemoveUser(2, remove); err != want {
					t.Errorf("error = %v", err)
				}
			default:
				workers = 1
				_, err := e.db.Exec(`DELETE FROM users WHERE id = 2`)
				e.must(err)
				e.must(e.manager.dropDeleted(t.Context()))
			}
			e.manager.mu.Lock()
			if n := len(e.manager.workers); n != workers || e.manager.workers[e.account.ID] == nil {
				t.Errorf("%d workers, want %d", n, workers)
			}
			e.manager.mu.Unlock()
			e.manager.statusMu.Lock()
			for _, id := range ofBob {
				if _, known := e.manager.statuses[id]; known != (how == "fails") {
					t.Errorf("the state of account %d is known: %v", id, known)
				}
			}
			e.manager.statusMu.Unlock()
			e.deliver("INBOX", "still synced", "")
			e.eventually("alice's inbox", func() string {
				var n int
				e.must(e.db.QueryRow(`SELECT COUNT(*) FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id WHERE b.account_id = ?`, e.account.ID).Scan(&n))
				return fmt.Sprint(n)
			}, "1")
		})
	}
}

func TestToFolders(t *testing.T) {
	got := toFolders([]*imap.ListData{
		{Mailbox: "inbox", Delim: '.'},
		{Mailbox: "INBOX.Sent", Delim: '.'},
		{Mailbox: "INBOX.Outgoing", Delim: '.', Attrs: []imap.MailboxAttr{imap.MailboxAttrSent}},
		{Mailbox: "INBOX.Projects.Trash", Delim: '.'},
		{Mailbox: "Parent", Delim: '.', Attrs: []imap.MailboxAttr{imap.MailboxAttrNoSelect}},
		{Mailbox: "Entwürfe"},
	})
	want := []cache.Folder{
		{Name: "INBOX", Delimiter: ".", Role: "inbox"},
		{Name: "INBOX.Sent", Delimiter: "."}, // the server says that another one is it
		{Name: "INBOX.Outgoing", Delimiter: ".", Role: "sent"},
		{Name: "INBOX.Projects.Trash", Delimiter: "."},
		{Name: "Entwürfe", Role: "drafts"},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

// TestBackfillAlwaysGoesOn has it be time to look for changes again whenever a look at the
// folders is over. Older messages still have to come.
func TestBackfillAlwaysGoesOn(t *testing.T) {
	e := newEnv(t)
	e.manager.opts.Poll = time.Nanosecond
	e.must(e.user.Create("Work", nil))
	const n = 5 * batchSize
	for i := range n {
		e.deliver("Work", fmt.Sprint("m", i), "")
	}
	e.start(password)
	e.eventually("messages", func() string { return fmt.Sprint(len(strings.Fields(e.list("Work")))) }, fmt.Sprint(n))
}

// A minute takes a fifth of a second here, so an hour is long enough to see that nothing happens.
func TestPace(t *testing.T) {
	for _, noIdle := range []bool{false, true} {
		t.Run(fmt.Sprintf("noIdle=%v", noIdle), func(t *testing.T) {
			e := newEnv(t)
			e.noIdle = noIdle
			e.store.Minute = time.Second / 5
			e.manager = NewManager(e.store, e.cache, e.hub, Options{MinBackoff: 20 * time.Millisecond})
			e.must(e.user.Create("Lists", nil))
			choose := func(minutes int) {
				t.Helper()
				_, err := e.db.Exec(`UPDATE user_settings SET sync_folders_minutes = ?`, minutes)
				e.must(err)
			}
			stays := func(mailbox, want string) {
				t.Helper()
				time.Sleep(600 * time.Millisecond)
				if got := e.list(mailbox); got != want {
					t.Errorf("%s = %q, want %q", mailbox, got, want)
				}
			}
			choose(60)
			e.start(password)
			e.eventuallyState(Idle)
			time.Sleep(3 * settle) // opening the inbox makes the worker look once more
			e.deliver("Lists", "one", "")
			e.deliver("INBOX", "first", "")
			if noIdle {
				stays("INBOX", "") // someone wants to spare the server
			} else {
				e.eventuallyList("INBOX", "first*") // IDLE does not depend on it
			}
			stays("Lists", "")
			e.manager.SyncNow(userID)
			e.eventuallyList("Lists", "one*")
			e.eventuallyList("INBOX", "first*")

			// At once, and not after the hour that has begun.
			choose(1)
			e.deliver("Lists", "two", "")
			e.manager.PaceChanged(userID)
			e.eventuallyList("Lists", "two* one*")
			for i, want := range []string{"3* two* one*", "4* 3* two* one*"} {
				e.deliver("Lists", fmt.Sprint(i+3), "")
				e.eventuallyList("Lists", want)
			}
			e.deliver("INBOX", "second", "")
			e.eventuallyList("INBOX", "second* first*")
		})
	}
}

// A server without IDLE may hang up while Scrinium waits for the next round. Nobody should read of an error.
func TestHangUpWithoutIdle(t *testing.T) {
	e := newEnv(t)
	e.noIdle = true
	e.manager = NewManager(e.store, e.cache, e.hub, Options{Poll: time.Hour, MinBackoff: time.Hour})
	e.start(password)
	e.eventuallyState(Idle)
	time.Sleep(3 * settle) // see TestPace
	updates, cancel := e.hub.Subscribe(userID)
	defer cancel()
	for _, subject := range []string{"one", "two"} {
		e.connMu.Lock()
		for _, c := range e.conns {
			c.Close()
		}
		e.conns = nil
		e.connMu.Unlock()
		e.deliver("INBOX", subject, "")
		time.Sleep(3 * settle)
		if s := e.manager.Status(e.account.ID); s.State != Idle || s.LastError != nil {
			t.Fatalf("%s: %+v", subject, s)
		}
		e.manager.SyncNow(userID)
		e.eventually("newest", func() string { return strings.Fields(e.list("INBOX") + " -")[0] }, subject+"*")
		e.eventuallyState(Idle)
		time.Sleep(3 * settle)
	}
	for {
		select {
		case u := <-updates:
			if s, ok := u.Data.(Status); ok && s.LastError != nil {
				t.Errorf("shown meanwhile: %+v", s)
			}
			continue
		default:
		}
		break
	}
}

// TestMovedThereWhileComparing moves a message into a folder while the sync asks what is there. It must not take it for gone: what
// was read only here would go with it.
func TestMovedThereWhileComparing(t *testing.T) {
	t.Parallel()
	e := newEnvWith(t, imap.CapUIDPlus, imap.CapMove)
	e.mustCreate("Work")
	e.deliver("INBOX", "moved", "")
	e.deliver("Work", "stays", "")
	e.deliver("Work", "gone", "")
	e.start(password)
	e.eventuallyList("INBOX", "moved*")
	e.eventuallyList("Work", "gone* stays*")
	var id int64
	e.must(e.db.QueryRow(`SELECT id FROM messages WHERE subject = 'moved'`).Scan(&id))
	_, err := e.db.Exec(`INSERT INTO seen_here (user_id, message_id) VALUES (1, ?)`, id)
	e.must(err)
	compared := make(chan error, 1)
	move := func() {
		results, err := e.manager.Act(context.Background(), Request{UserID: userID, IDs: []int64{id}, Action: Move, MailboxID: e.box("Work")})
		if err == nil {
			err = results[0].Err
		}
		compared <- err
	}
	e.afterSearch.Store(&move)
	c := e.client("Work") // another program deletes one, so that the sync has to compare
	e.must(c.Store(imap.UIDSetNum(2), &imap.StoreFlags{Op: imap.StoreFlagsAdd, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close())
	e.must(c.Expunge().Close())
	e.must(<-compared)
	e.eventuallyList("Work", "moved* stays*")
	e.rounds()
	if got := e.lines(`SELECT m.id || ' ' || COUNT(h.user_id) FROM messages AS m LEFT JOIN seen_here AS h ON h.message_id = m.id WHERE subject = 'moved' GROUP BY m.id`); got != fmt.Sprint(id, " 1") {
		t.Errorf("id and who has read it: %q, want %q", got, fmt.Sprint(id, " 1"))
	}
}
