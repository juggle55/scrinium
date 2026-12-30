// Package oauthtest simulates Google and Microsoft for tests: the page where
// users agree, the token endpoint, and mail servers that accept tokens. Nothing
// but tests may import it.
package oauthtest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"html"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
	"github.com/emersion/go-sasl"
	"github.com/emersion/go-smtp"

	"github.com/juggle55/scrinium/internal/oauth"
)

const (
	ClientID     = "client-id"
	ClientSecret = "simulated-client-secret"
	AppPassword  = "simulated-app-password"
	// Mark is part of every token and code, so tests can look for leaks.
	Mark = "SIMULATED"
)

var certificate tls.Certificate

// Main runs the tests of a package with a certificate that the whole process
// trusts. Call it from TestMain.
func Main(m *testing.M) {
	remove, err := Trust()
	if err != nil {
		log.Fatal(err)
	}
	code := m.Run()
	remove()
	os.Exit(code)
}

// Trust makes the certificate of the simulated servers valid. It has to run
// before anything else verifies a certificate, as Go loads the list once.
func Trust() (remove func(), err error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}, DNSNames: []string{"localhost"}, IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	certificate = tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
	f, err := os.CreateTemp("", "scrinium-test-*.pem")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	os.Setenv("SSL_CERT_FILE", f.Name()) //nolint:errcheck
	return func() { os.Remove(f.Name()) }, pem.Encode(f, &pem.Block{Type: "CERTIFICATE", Bytes: der})
}

// Sim is a simulated provider.
type Sim struct {
	Provider *oauth.Provider

	mu       sync.Mutex
	knobs    Knobs
	codes    map[string]grant    // by code
	devices  map[string]*entered // by the code that stands for the one the user enters
	refresh  map[string]string   // address by refresh token
	access   map[string]string   // address by access token
	users    map[string]*imapmemserver.User
	renewals int
	logins   int
	sent     []string
	mem      *imapmemserver.Server
	closers  []func()
}

type grant struct{ email, redirect, challenge string }

// entered is a code that a user has to enter.
type entered struct {
	user, email string
	done        bool
}

// ByCode is the id of a Microsoft without a secret, where users sign in with a code.
const ByCode = "microsoft with a code"

// Knobs make the provider misbehave.
type Knobs struct {
	Status    int           // answer of the token endpoint, if not 0
	Answer    string        // its body
	Scope     string        // granted scope, if not the requested one
	NoRefresh bool          // leaves out the refresh token
	Lifetime  time.Duration // of access tokens, one hour if 0
	Delay     time.Duration // of the token endpoint
	RefuseAll bool          // the mail servers accept no token

	// Only Microsoft:
	NotConnected int    // so many IMAP logins fail although the token is valid
	LaterToo     bool   // the same failure, but after the login
	SMTPError    string // refuses to send with this text
	Work         bool   // the account is not a personal one
	SlowDown     bool   // wants to be asked for the tokens of a code less often
	Private      bool   // the application does not allow public client flows
	KeepOld      bool   // refresh tokens stay valid after use, as the real ones do for a while
}

// Start runs the servers of the provider with this id until the test ends.
func Start(t testing.TB, id string, emails ...string) *Sim {
	t.Helper()
	g, err := New(id, emails...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(g.Close)
	return g
}

// Each runs a test for every provider.
func Each(t *testing.T, test func(t *testing.T, id string)) {
	for _, id := range []string{"google", "microsoft", ByCode} {
		t.Run(id, func(t *testing.T) { test(t, id) })
	}
}

// New runs the servers until Close.
func New(id string, emails ...string) (*Sim, error) {
	g := &Sim{codes: map[string]grant{}, devices: map[string]*entered{}, refresh: map[string]string{}, access: map[string]string{},
		users: map[string]*imapmemserver.User{}, mem: imapmemserver.New()}
	for _, e := range emails {
		u := imapmemserver.NewUser(e, AppPassword)
		if err := u.Create("INBOX", nil); err != nil {
			return nil, err
		}
		g.users[e] = u
		g.mem.AddUser(u)
	}
	page := httptest.NewServer(http.HandlerFunc(g.page))
	asked := http.NewServeMux()
	asked.HandleFunc("/token", g.token)
	asked.HandleFunc("/devicecode", g.newCode)
	token := httptest.NewUnstartedServer(asked)
	token.TLS = &tls.Config{Certificates: []tls.Certificate{certificate}}
	token.StartTLS()
	g.closers = append(g.closers, page.Close, token.Close)

	quiet := log.New(io.Discard, "", 0)
	imapSrv := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return &imapSession{Session: g.mem.NewSession(), g: g}, nil, nil
		},
		Caps:   imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapIdle: {}, imap.CapSASLIR: {}},
		Logger: quiet, InsecureAuth: true, // it cannot see the TLS around it
	})
	smtpSrv := smtp.NewServer(smtpBackend{g})
	smtpSrv.Domain, smtpSrv.AllowInsecureAuth, smtpSrv.ErrorLog = "test", true, quiet
	g.Provider = oauth.Google(ClientID, ClientSecret)
	smtpTLS := true
	if id == "microsoft" || id == ByCode {
		secret := ClientSecret
		if id == ByCode {
			secret = ""
		}
		g.Provider = oauth.Microsoft("common", ClientID, secret)
		g.Provider.PersonalSMTPHost = "localhost"
		smtpTLS, smtpSrv.TLSConfig = false, &tls.Config{Certificates: []tls.Certificate{certificate}}
	}
	imapPort, err := g.listen(true, imapSrv.Serve)
	if err != nil {
		return nil, err
	}
	smtpPort, err := g.listen(smtpTLS, smtpSrv.Serve)
	if err != nil {
		return nil, err
	}
	g.closers = append(g.closers, func() { imapSrv.Close() }, func() { smtpSrv.Close() })

	g.Provider.AuthURL, g.Provider.TokenURL = page.URL+"/auth", token.URL+"/token"
	g.Provider.CodeURL = token.URL + "/devicecode"
	g.Provider.IMAPHost, g.Provider.IMAPPort, g.Provider.OldIMAPHosts = "127.0.0.1", imapPort, nil
	g.Provider.SMTPHost, g.Provider.SMTPPort = "127.0.0.1", smtpPort
	return g, nil
}

func (g *Sim) microsoft() bool { return g.Provider.ID == "microsoft" }

func (g *Sim) listen(encrypted bool, serve func(net.Listener) error) (port int, err error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	port = l.Addr().(*net.TCPAddr).Port
	if encrypted {
		l = tls.NewListener(l, &tls.Config{Certificates: []tls.Certificate{certificate}})
	}
	go serve(l) //nolint:errcheck
	return port, nil
}

func (g *Sim) Close() {
	for _, f := range g.closers {
		f()
	}
}

// Set changes how the provider behaves from now on.
func (g *Sim) Set(k Knobs) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.knobs = k
}

// Revoke ends all permissions, as users can in their account.
func (g *Sim) Revoke() {
	g.mu.Lock()
	defer g.mu.Unlock()
	clear(g.refresh)
	clear(g.access)
}

// EndAccess makes all access tokens invalid early. Refresh tokens stay.
func (g *Sim) EndAccess() {
	g.mu.Lock()
	defer g.mu.Unlock()
	clear(g.access)
}

// Renewals counts the requests for a new access token.
func (g *Sim) Renewals() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.renewals
}

// Logins counts the attempts to log in with a token.
func (g *Sim) Logins() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.logins
}

// Sent returns the messages the SMTP server accepted.
func (g *Sim) Sent() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.sent...)
}

// Append puts a message into the inbox.
func (g *Sim) Append(email, raw string) error {
	raw = strings.ReplaceAll(raw, "\n", "\r\n")
	_, err := g.users[email].Append("INBOX", literal{strings.NewReader(raw), int64(len(raw))}, &imap.AppendOptions{Time: time.Now()})
	return err
}

type literal struct {
	io.Reader
	size int64
}

func (l literal) Size() int64 { return l.size }

// Grant returns a valid refresh token without the way through the browser.
func (g *Sim) Grant(email string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	t := Mark + "-refresh-" + rand.Text()
	g.refresh[t] = email
	return t
}

// Agree does what a user does on the sign-in page and returns where the
// browser is sent. An empty address means that the user refuses.
func (g *Sim) Agree(signInURL, email string) (string, error) {
	u, err := url.Parse(signInURL)
	if err != nil {
		return "", err
	}
	q := u.Query()
	want := map[string]string{
		"response_type": "code", "client_id": ClientID, "code_challenge_method": "S256",
		"scope": "https://mail.google.com/", "access_type": "offline", "prompt": "consent",
	}
	if g.microsoft() {
		want["scope"] = "https://outlook.office.com/IMAP.AccessAsUser.All https://outlook.office.com/SMTP.Send offline_access openid"
		want["access_type"], want["prompt"] = "", "select_account"
	}
	for k, want := range want {
		if q.Get(k) != want {
			return "", fmt.Errorf("%s = %q, want %q", k, q.Get(k), want)
		}
	}
	if len(q.Get("code_challenge")) != 43 || q.Get("state") == "" || q.Get("login_hint") == "" {
		return "", fmt.Errorf("incomplete request: %s", signInURL)
	}
	back := url.Values{"state": {q.Get("state")}}
	if email == "" {
		back.Set("error", "access_denied")
	} else {
		g.mu.Lock()
		code := Mark + "-code-" + rand.Text()
		g.codes[code] = grant{email, q.Get("redirect_uri"), q.Get("code_challenge")}
		g.mu.Unlock()
		back.Set("code", code)
		back.Set("scope", q.Get("scope"))
	}
	return q.Get("redirect_uri") + "?" + back.Encode(), nil
}

// newCode hands out a code for the user, and another one for asking.
func (g *Sim) newCode(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if r.PostFormValue("client_id") != ClientID || r.PostFormValue("scope") != strings.Join(g.Provider.Scopes, " ") || g.Provider.ClientSecret != "" {
		w.WriteHeader(400)
		io.WriteString(w, `{"error":"unauthorized_client","error_codes":[700016],"error_description":"simulated"}`) //nolint:errcheck
		return
	}
	device, user := Mark+"-device-"+rand.Text(), rand.Text()[:9]
	g.devices[device] = &entered{user: user}
	json.NewEncoder(w).Encode(map[string]any{ //nolint:errcheck
		"device_code": device, "user_code": user, "verification_uri": "https://microsoft.test/link", "expires_in": 900, "interval": 1,
	})
}

// Enter does what a user does on the page for codes. An empty address means that the user refuses.
func (g *Sim) Enter(code, email string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, e := range g.devices {
		if e.user == code && !e.done {
			e.email, e.done = email, true
			return nil
		}
	}
	return fmt.Errorf("nobody has asked for the code %q", code)
}

// page is for trying it with a real browser.
func (g *Sim) page(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Has("choose") {
		to, err := g.Agree(r.URL.String(), q.Get("choose"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		http.Redirect(w, r, to, http.StatusFound)
		return
	}
	fmt.Fprintf(w, "<title>Simulated %[1]s</title><h1>Simulated %[1]s</h1><p>Asked for %[2]s</p>", g.Provider.Name, html.EscapeString(q.Get("login_hint")))
	link := func(email, text string) {
		q.Set("choose", email)
		fmt.Fprintf(w, `<p><a href="/auth?%s">%s</a></p>`, html.EscapeString(q.Encode()), html.EscapeString(text))
	}
	for e := range g.users {
		link(e, "Allow as "+e)
	}
	link("", "Refuse")
}

func (g *Sim) token(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	k := g.knobs
	g.mu.Unlock()
	time.Sleep(k.Delay)
	g.mu.Lock()
	defer g.mu.Unlock()
	answer := func(status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(v) //nolint:errcheck
	}
	fail := func(code string) { answer(400, map[string]string{"error": code, "error_description": "simulated"}) }
	if r.PostFormValue("client_id") != ClientID || r.PostFormValue("client_secret") != g.Provider.ClientSecret || r.PostForm.Has("client_secret") == (g.Provider.ClientSecret == "") || r.URL.RawQuery != "" {
		fail("invalid_client")
		return
	}
	var email string
	out := map[string]any{"token_type": "Bearer", "scope": strings.Join(g.Provider.Scopes, " ")}
	if g.microsoft() {
		tenant := "9188040d-6c67-4c5b-b112-36a304b66dad"
		if k.Work {
			tenant = "11111111-2222-3333-4444-555555555555"
		}
		part := base64.RawURLEncoding.EncodeToString
		out["id_token"] = part([]byte(`{"alg":"none"}`)) + "." + part([]byte(`{"tid":"`+tenant+`"}`)) + "." + Mark
	}
	switch r.PostFormValue("grant_type") {
	case "authorization_code":
		c, ok := g.codes[r.PostFormValue("code")]
		delete(g.codes, r.PostFormValue("code"))
		sum := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
		if !ok || c.redirect != r.PostFormValue("redirect_uri") || c.challenge != base64.RawURLEncoding.EncodeToString(sum[:]) {
			fail("invalid_grant")
			return
		}
		email = c.email
		if !k.NoRefresh {
			t := Mark + "-refresh-" + rand.Text()
			g.refresh[t] = email
			out["refresh_token"] = t
		}
	case "urn:ietf:params:oauth:grant-type:device_code":
		device := r.PostFormValue("device_code")
		e := g.devices[device]
		switch {
		case e == nil:
			fail("bad_verification_code")
			return
		case k.SlowDown:
			fail("slow_down")
			return
		case !e.done:
			fail("authorization_pending")
			return
		case k.Private:
			answer(401, map[string]any{"error": "invalid_client", "error_codes": []int{7000218}, "error_description": "simulated"})
			return
		}
		delete(g.devices, device) // it works once
		if email = e.email; email == "" {
			fail("authorization_declined")
			return
		}
		if !k.NoRefresh {
			t := Mark + "-refresh-" + rand.Text()
			g.refresh[t] = email
			out["refresh_token"] = t
		}
	case "refresh_token":
		g.renewals++
		if k.Status != 0 {
			w.WriteHeader(k.Status)
			io.WriteString(w, k.Answer) //nolint:errcheck
			return
		}
		old := r.PostFormValue("refresh_token")
		if email = g.refresh[old]; email == "" {
			fail("invalid_grant")
			return
		}
		if g.microsoft() {
			// Stricter than the real one, so that tests notice if the new token is
			// not stored.
			if !k.KeepOld {
				delete(g.refresh, old)
			}
			t := Mark + "-refresh-" + rand.Text()
			g.refresh[t] = email
			out["refresh_token"] = t
		}
	default:
		fail("unsupported_grant_type")
		return
	}
	lifetime := time.Hour
	if k.Lifetime != 0 {
		lifetime = k.Lifetime
	}
	if k.Scope != "" {
		out["scope"] = k.Scope
	}
	t := Mark + "-access-" + rand.Text()
	g.access[t] = email
	out["access_token"], out["expires_in"] = t, int(lifetime.Seconds())
	answer(200, out)
}

// xoauth2 is the server side of a login with a token.
type xoauth2 struct {
	g       *Sim
	ok      func(email string) error
	refused error
	failed  bool
}

func (x *xoauth2) Next(response []byte) (challenge []byte, done bool, err error) {
	if x.failed {
		return nil, false, x.refused
	}
	if response == nil {
		return nil, false, nil
	}
	x.g.mu.Lock()
	x.g.logins++
	user, token, _ := strings.Cut(strings.TrimSuffix(strings.TrimPrefix(string(response), "user="), "\x01\x01"), "\x01auth=Bearer ")
	good := user != "" && x.g.access[token] == user && !x.g.knobs.RefuseAll
	x.g.mu.Unlock()
	if !good {
		x.failed = true
		return []byte(`{"status":"401","schemes":"bearer","scope":"https://mail.google.com/"}`), false, nil
	}
	return nil, true, x.ok(user)
}

type imapSession struct {
	imapserver.Session
	g *Sim
}

func (*imapSession) AuthenticateMechanisms() []string { return []string{sasl.Plain, "XOAUTH2"} }

func (s *imapSession) Authenticate(mech string) (sasl.Server, error) {
	if mech == sasl.Plain {
		return sasl.NewPlainServer(func(_, user, password string) error { return s.Login(user, password) }), nil
	}
	return &xoauth2{g: s.g, ok: func(email string) error {
		s.g.mu.Lock()
		fail := s.g.knobs.NotConnected > 0
		if fail {
			s.g.knobs.NotConnected--
		}
		s.g.mu.Unlock()
		if fail {
			return &imap.Error{Type: imap.StatusResponseTypeNo, Text: "User is authenticated but not connected."}
		}
		return s.Login(email, AppPassword)
	}, refused: &imap.Error{Type: imap.StatusResponseTypeNo, Text: "SASL authentication failed"}}, nil
}

func (s *imapSession) List(w *imapserver.ListWriter, ref string, patterns []string, options *imap.ListOptions) error {
	s.g.mu.Lock()
	fail := s.g.knobs.LaterToo
	s.g.mu.Unlock()
	if fail {
		return &imap.Error{Type: imap.StatusResponseTypeBad, Text: "User is authenticated but not connected."}
	}
	return s.Session.List(w, ref, patterns, options)
}

type smtpBackend struct{ g *Sim }

func (b smtpBackend) NewSession(*smtp.Conn) (smtp.Session, error) { return &smtpSession{g: b.g}, nil }

type smtpSession struct{ g *Sim }

func (*smtpSession) Reset()                               {}
func (*smtpSession) Logout() error                        { return nil }
func (*smtpSession) Mail(string, *smtp.MailOptions) error { return nil }
func (*smtpSession) Rcpt(string, *smtp.RcptOptions) error { return nil }
func (*smtpSession) AuthMechanisms() []string             { return []string{sasl.Plain, "XOAUTH2"} }

func (s *smtpSession) Data(r io.Reader) error {
	raw, err := io.ReadAll(r)
	s.g.mu.Lock()
	defer s.g.mu.Unlock()
	s.g.sent = append(s.g.sent, string(raw))
	return err
}

func (s *smtpSession) Auth(mech string) (sasl.Server, error) {
	refused := &smtp.SMTPError{Code: 535, Message: "Username and Password not accepted"}
	if mech == sasl.Plain {
		return sasl.NewPlainServer(func(_, user, password string) error {
			if s.g.users[user] == nil || password != AppPassword {
				return refused
			}
			return nil
		}), nil
	}
	return &xoauth2{g: s.g, ok: func(string) error {
		s.g.mu.Lock()
		defer s.g.mu.Unlock()
		if text := s.g.knobs.SMTPError; text != "" {
			return &smtp.SMTPError{Code: 535, EnhancedCode: smtp.EnhancedCode{5, 7, 139}, Message: text}
		}
		return nil
	}, refused: refused}, nil
}
