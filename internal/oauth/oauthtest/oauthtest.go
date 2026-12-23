// Package oauthtest simulates Google for tests: the page where users agree,
// the token endpoint, and mail servers that accept tokens. Nothing but tests
// may import it.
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
		IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}, IsCA: true, BasicConstraintsValid: true,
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

// Google is the simulated provider. Change the fields through Set.
type Google struct {
	Provider *oauth.Provider

	mu       sync.Mutex
	knobs    Knobs
	codes    map[string]grant  // by code
	refresh  map[string]string // address by refresh token
	access   map[string]string // address by access token
	users    map[string]*imapmemserver.User
	renewals int
	logins   int
	sent     []string
	mem      *imapmemserver.Server
	closers  []func()
}

type grant struct{ email, redirect, challenge string }

// Knobs make the provider misbehave.
type Knobs struct {
	Status    int           // answer of the token endpoint, if not 0
	Answer    string        // its body
	Scope     string        // granted scope, if not the requested one
	NoRefresh bool          // leaves out the refresh token
	Lifetime  time.Duration // of access tokens, one hour if 0
	Delay     time.Duration // of the token endpoint
	RefuseAll bool          // the mail servers accept no token
}

// Start runs the servers until the test ends.
func Start(t testing.TB, emails ...string) *Google {
	t.Helper()
	g, err := New(emails...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(g.Close)
	return g
}

// New runs the servers until Close.
func New(emails ...string) (*Google, error) {
	g := &Google{codes: map[string]grant{}, refresh: map[string]string{}, access: map[string]string{},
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
	token := httptest.NewUnstartedServer(http.HandlerFunc(g.token))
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
	imapPort, err := g.listen(imapSrv.Serve)
	if err != nil {
		return nil, err
	}
	smtpPort, err := g.listen(smtpSrv.Serve)
	if err != nil {
		return nil, err
	}
	g.closers = append(g.closers, func() { imapSrv.Close() }, func() { smtpSrv.Close() })

	g.Provider = oauth.Google(ClientID, ClientSecret)
	g.Provider.AuthURL, g.Provider.TokenURL = page.URL+"/auth", token.URL+"/token"
	g.Provider.IMAPHost, g.Provider.IMAPPort, g.Provider.OldIMAPHosts = "127.0.0.1", imapPort, nil
	g.Provider.SMTPHost, g.Provider.SMTPPort = "127.0.0.1", smtpPort
	return g, nil
}

func (g *Google) listen(serve func(net.Listener) error) (port int, err error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	go serve(tls.NewListener(l, &tls.Config{Certificates: []tls.Certificate{certificate}})) //nolint:errcheck
	return l.Addr().(*net.TCPAddr).Port, nil
}

func (g *Google) Close() {
	for _, f := range g.closers {
		f()
	}
}

// Set changes how the provider behaves from now on.
func (g *Google) Set(k Knobs) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.knobs = k
}

// Revoke ends all permissions, as users can in their Google account.
func (g *Google) Revoke() {
	g.mu.Lock()
	defer g.mu.Unlock()
	clear(g.refresh)
	clear(g.access)
}

// EndAccess makes all access tokens invalid early. Refresh tokens stay.
func (g *Google) EndAccess() {
	g.mu.Lock()
	defer g.mu.Unlock()
	clear(g.access)
}

// Renewals counts the requests for a new access token.
func (g *Google) Renewals() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.renewals
}

// Logins counts the attempts to log in with a token.
func (g *Google) Logins() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.logins
}

// Sent returns the messages the SMTP server accepted.
func (g *Google) Sent() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.sent...)
}

// Append puts a message into the inbox.
func (g *Google) Append(email, raw string) error {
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
func (g *Google) Grant(email string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	t := Mark + "-refresh-" + rand.Text()
	g.refresh[t] = email
	return t
}

// Agree does what a user does on the sign-in page and returns where the
// browser is sent. An empty address means that the user refuses.
func (g *Google) Agree(signInURL, email string) (string, error) {
	u, err := url.Parse(signInURL)
	if err != nil {
		return "", err
	}
	q := u.Query()
	for k, want := range map[string]string{
		"response_type": "code", "client_id": ClientID, "scope": "https://mail.google.com/",
		"code_challenge_method": "S256", "access_type": "offline", "prompt": "consent",
	} {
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

// page is for trying it with a real browser.
func (g *Google) page(w http.ResponseWriter, r *http.Request) {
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
	fmt.Fprintf(w, "<title>Simulated Google</title><h1>Simulated Google</h1><p>Asked for %s</p>", html.EscapeString(q.Get("login_hint")))
	link := func(email, text string) {
		q.Set("choose", email)
		fmt.Fprintf(w, `<p><a href="/auth?%s">%s</a></p>`, html.EscapeString(q.Encode()), html.EscapeString(text))
	}
	for e := range g.users {
		link(e, "Allow as "+e)
	}
	link("", "Refuse")
}

func (g *Google) token(w http.ResponseWriter, r *http.Request) {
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
	if r.PostFormValue("client_id") != ClientID || r.PostFormValue("client_secret") != ClientSecret || r.URL.RawQuery != "" {
		fail("invalid_client")
		return
	}
	var email string
	out := map[string]any{"token_type": "Bearer", "scope": "https://mail.google.com/"}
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
	case "refresh_token":
		g.renewals++
		if k.Status != 0 {
			w.WriteHeader(k.Status)
			io.WriteString(w, k.Answer) //nolint:errcheck
			return
		}
		if email = g.refresh[r.PostFormValue("refresh_token")]; email == "" {
			fail("invalid_grant")
			return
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
	g       *Google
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
	g *Google
}

func (*imapSession) AuthenticateMechanisms() []string { return []string{sasl.Plain, "XOAUTH2"} }

func (s *imapSession) Authenticate(mech string) (sasl.Server, error) {
	if mech == sasl.Plain {
		return sasl.NewPlainServer(func(_, user, password string) error { return s.Login(user, password) }), nil
	}
	return &xoauth2{g: s.g, ok: func(email string) error { return s.Login(email, AppPassword) },
		refused: &imap.Error{Type: imap.StatusResponseTypeNo, Text: "SASL authentication failed"}}, nil
}

type smtpBackend struct{ g *Google }

func (b smtpBackend) NewSession(*smtp.Conn) (smtp.Session, error) { return &smtpSession{g: b.g}, nil }

type smtpSession struct{ g *Google }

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
	return &xoauth2{g: s.g, ok: func(string) error { return nil }, refused: refused}, nil
}
