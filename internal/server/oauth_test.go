package server

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/mail/send"
	"github.com/juggle55/scrinium/internal/oauth"
	"github.com/juggle55/scrinium/internal/oauth/oauthtest"
)

func TestMain(m *testing.M) {
	connect.AgainPause = 20 * time.Millisecond
	oauthtest.Main(m)
}

const gmailAlice, gmailBob = "alice@gmail.test", "bob@gmail.test"

// logBuffer collects the log of a test.
type logBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}
func (l *logBuffer) String() string { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

// signInServer is set up for signing in at a simulated provider. At the end
// it checks that no secret got into the log or an answer.
type signInServer struct {
	*accountServer
	g    *oauthtest.Sim
	seen strings.Builder // all answers
}

func newSignInServer(t *testing.T, provider string) *signInServer {
	t.Helper()
	logged, before := &logBuffer{}, slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logged, &slog.HandlerOptions{Level: slog.LevelDebug})))
	s := &signInServer{accountServer: newAccountServer(t, testBox(t)), g: oauthtest.Start(t, provider, gmailAlice, gmailBob)}
	s.opts.Accounts = accounts.NewStore(s.db, testBox(t), s.g.Provider)
	s.opts.Providers, s.opts.PublicURL, s.opts.Frontend = []*oauth.Provider{s.g.Provider}, "https://example.com", fstest.MapFS{}
	s.opts = withMail(s.opts)
	s.h = New(s.opts)
	for _, start := range []func() error{s.opts.Sync.Start, s.opts.Send.Start} {
		if err := start(); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		s.opts.Send.Close()
		s.opts.Sync.Close()
		slog.SetDefault(before)
		for name, text := range map[string]string{"log": logged.String(), "API": s.seen.String()} {
			for _, secret := range []string{oauthtest.Mark, oauthtest.ClientSecret, oauthtest.AppPassword} {
				if i := strings.Index(text, secret); i >= 0 {
					t.Errorf("the %s contains a secret: %s", name, text[max(0, i-200):min(len(text), i+100)])
				}
			}
		}
	})
	return s
}

func (s *signInServer) call(who *http.Cookie, method, path, body string, want int) *httptest.ResponseRecorder {
	s.t.Helper()
	rec := s.accountServer.call(who, method, path, body, want)
	fmt.Fprintln(&s.seen, rec.Header(), rec.Body)
	return rec
}

// start returns the address of the sign-in page.
func (s *signInServer) start(body string) string {
	s.t.Helper()
	return decode[struct{ URL string }](s.t, s.call(s.alice, "POST", "/api/v1/oauth/"+s.g.Provider.ID+"/start", body, 200)).URL
}

// signIn goes all the way; choose is the address picked at the provider.
func (s *signInServer) signIn(body, choose string) oauth.Result {
	s.t.Helper()
	if s.g.Provider.ByCode() {
		if err := s.g.Enter(s.startCode(body).Code, choose); err != nil {
			s.t.Fatal(err)
		}
		return s.untilEntered()
	}
	back, err := s.g.Agree(s.start(body), choose)
	if err != nil {
		s.t.Fatal(err)
	}
	return s.comeBack(s.alice, back)
}

// startCode returns the code that the user has to enter.
func (s *signInServer) startCode(body string) oauth.Code {
	s.t.Helper()
	return *decode[signInResponse](s.t, s.call(s.alice, "POST", "/api/v1/oauth/"+s.g.Provider.ID+"/start", body, 200)).Code
}

func (s *signInServer) askForCode(who *http.Cookie) oauth.Result {
	s.t.Helper()
	return decode[oauth.Result](s.t, s.call(who, "POST", "/api/v1/oauth/code", "", 200))
}

// untilEntered asks as the page does.
func (s *signInServer) untilEntered() (r oauth.Result) {
	s.t.Helper()
	s.eventually("the code counts", func() bool { r = s.askForCode(s.alice); return !r.Waiting })
	return r
}

func (s *signInServer) comeBack(who *http.Cookie, address string) oauth.Result {
	s.t.Helper()
	rec := s.call(who, "GET", strings.TrimPrefix(address, "https://example.com"), "", 303)
	if to := rec.Header().Get("Location"); to != "/settings/accounts?signin" {
		s.t.Errorf("redirected to %s", to)
	}
	return decode[oauth.Result](s.t, s.call(who, "GET", "/api/v1/oauth/result", "", 200))
}

func (s *signInServer) account(id int64) accounts.Account {
	s.t.Helper()
	for _, a := range decode[[]accounts.Account](s.t, s.call(s.alice, "GET", "/api/v1/accounts", "", 200)) {
		if a.ID == id {
			return a
		}
	}
	s.t.Fatalf("no account %d", id)
	return accounts.Account{}
}

// eventually waits for the background work.
func (s *signInServer) eventually(what string, ok func() bool) {
	s.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			s.t.Fatalf("waited in vain: %s", what)
		}
	}
}

func (s *signInServer) state(id int64) string {
	return string(s.opts.Sync.Status(id).State)
}

const (
	newAccountAt = `{"email":"alice@gmail.test","name":"Private","color":"#aa3300","icon":"star"}`
	hello        = "From: bob@example.test\nTo: alice@gmail.test\nSubject: Hello\n\nHi"
)

func TestSignIn(t *testing.T) { oauthtest.Each(t, testSignIn) }

func testSignIn(t *testing.T, provider string) {
	s := newSignInServer(t, provider)
	if err := s.g.Append(gmailAlice, hello); err != nil {
		t.Fatal(err)
	}
	if got := s.call(s.alice, "GET", "/api/v1/oauth/providers", "", 200).Body.String(); got != `[{"id":"`+s.g.Provider.ID+`","name":"`+s.g.Provider.Name+`"}]`+"\n" {
		t.Errorf("providers: %s", got)
	}
	r := s.signIn(newAccountAt, gmailAlice)
	if r.Error != nil || r.AccountID == 0 {
		t.Fatalf("result %+v", r)
	}
	if body := s.call(s.alice, "GET", "/api/v1/oauth/result", "", 200).Body.String(); body != "null\n" {
		t.Errorf("result told twice: %s", body)
	}
	a := s.account(r.AccountID)
	if a.Name != "Private" || a.Icon != accounts.IconStar || a.Mail.Username != gmailAlice || a.Mail.SaveSent || !a.Enabled || a.Mail.AuthMethod != accounts.XOAuth2 || a.Mail.Provider != s.g.Provider.ID || a.Mail.NeedsSignIn {
		t.Errorf("account %+v", a)
	}
	s.eventually("mail is synced", func() bool { return len(s.inbox()) == 1 })
	if s.g.Renewals() != 0 {
		t.Errorf("%d renewals right after signing in", s.g.Renewals())
	}

	path := fmt.Sprint("/api/v1/accounts/", a.ID)
	// Opening a message and sending use the token, too.
	if body := s.call(s.alice, "GET", fmt.Sprint("/api/v1/messages/", s.inbox()[0].ID), "", 200).Body.String(); !strings.Contains(body, "Hi") {
		t.Errorf("message: %s", body)
	}
	s.send(a.ID)
	s.eventually("the message is sent", func() bool { return len(s.g.Sent()) == 1 })

	// The token cannot be sent elsewhere, but harmless settings can change.
	for _, change := range []string{`{"mail":{"imapHost":"evil.example"}}`, `{"mail":{"smtpPort":25}}`, `{"mail":{"imapSecurity":"none"}}`, `{"mail":{"username":"bob@gmail.test"}}`} {
		s.call(s.alice, "PATCH", path, change, 400)
	}
	s.call(s.alice, "POST", "/api/v1/accounts/test", withoutPassword(a.ID, map[string]any{"imapHost": "evil.example"}), 400)
	s.call(s.alice, "PATCH", path, `{"name":"Work"}`, 200)
	s.call(s.bob, "POST", "/api/v1/oauth/"+s.g.Provider.ID+"/start", fmt.Sprintf(`{"accountId":%d}`, a.ID), 404)
	s.call(s.alice, "POST", "/api/v1/oauth/"+s.g.Provider.ID+"/start", strings.Replace(newAccountAt, "star", "unicorn", 1), 400)
}

func (s *signInServer) send(accountID int64) {
	s.t.Helper()
	draft := decode[send.Draft](s.t, s.call(s.alice, "POST", "/api/v1/drafts", fmt.Sprintf(`{"accountId":%d}`, accountID), 201))
	s.call(s.alice, "PUT", fmt.Sprint("/api/v1/drafts/", draft.ID), fmt.Sprintf(`{"senderId":%d,"to":"bob@example.test","subject":"Hi","text":"x"}`, draft.SenderID), 204)
	s.call(s.alice, "PATCH", "/api/v1/preferences", `{"undoSeconds":0}`, 200) // sends at once
	s.call(s.alice, "POST", "/api/v1/messages/send", fmt.Sprintf(`{"draftId":%d}`, draft.ID), 202)
}

func TestSignInFailures(t *testing.T) { oauthtest.Each(t, testSignInFailures) }

func testSignInFailures(t *testing.T, provider string) {
	s := newSignInServer(t, provider)
	for name, c := range map[string]struct {
		choose string
		knobs  oauthtest.Knobs
		want   string
	}{
		"refused":       {"", oauthtest.Knobs{}, "allow"},
		"wrong address": {gmailBob, oauthtest.Knobs{}, "into " + gmailAlice},
		"mail unticked": {gmailAlice, oauthtest.Knobs{Scope: "openid"}, "tick the permission"},
		"no refresh":    {gmailAlice, oauthtest.Knobs{NoRefresh: true}, "short time"},
		"IMAP off":      {gmailAlice, oauthtest.Knobs{RefuseAll: true}, "administrator"},
	} {
		s.g.Set(c.knobs)
		if r := s.signIn(newAccountAt, c.choose); !strings.Contains(r.Error.String(), c.want) {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if s.g.Provider.ByCode() {
		// There is nothing to come back to.
	} else if r := s.comeBack(s.alice, "/api/v1/oauth/callback?state="+stateOf(t, s.start(newAccountAt))+"&error=server_error&error_description=%3Cb%3Eoops"); !strings.HasSuffix(r.Error.String(), "server_error: <b>oops") {
		t.Errorf("error of the provider: %+v", r)
	}
	if list := decode[[]accounts.Account](t, s.call(s.alice, "GET", "/api/v1/accounts", "", 200)); len(list) != 0 {
		t.Errorf("failures left accounts behind: %+v", list)
	}
	s.call(s.alice, "POST", "/api/v1/oauth/"+s.g.Provider.ID+"/start", `{"email":"nonsense"}`, 400)
	s.call(s.alice, "POST", "/api/v1/oauth/other/start", newAccountAt, 404)
	other := s.addPassword("alice", "imap.example.test")
	s.call(s.alice, "POST", "/api/v1/oauth/"+s.g.Provider.ID+"/start", fmt.Sprintf(`{"accountId":%d}`, other), 400)

	s.opts.PublicURL = "https://mail.example.org"
	s.h = New(s.opts)
	if s.g.Provider.ByCode() {
		s.g.Set(oauthtest.Knobs{})
		if r := s.signIn(newAccountAt, gmailAlice); r.Error != nil {
			t.Errorf("a code works at every address: %+v", r)
		}
	} else if body := s.call(s.alice, "POST", "/api/v1/oauth/"+s.g.Provider.ID+"/start", newAccountAt, 409).Body.String(); !strings.Contains(body, s.opts.PublicURL) {
		t.Errorf("at another address: %s", body)
	}
}

func stateOf(t *testing.T, page string) string {
	t.Helper()
	u := httptest.NewRequest("GET", page, nil).URL
	return u.Query().Get("state")
}

func TestCallbackBelongsToTheSession(t *testing.T) {
	t.Parallel()
	oauthtest.Each(t, testCallbackBelongsToTheSession)
}

func testCallbackBelongsToTheSession(t *testing.T, provider string) {
	if provider == oauthtest.ByCode {
		t.Skip("nobody comes back, see TestCodeBelongsToTheSession")
	}
	s := newSignInServer(t, provider)
	back, err := s.g.Agree(s.start(newAccountAt), gmailAlice)
	if err != nil {
		t.Fatal(err)
	}
	// Someone could send bob this link to connect their account to his login.
	if r := s.comeBack(s.bob, back); !strings.Contains(r.Error.String(), "expired") {
		t.Errorf("another user's session: %+v", r)
	}
	rec := do(s.h, "GET", strings.TrimPrefix(back, "https://example.com"), "", nil)
	if rec.Code != 303 || rec.Header().Get("Location") != "/settings/accounts" {
		t.Errorf("without a session: %d, %s", rec.Code, rec.Header().Get("Location"))
	}
	if r := s.comeBack(s.alice, back); r.Error != nil {
		t.Errorf("the right session: %+v", r)
	}
	for _, again := range []string{back, "/api/v1/oauth/callback", "/api/v1/oauth/callback?state=x&code=y"} {
		if r := s.comeBack(s.alice, again); !strings.Contains(r.Error.String(), "expired") {
			t.Errorf("%s: %+v", again, r)
		}
	}
}

// addPassword stores an account of alice's on the simulated mail servers, or
// on another host.
func (s *signInServer) addPassword(user, host string) int64 {
	s.t.Helper()
	p := s.g.Provider
	a, err := s.opts.Accounts.Create(context.Background(), 1, accounts.Settings{Enabled: true, Mail: &accounts.MailSettings{Email: gmailAlice, Username: user, SaveSent: true, IMAPHost: host, IMAPPort: p.IMAPPort, IMAPSecurity: "tls", SMTPHost: p.SMTPHost, SMTPPort: p.SMTPPort, SMTPSecurity: p.SMTPSecurity}}, accounts.MailPassword(oauthtest.AppPassword))
	if err != nil {
		s.t.Fatal(err)
	}
	return a.ID
}

func TestSwitchingFromAnAppPasswordAndBack(t *testing.T) {
	t.Parallel()
	oauthtest.Each(t, testSwitchingFromAnAppPasswordAndBack)
}

func testSwitchingFromAnAppPasswordAndBack(t *testing.T, provider string) {
	s := newSignInServer(t, provider)
	if err := s.g.Append(gmailAlice, hello); err != nil {
		t.Fatal(err)
	}
	id := s.addPassword(gmailAlice, "127.0.0.1")
	s.opts.Sync.Refresh(id)
	s.eventually("mail is synced", func() bool { return len(s.inbox()) == 1 })
	message := s.inbox()[0].ID

	if r := s.signIn(fmt.Sprintf(`{"accountId":%d}`, id), gmailAlice); r.Error != nil || r.AccountID != id {
		t.Fatalf("result %+v", r)
	}
	if a := s.account(id); a.Mail.AuthMethod != accounts.XOAuth2 || a.Mail.HasPassword || a.Mail.SaveSent {
		t.Errorf("after switching: %+v", a)
	}
	if list := s.inbox(); len(list) != 1 || list[0].ID != message {
		t.Errorf("the cache was not kept: %+v", list)
	}
	s.eventually("syncing with a token", func() bool { return s.state(id) == "idle" && s.g.Logins() > 2 })

	s.call(s.alice, "PATCH", fmt.Sprint("/api/v1/accounts/", id), `{"password":"`+oauthtest.AppPassword+`"}`, 200)
	if a := s.account(id); a.Mail.AuthMethod != accounts.Password || !a.Mail.HasPassword || a.Mail.Provider != "" {
		t.Errorf("after switching back: %+v", a)
	}
	logins := s.g.Logins()
	s.eventually("syncing with the password", func() bool { return s.state(id) == "idle" })
	if list := s.inbox(); len(list) != 1 || list[0].ID != message || s.g.Logins() != logins {
		t.Errorf("after switching back: %+v, %d logins with a token", list, s.g.Logins()-logins)
	}
}

func TestSignInAgainAfterThePermissionEnded(t *testing.T) {
	t.Parallel()
	oauthtest.Each(t, testSignInAgainAfterThePermissionEnded)
}

func testSignInAgainAfterThePermissionEnded(t *testing.T, provider string) {
	s := newSignInServer(t, provider)
	id := s.signIn(newAccountAt, gmailAlice).AccountID
	s.eventually("synced", func() bool { return s.state(id) == "idle" })

	s.g.Revoke()
	s.opts.Sync.Refresh(id)
	s.eventually("syncing stops", func() bool { return s.state(id) == "stopped" && s.account(id).Mail.NeedsSignIn })
	if e := s.opts.Sync.Status(id).LastError.String(); !strings.Contains(e, "Sign in again") {
		t.Errorf("status: %s", e)
	}

	s.send(id)
	outbox := func() string { return s.call(s.alice, "GET", "/api/v1/outbox", "", 200).Body.String() }
	s.eventually("the message fails", func() bool { return strings.Contains(outbox(), `"failed"`) })
	if !strings.Contains(outbox(), "Sign in again") {
		t.Errorf("outbox: %s", outbox())
	}

	// The wrong address changes nothing.
	if r := s.signIn(fmt.Sprintf(`{"accountId":%d}`, id), gmailBob); r.Error == nil || !s.account(id).Mail.NeedsSignIn {
		t.Errorf("wrong address: %+v", r)
	}
	if r := s.signIn(fmt.Sprintf(`{"accountId":%d}`, id), gmailAlice); r.Error != nil || r.AccountID != id {
		t.Fatalf("result %+v", r)
	}
	s.eventually("synced again", func() bool { return s.state(id) == "idle" })
	entry := decode[[]struct{ ID int64 }](t, s.call(s.alice, "GET", "/api/v1/outbox", "", 200))[0]
	rec := do(s.h, "POST", fmt.Sprintf("/api/v1/outbox/%d/retry", entry.ID), "", s.alice)
	if rec.Code >= 300 {
		t.Fatalf("retry: %d %s", rec.Code, rec.Body)
	}
	s.eventually("the message is sent", func() bool { return len(s.g.Sent()) == 1 })
}
