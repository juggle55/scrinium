package push

import (
	"bytes"
	"context"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/auth/authtest"
	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/mail/cache"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
	"github.com/juggle55/scrinium/internal/secrets"
)

const patience = 300 * time.Millisecond

// env is a user with one account and a browser, and a push service.
type env struct {
	repeated int // reminders that come a second time
	t        *testing.T
	db       *sql.DB
	auth     *auth.Service
	mail     *cache.Store
	hub      *events.Hub
	store    *Store
	service  *Service
	calendar *calendar.Store
	browser  browser
	session  string // the token
	inbox    int64
	uid      uint32
	part     []int // where new messages have an invitation
	log      *locked

	remote *httptest.Server
	mu     sync.Mutex
	got    []notification
	calls  int
	unread *int                                                   // of the last notification
	answer func(call int, w http.ResponseWriter, r *http.Request) // before anything is accepted
}

func testBox(t *testing.T, seed byte) *secrets.Box {
	t.Helper()
	box, err := secrets.New(bytes.Repeat([]byte{seed}, 32))
	if err != nil {
		t.Fatal(err)
	}
	return box
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, hub: events.NewHub(), browser: newBrowser(t), log: logged}
	var err error
	e.db, err = db.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	e.must(err)
	t.Cleanup(func() { e.db.Close() })
	e.auth, e.mail, e.store = auth.New(e.db, nil), cache.NewStore(e.db), NewStore(e.db, testBox(t, 1))
	authtest.AddUser(t, e.db, "alice")
	e.exec(`INSERT INTO accounts (id, user_id, name, color) VALUES (5, 1, 'a', ''); INSERT INTO logins (id, account_id, username) VALUES (5, 5, 'a'); INSERT INTO mail_settings (account_id, login_id, email, imap_host, smtp_host) VALUES (5, 5, 'a@x.test', 'x', 'x')`)
	e.exec(`INSERT INTO mailboxes (id, account_id, name, role) VALUES (7, 5, 'INBOX', 'inbox'), (8, 5, 'Junk', 'junk')`)
	e.inbox = 7

	e.remote = httptest.NewTLSServer(http.HandlerFunc(e.receive))
	t.Cleanup(e.remote.Close)
	e.calendar = calendar.NewStore(davstore.NewStore(e.db, nil, calendar.Kind))
	e.service = NewService(e.store, e.mail, e.calendar, e.hub, e.options())
	t.Cleanup(func() { e.service.Close() })
	e.session = e.login()
	e.must(e.register(e.session, "/device/secret-address"))
	return e
}

// logged is what all tests have logged, because they run side by side. Nothing secret may be in it,
// whichever test it comes from.
var logged = &locked{}

type locked struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *locked) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(b)
}

func (l *locked) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func TestMain(m *testing.M) {
	slog.SetDefault(slog.New(slog.NewTextHandler(logged, &slog.HandlerOptions{Level: slog.LevelDebug})))
	os.Exit(m.Run())
}

func (e *env) options() Options {
	return Options{
		Gather: 20 * time.Millisecond, Interval: 100 * time.Millisecond, Patience: patience, Startup: 10 * time.Millisecond, Settle: 20 * time.Millisecond,
		Retries: []time.Duration{10 * time.Millisecond, 10 * time.Millisecond},
		Allowed: func(netip.Addr) bool { return true },
		Transport: func(tr *http.Transport) {
			tr.TLSClientConfig = e.remote.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
			tr.TLSClientConfig.RootCAs = x509.NewCertPool()
			tr.TLSClientConfig.RootCAs.AddCert(e.remote.Certificate())
		},
	}
}

func (e *env) must(err error) {
	e.t.Helper()
	if err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) exec(query string, args ...any) {
	e.t.Helper()
	_, err := e.db.Exec(query, args...)
	e.must(err)
}

func (e *env) login() string {
	e.t.Helper()
	session, err := e.auth.Login(e.t.Context(), "alice", "correct horse battery", auth.Client{IP: netip.MustParseAddr("1.2.3.4")})
	e.must(err)
	return session.Token
}

func (e *env) register(token, path string) error {
	e.t.Helper()
	id, err := e.auth.SessionID(e.t.Context(), token)
	e.must(err)
	key, secret := e.browser.keys()
	return e.store.Register(e.t.Context(), 1, id, NewDevice{Subscription{e.remote.URL + path, key, secret}, "Firefox", "en", "Europe/Berlin"}, "https://mail.test")
}

func (e *env) receive(w http.ResponseWriter, r *http.Request) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls++
	if e.answer != nil {
		rec := httptest.NewRecorder()
		rec.Code = 0
		e.answer(e.calls, rec, r)
		if rec.Code != 0 {
			for k, v := range rec.Header() {
				w.Header()[k] = v
			}
			w.WriteHeader(rec.Code)
			return
		}
	}
	if r.Method != "POST" || r.Header.Get("TTL") == "" || r.Header.Get("Content-Encoding") != "aes128gcm" || !strings.HasPrefix(r.Header.Get("Authorization"), "vapid t=") {
		e.t.Errorf("request %s %v", r.Method, r.Header)
	}
	body, _ := io.ReadAll(r.Body)
	var n notification
	if err := json.Unmarshal([]byte(e.browser.decrypt(e.t, body)), &n); err != nil {
		e.t.Error(err)
	}
	e.got = append(e.got, n)
	w.WriteHeader(http.StatusCreated)
}

// deliver puts messages into the inbox and announces them, as the sync does.
func (e *env) deliver(senderAndSubject ...string) []int64 {
	e.t.Helper()
	var list []cache.Envelope
	for _, s := range senderAndSubject {
		e.uid++
		sender, subject, _ := strings.Cut(s, ": ")
		list = append(list, cache.Envelope{UID: e.uid, Subject: subject, From: cache.Address{Name: sender, Addr: "x@y.test"},
			ReceivedAt: time.Now().Add(time.Duration(e.uid) * time.Second)})
	}
	_, err := e.mail.Save(context.Background(), e.inbox, list)
	e.must(err)
	byUID, err := e.mail.IDs(context.Background(), e.inbox, list)
	e.must(err)
	var ids []int64
	var arrived []mailsync.Arrival
	for _, m := range list {
		ids = append(ids, byUID[m.UID])
		arrived = append(arrived, mailsync.Arrival{ID: byUID[m.UID], Invitation: e.part})
	}
	e.service.Arrived(1, 5, arrived)
	return ids
}

func (e *env) texts() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []string
	for _, n := range e.got {
		out = append(out, n.Title+"|"+n.Body+"|"+n.Path)
		e.unread = n.Unread
	}
	return strings.Join(out, "\n")
}

func (e *env) eventually(want string) {
	e.t.Helper()
	for deadline := time.Now().Add(20 * time.Second); e.texts() != want; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			e.t.Fatalf("got\n%s\nwant\n%s\nlog %s", e.texts(), want, e.log)
		}
	}
}

// never waits long enough for a notification that should not come.
func (e *env) never(want string) {
	e.t.Helper()
	time.Sleep(patience + 200*time.Millisecond)
	if got := e.texts(); got != want {
		e.t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}

func (e *env) devices() int {
	e.t.Helper()
	list, err := e.store.Devices(e.t.Context(), 1, 0)
	e.must(err)
	return len(list)
}

func TestNewMail(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.service.opts.Interval = 2 * time.Second // on a busy computer, the two deliveries below are not close to each other
	ids := e.deliver("Ada: Lunch?")
	first := fmt.Sprintf("Ada|Lunch?|/m/%d", ids[0])
	e.eventually(first)

	// Several within the interval are one, newest first.
	e.deliver("Ada: a", "Bob: b")
	e.deliver("Bob: c", "Cy: d", "Dee: e")
	e.eventually(first + "\n5 new messages|Dee, Cy, Bob and others|/")
}

// TestOnlyTheOwnerIsNotified has a second user with a browser of their own.
func TestOnlyTheOwnerIsNotified(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	authtest.AddUser(t, e.db, "bob")
	session, err := e.auth.Login(t.Context(), "bob", "correct horse battery", auth.Client{IP: netip.MustParseAddr("1.2.3.4")})
	e.must(err)
	key, secret := e.browser.keys()
	e.must(e.store.Register(t.Context(), session.User.ID, session.ID, NewDevice{Subscription{e.remote.URL + "/device/bob", key, secret}, "Firefox", "en", "Europe/Berlin"}, "https://mail.test"))
	var asked []string // e.receive holds the lock
	e.answer = func(_ int, _ http.ResponseWriter, r *http.Request) { asked = append(asked, r.URL.Path) }

	ids := e.deliver("Ada: Lunch?")
	want := fmt.Sprintf("Ada|Lunch?|/m/%d", ids[0])
	e.eventually(want)
	e.never(want)
	e.mu.Lock()
	if len(asked) != 1 || asked[0] != "/device/secret-address" {
		t.Errorf("sent to %v", asked)
	}
	e.mu.Unlock()

	// Not even if the ids are mixed up.
	e.service.Arrived(session.User.ID, 5, []mailsync.Arrival{{ID: ids[0]}})
	e.never(want)
}

func TestFiveHundredAreOne(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.deliver(strings.Split(strings.Repeat("Ada: x\n", 499)+"Ada: x", "\n")...)
	e.eventually("500 new messages|Ada|/")
	e.never("500 new messages|Ada|/")
}

func TestHowMuchIsSaid(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ detail, language, one, two string }{
		{"subject", "", "Ada|Hi", "2 new messages|Ada"},
		{"sender", "de", "Ada|Neue Nachricht", "2 neue Nachrichten|Ada"},
		{"none", "", "Scrinium|New message", "Scrinium|2 new messages"},
	} {
		e := newEnv(t)
		e.exec(`UPDATE user_settings SET notify_detail = ?, language = ?`, tt.detail, tt.language)
		ids := e.deliver("Ada: Hi")
		first := fmt.Sprintf("%s|/m/%d", tt.one, ids[0])
		e.eventually(first)
		e.deliver("Ada: Hi", "Ada: Ho")
		e.eventually(first + "\n" + tt.two + "|/")
	}
}

// buttons returns the buttons of the last notification, and what they are for.
func (e *env) buttons() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := e.got[len(e.got)-1]
	var out []string
	for _, a := range n.Actions {
		out = append(out, a.Action+"="+a.Title)
	}
	return fmt.Sprint(strings.Join(out, " "), " ", n.Messages, " in ", n.Mailbox)
}

func TestButtons(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	first := e.deliver("Ada: One")[0]
	want := fmt.Sprintf("Ada|One|/m/%d", first)
	e.eventually(want)
	if got := e.buttons(); got != fmt.Sprintf("seen=Mark as read [%d] in 7", first) {
		t.Errorf("without an archive folder: %s", got)
	}
	e.exec(`INSERT INTO mailboxes (id, account_id, name, role) VALUES (9, 5, 'Archive', 'archive')`)
	e.exec(`UPDATE user_settings SET language = 'de'`)
	second := e.deliver("Ada: Two")[0]
	want += fmt.Sprintf("\nAda|Two|/m/%d", second)
	e.eventually(want)
	if got := e.buttons(); got != fmt.Sprintf("archive=Archivieren seen=Gelesen [%d] in 7", second) {
		t.Errorf("one: %s", got)
	}
	ids := e.deliver("Ada: Three", "Bob: Four")
	want += "\n2 neue Nachrichten|Bob, Ada|/"
	e.eventually(want)
	if got := e.buttons(); got != fmt.Sprintf("seen=Gelesen [%d %d] in 7", ids[1], ids[0]) {
		t.Errorf("two: %s", got)
	}
	e.exec(`UPDATE accounts SET read_only = 1`)
	third := e.deliver("Ada: Five")[0]
	e.eventually(want + fmt.Sprintf("\nAda|Five|/m/%d", third))
	if got := e.buttons(); got != fmt.Sprintf("seen=Gelesen [%d] in 7", third) {
		t.Errorf("read-only: %s", got)
	}
}

func TestTooLongForButtons(t *testing.T) {
	t.Parallel()
	n := notification{Title: strings.Repeat("x", maxText-200), Path: "/m/1", Language: "de"}
	list := make([]cache.Arrival, maxMarked)
	for i := range list {
		list[i] = cache.Arrival{ID: 1<<53 + int64(i), MailboxID: 7}
	}
	n.offer(list, false)
	text, err := n.text()
	if err != nil || len(text) > maxText || strings.Contains(string(text), "actions") || !strings.Contains(string(text), `"path":"/m/1"`) {
		t.Errorf("%d bytes, %v", len(text), err)
	}
	n = notification{}
	n.offer(append(list, cache.Arrival{ID: 1}), false)
	if n.Actions != nil {
		t.Errorf("for more than %d messages: %+v", maxMarked, n)
	}
}

func TestWhatDoesNotNotify(t *testing.T) {
	t.Parallel()
	for name, prepare := range map[string]func(e *env, ids []int64){
		"read meanwhile":     func(e *env, ids []int64) { e.exec(`UPDATE messages SET seen = 1`) },
		"read only here":     func(e *env, ids []int64) { e.seenHere(1, ids...) },
		"moved to junk":      func(e *env, ids []int64) { e.exec(`UPDATE messages SET mailbox_id = 8`) },
		"deleted":            func(e *env, ids []int64) { e.exec(`DELETE FROM messages`) },
		"silent account":     func(e *env, ids []int64) { e.must(e.store.SetNotify(t.Context(), 1, 5, false)) },
		"paused account":     func(e *env, ids []int64) { e.exec(`UPDATE accounts SET enabled = 0`) },
		"logged out":         func(e *env, ids []int64) { e.must(e.auth.Logout(t.Context(), e.session)) },
		"password changed":   func(e *env, ids []int64) { e.must(e.auth.SetPassword(t.Context(), "alice", "another password")) },
		"login ran out":      func(e *env, ids []int64) { e.exec(`UPDATE sessions SET expires_at = 1577836800000`) },
		"user deleted":       func(e *env, ids []int64) { e.exec(`DELETE FROM users`) },
		"device was removed": func(e *env, ids []int64) { e.must(e.store.Remove(t.Context(), 1, 1)) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			// Prevents that anything is sent before the preparation is done, however long that takes:
			// a password needs its time on a busy computer. The page is for the moment before the lock.
			closePage := e.hub.OpenPage(1, "p")
			e.hub.SetVisible(1, "p", true)
			ids := e.deliver("Ada: Hi")
			func() {
				e.service.mu.Lock()
				defer e.service.mu.Unlock()
				prepare(e, ids)
				closePage()
			}()
			e.never("")
		})
	}
}

// seenHere remembers what a user has read in a read-only account.
func (e *env) seenHere(userID int64, ids ...int64) {
	e.t.Helper()
	_, err := e.mail.MarkHere(e.t.Context(), userID, ids, true)
	e.must(err)
}

// TestNumberWithoutWhatWasReadHere is about the number on the icon.
func TestNumberWithoutWhatWasReadHere(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	authtest.AddUser(t, e.db, "bob")
	closePage := e.hub.OpenPage(1, "p")
	e.hub.SetVisible(1, "p", true)
	ids := e.deliver("Ada: a", "Bob: b", "Cy: c")
	e.seenHere(1, ids[0])
	e.seenHere(2, ids[1], ids[2]) // that is of no importance to the first user
	closePage()
	e.eventually("2 new messages|Cy, Bob|/")
	if e.unread == nil || *e.unread != 2 {
		t.Errorf("the number is %v", e.unread)
	}
}

func TestWaitsWhileTheUserIsThere(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	defer e.hub.OpenPage(1, "p")()
	e.hub.SetVisible(1, "p", true)
	start := time.Now()
	ids := e.deliver("Ada: Hi")
	e.eventually(fmt.Sprintf("Ada|Hi|/m/%d", ids[0]))
	if took := time.Since(start); took < patience {
		t.Errorf("only waited %v", took)
	}

	e.hub.SetVisible(1, "p", false)
	if e.hub.Visible(1) || e.hub.Visible(2) {
		t.Error("still visible")
	}
}

func TestAnswersOfThePushService(t *testing.T) {
	t.Parallel()
	status := func(codes ...int) func(int, http.ResponseWriter, *http.Request) {
		return func(call int, w http.ResponseWriter, _ *http.Request) {
			if call <= len(codes) {
				w.WriteHeader(codes[call-1])
			}
		}
	}
	for _, tt := range []struct {
		name    string
		answer  func(int, http.ResponseWriter, *http.Request)
		calls   int
		arrives bool
		devices int
	}{
		{"works", nil, 1, true, 1},
		{"gone", status(410), 1, false, 0},
		{"not found", status(404), 1, false, 0},
		{"too large", status(413), 1, false, 1},
		{"wrong signature", status(403), 1, false, 1},
		{"busy once", status(503), 2, true, 1},
		{"always busy", status(500, 500, 500, 500), 3, false, 1},
		{"later", func(call int, w http.ResponseWriter, _ *http.Request) {
			if call == 1 {
				w.Header().Set("Retry-After", "1")
				w.WriteHeader(429)
			}
		}, 2, true, 1},
		{"much later", func(_ int, w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Retry-After", "90000")
			w.WriteHeader(429)
		}, 1, false, 1},
		{"redirect", func(_ int, w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Location", "/elsewhere")
			w.WriteHeader(307)
		}, 1, false, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			e.answer = tt.answer
			start := time.Now()
			ids := e.deliver("Ada: Secret subject")
			want := ""
			if tt.arrives {
				want = fmt.Sprintf("Ada|Secret subject|/m/%d", ids[0])
				e.eventually(want)
			}
			e.never(want)
			e.mu.Lock()
			calls := e.calls
			e.mu.Unlock()
			if calls != tt.calls || e.devices() != tt.devices {
				t.Errorf("%d calls, %d devices", calls, e.devices())
			}
			if tt.name == "later" && time.Since(start) < time.Second {
				t.Error("did not wait")
			}
			e.service.Close()
			for _, secret := range []string{"secret-address", "Secret subject", "Ada"} {
				if strings.Contains(e.log.String(), secret) {
					t.Errorf("%q is in the log: %s", secret, e.log)
				}
			}
		})
	}
}

func TestNoAnswerAndPrivateAddresses(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	opts := e.options()
	opts.Allowed = nil // as it really is
	service := NewService(e.store, e.mail, e.calendar, e.hub, opts)
	defer service.Close()
	id, err := e.auth.SessionID(t.Context(), e.session)
	e.must(err)
	if err := service.Test(t.Context(), 1, id); err == nil || e.calls != 0 {
		t.Errorf("the local network was reached: %v", err)
	}
	e.must(e.service.Test(t.Context(), 1, id))
	e.eventually("Scrinium|Notifications work on this device.|/settings/notifications")
	e.remote.Close()
	if err := e.service.Test(t.Context(), 1, id); err == nil {
		t.Error("no error without a push service")
	}
	if strings.Contains(e.log.String(), "secret-address") {
		t.Errorf("log: %s", e.log)
	}
}

func TestRegister(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	// Again from the same browser, with a new address.
	e.must(e.register(e.session, "/new"))
	if e.devices() != 1 {
		t.Errorf("%d devices", e.devices())
	}
	// The same browser with another login replaces it, too.
	second := e.login()
	e.must(e.register(second, "/new"))
	if e.devices() != 1 {
		t.Errorf("%d devices", e.devices())
	}
	for i := range maxDevices - 1 {
		e.must(e.register(e.login(), fmt.Sprint("/", i)))
	}
	if err := e.register(e.login(), "/one-too-many"); err == nil || e.devices() != maxDevices {
		t.Errorf("%v, %d devices", err, e.devices())
	}
	e.must(e.register(second, "/renewed")) // still possible

	key, secret := e.browser.keys()
	for name, s := range map[string]Subscription{
		"plain http":   {"http://push.test/x", key, secret},
		"no address":   {"", key, secret},
		"password":     {"https://a:b@push.test/x", key, secret},
		"too long":     {"https://push.test/" + strings.Repeat("x", 3000), key, secret},
		"bad key":      {"https://push.test/x", key[:40], secret},
		"not on curve": {"https://push.test/x", encoding.EncodeToString(append([]byte{4}, make([]byte, 64)...)), secret},
		"short secret": {"https://push.test/x", key, "AAAA"},
	} {
		if err := e.store.Register(t.Context(), 1, 1, NewDevice{Subscription: s}, ""); err == nil {
			t.Errorf("%s is accepted", name)
		}
	}

	var sealed string
	e.must(e.db.QueryRow(`SELECT group_concat(subscription_enc || endpoint_hash) FROM push_devices`).Scan(&sealed))
	if strings.Contains(sealed, "https") {
		t.Error("addresses are readable")
	}
}

func TestSecretKeys(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	before, err := e.store.PublicKey(t.Context())
	e.must(err)
	same := NewStore(e.db, testBox(t, 1))
	if key, err := same.PublicKey(t.Context()); err != nil || key != before || e.devices() != 1 {
		t.Errorf("after a restart: %v, %d devices", err, e.devices())
	}
	other := NewStore(e.db, testBox(t, 2))
	if key, err := other.PublicKey(t.Context()); err != nil || key == before || key == "" || e.devices() != 0 {
		t.Errorf("with another key: %v, %d devices", err, e.devices())
	}
	none := NewStore(e.db, nil)
	if key, err := none.PublicKey(t.Context()); err != nil || key != "" {
		t.Errorf("without a key: %q %v", key, err)
	}
}

// What strangers write is cut, so that every notification fits.
func TestLongTexts(t *testing.T) {
	t.Parallel()
	for _, r := range []string{"<", "ä", "😀", "\u202e", "\x00", "\n"} {
		long := strings.Repeat(r, 1000)
		for _, list := range [][]cache.Arrival{{{ID: 1 << 60, Sender: long, Subject: long}}, {{ID: 1 << 60, Sender: long}, {Sender: long + "a"}, {Sender: "b" + long}}} {
			n := about(list, nil, target{detail: "subject", language: "de"})
			n.offer(list, true)
			text, err := n.text()
			if err != nil {
				t.Fatal(err)
			}
			if len(text) > maxText || strings.ContainsAny(n.Title+n.Body, "\x00\n\u202e") {
				t.Errorf("%q: %d bytes, %q", r, len(text), n.Title)
			}
		}
	}
}

// TestSharedInbox tells bob about mail in the inbox of alice, as long as he wants that and may
// read it.
func TestSharedInbox(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	authtest.AddUser(t, e.db, "bob")
	session, err := e.auth.Login(t.Context(), "bob", "correct horse battery", auth.Client{IP: netip.MustParseAddr("1.2.3.4")})
	e.must(err)
	key, secret := e.browser.keys()
	e.must(e.store.Register(t.Context(), session.User.ID, session.ID, NewDevice{Subscription{e.remote.URL + "/device/bob", key, secret}, "Firefox", "en", "Europe/Berlin"}, "https://mail.test"))
	e.exec(`DELETE FROM push_devices WHERE user_id = 1`) // only bob is of interest here
	e.part = []int{1}                                    // an invitation is not compared with his calendar
	forget := func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		e.got = nil
	}
	for _, share := range []string{
		`INSERT INTO shares (id, owner_id, grantee_id, kind, mailbox_id, permission, created_at) VALUES (1, 1, 2, 'mailbox', 7, 'read', 1767225600000)`,
		`INSERT INTO shares (id, owner_id, grantee_id, kind, account_id, permission, created_at) VALUES (1, 1, 2, 'account', 5, 'read', 1767225600000)`,
	} {
		e.exec(`DELETE FROM messages`)
		e.exec(share)
		e.deliver("Ada: Not wanted")
		e.never("")
		e.exec(`UPDATE shares SET notify = 1`)
		id := e.deliver("Ada: Lunch?")[0]
		e.eventually(fmt.Sprintf("Ada|Lunch?|/mailbox/7/m/%d", id))
		if got := e.buttons(); got != fmt.Sprintf("seen=Mark as read [%d] in 7", id) {
			t.Errorf("shared to read: %s", got)
		}
		if e.unread == nil || *e.unread != 2 {
			t.Errorf("the number is %v", e.unread)
		}
		forget()
		for _, change := range [][2]string{
			{`UPDATE shares SET hidden = 1`, `UPDATE shares SET hidden = 0`},
			{`UPDATE accounts SET enabled = 0`, `UPDATE accounts SET enabled = 1`},
			{`UPDATE users SET locked = 1 WHERE id = 2`, `UPDATE users SET locked = 0 WHERE id = 2`},
		} {
			e.exec(change[0])
			e.deliver("Ada: Nobody hears")
			e.never("")
			e.exec(change[1])
		}
		// It ends while a message waits.
		closePage := e.hub.OpenPage(2, "p")
		e.hub.SetVisible(2, "p", true)
		e.service.Arrived(1, 5, []mailsync.Arrival{{ID: id}})
		time.Sleep(patience / 2)
		e.exec(`DELETE FROM shares`)
		closePage()
		e.never("")
	}
}

func TestLater(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ detail, language, back, several, unanswered string }{
		{"subject", "", "Back: Ada|Hi", "Scrinium|2 messages are back", "Nobody has answered you yet|Hi"},
		{"sender", "de", "Wieder da: Ada|", "Scrinium|2 Nachrichten sind wieder da", "Dir hat noch niemand geantwortet|"},
		{"none", "", "Scrinium|A message is back", "Scrinium|2 messages are back", "Nobody has answered you yet|"},
	} {
		e := newEnv(t)
		ids := e.deliver("Ada: Hi", "Bob: Ho")
		e.exec(`UPDATE messages SET seen = 1`) // so that they are not new
		e.exec(`UPDATE user_settings SET notify_detail = ?, language = ?`, tt.detail, tt.language)
		one := fmt.Sprintf("|/mailbox/%d/m/%d", e.inbox, ids[0])
		e.service.Returned(1, 5, ids[:1])
		e.eventually(tt.back + one)
		e.service.Returned(1, 5, ids)
		e.eventually(tt.back + one + "\n" + tt.several + "|/")
		e.service.Unanswered(1, 5, ids[:1])
		all := tt.back + one + "\n" + tt.several + "|/\n" + tt.unanswered + one
		e.eventually(all)
		e.must(e.store.SetNotify(t.Context(), 1, 5, false))
		e.service.Returned(1, 5, ids)
		e.never(all)
	}
}
