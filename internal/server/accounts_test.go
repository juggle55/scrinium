package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/auth/authtest"
	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/db/dbtest"
	"github.com/juggle55/scrinium/internal/secrets"
)

const (
	mailPassword = "mail-password-1"
	newAccount   = `{"color":"#AA3300","password":"` + mailPassword + `","mail":{"email":"alice@example.test","username":"alice",
		"imapHost":"IMAP.example.test ","imapPort":993,"imapSecurity":"tls",
		"smtpHost":"smtp.example.test","smtpPort":587,"smtpSecurity":"starttls"}}`
)

func testBox(t *testing.T) *secrets.Box {
	t.Helper()
	box, err := secrets.New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	return box
}

// accountServer has two users, both logged in.
type accountServer struct {
	t          *testing.T
	h          http.Handler
	db         *sql.DB
	opts       Options
	alice, bob *http.Cookie
	sim        *davtest.Sim // only with newRouteServer
}

func newAccountServer(t *testing.T, box *secrets.Box) *accountServer {
	t.Helper()
	database, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	dbtest.CheckAtEnd(t, database)
	s := &accountServer{t: t, db: database}
	users := auth.New(database)
	s.opts = withMail(Options{DB: database, Auth: users, Accounts: accounts.NewStore(database, box), Frontend: fstest.MapFS{}})
	s.withCalendar(box, "") // without a server, until a test brings one
	s.alice, s.bob = s.addUser("alice"), s.addUser("bob")
	return s
}

func (s *accountServer) addUser(name string) *http.Cookie {
	s.t.Helper()
	authtest.AddUser(s.t, s.db, name)
	rec := do(s.h, "POST", "/api/v1/auth/login", strings.Replace(goodLogin, "alice", name, 1), nil)
	return rec.Result().Cookies()[0]
}

// call sends a request, checks the status and that no password comes back.
func (s *accountServer) call(who *http.Cookie, method, path, body string, want int) *httptest.ResponseRecorder {
	s.t.Helper()
	rec := do(s.h, method, path, body, who)
	if rec.Code != want {
		s.t.Fatalf("%s %s: %d %s, want %d", method, path, rec.Code, rec.Body, want)
	}
	if strings.Contains(rec.Body.String(), "mail-password") || strings.Contains(rec.Body.String(), `"password":`) {
		s.t.Errorf("%s %s returns the password: %s", method, path, rec.Body)
	}
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("%s: %v", rec.Body, err)
	}
	return v
}

func TestAccountLifecycle(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	if body := s.call(s.alice, "GET", "/api/v1/accounts", "", 200).Body.String(); body != "[]\n" {
		t.Errorf("empty list = %q, want []", body)
	}

	a := decode[accounts.Account](t, s.call(s.alice, "POST", "/api/v1/accounts", newAccount, 201))
	if a.Name != "alice@example.test" || a.Mail.IMAPHost != "imap.example.test" || a.Color != "#aa3300" || !a.Mail.HasPassword || !a.Mail.SaveSent || !a.Enabled || a.DAV != nil {
		t.Errorf("created %+v", a)
	}
	path := fmt.Sprint("/api/v1/accounts/", a.ID)

	var login int64
	var sealed []byte
	if err := s.db.QueryRow(`SELECT id, secret_enc FROM logins WHERE account_id = ?`, a.ID).Scan(&login, &sealed); err != nil {
		t.Fatal(err)
	}
	if len(sealed) == 0 || strings.Contains(string(sealed), mailPassword) {
		t.Error("password is not stored encrypted")
	}
	if got, err := testBox(t).Open(sealed, fmt.Sprintf("login:%d:password", login)); err != nil || string(got) != mailPassword {
		t.Errorf("stored password = %q, %v", got, err)
	}

	// Only the named fields change, and the password stays.
	b := decode[accounts.Account](t, s.call(s.alice, "PATCH", path, `{"name":"Work"}`, 200))
	want := a
	want.Name = "Work"
	if !reflect.DeepEqual(b, want) {
		t.Errorf("after PATCH: %+v, want %+v", b, want)
	}
	if list := decode[[]accounts.Account](t, s.call(s.alice, "GET", "/api/v1/accounts", "", 200)); len(list) != 1 || !reflect.DeepEqual(list[0], want) {
		t.Errorf("list = %+v", list)
	}
	if st := decode[statusResponse](t, s.call(s.bob, "GET", "/api/v1/status", "", 200)); st.Accounts != 0 || !st.HasSecretKey {
		t.Errorf("bob's status = %+v", st)
	}

	s.call(s.alice, "DELETE", path, "", 204)
	s.call(s.alice, "DELETE", path, "", 404)
}

func TestOtherUsersAccountsAreNotFound(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	a := decode[accounts.Account](t, s.call(s.alice, "POST", "/api/v1/accounts", newAccount, 201))
	path := fmt.Sprint("/api/v1/accounts/", a.ID)

	if list := decode[[]accounts.Account](t, s.call(s.bob, "GET", "/api/v1/accounts", "", 200)); len(list) != 0 {
		t.Errorf("bob sees %+v", list)
	}
	s.call(s.bob, "PATCH", path, `{"name":"mine"}`, 404)
	s.call(s.bob, "PATCH", path, `{"password":"x"}`, 404)
	s.call(s.bob, "DELETE", path, "", 404)
	// Testing must not use alice's password either.
	s.call(s.bob, "POST", "/api/v1/accounts/test", withoutPassword(a.ID, nil), 404)
	for _, id := range []string{"999", "abc", "-1"} {
		s.call(s.alice, "PATCH", "/api/v1/accounts/"+id, `{}`, 404)
	}
	if list := decode[[]accounts.Account](t, s.call(s.alice, "GET", "/api/v1/accounts", "", 200)); len(list) != 1 || !reflect.DeepEqual(list[0], a) {
		t.Errorf("alice's account changed: %+v", list)
	}
}

// withoutPassword is newAccount as a test request for a stored account, with
// some fields replaced.
func withoutPassword(id int64, change map[string]any) string {
	m := map[string]any{"password": nil, "accountId": id}
	maps.Copy(m, change)
	return changedAccount(m)
}

// changedAccount is newAccount with other fields, of itself or of its mail. Nil leaves one out.
func changedAccount(change map[string]any) string {
	m := map[string]any{}
	json.Unmarshal([]byte(newAccount), &m) //nolint:errcheck
	mail := m["mail"].(map[string]any)
	for k, v := range change {
		in := mail
		if slices.Contains([]string{"name", "color", "icon", "enabled", "readOnly", "password", "davPassword", "accountId", "dav", "mail"}, k) {
			in = m
		}
		if in[k] = v; v == nil && k != "mail" {
			delete(in, k)
		}
	}
	b, _ := json.Marshal(m)
	return string(b)
}

// davAccount returns the account of a user on the built-in calendar server, or nil.
func (s *accountServer) davAccount(who *http.Cookie) *accounts.Account {
	s.t.Helper()
	for _, a := range decode[[]accounts.Account](s.t, s.call(who, "GET", "/api/v1/accounts", "", 200)) {
		if a.DAV != nil && a.DAV.Builtin {
			return &a
		}
	}
	return nil
}

// connect logs in to that server: with a new account, or with another login of the one there is.
func (s *accountServer) connect(who *http.Cookie, username, password string, want int) {
	s.t.Helper()
	body := fmt.Sprintf(`{"dav":{"builtin":true,"username":%q},"davPassword":%q}`, username, password)
	if a := s.davAccount(who); a != nil {
		s.call(who, "PATCH", fmt.Sprint("/api/v1/accounts/", a.ID), body, want)
		return
	}
	if want == 200 {
		want = 201
	}
	s.call(who, "POST", "/api/v1/accounts", body, want)
}

func (s *accountServer) disconnect(who *http.Cookie) {
	s.t.Helper()
	s.call(who, "DELETE", fmt.Sprint("/api/v1/accounts/", s.davAccount(who).ID), "", 204)
}

func TestStoredPasswordStaysWithItsServer(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	a := decode[accounts.Account](t, s.call(s.alice, "POST", "/api/v1/accounts", newAccount, 201))
	path := fmt.Sprint("/api/v1/accounts/", a.ID)

	for field, value := range map[string]any{
		"imapHost": "evil.example", "imapPort": 1993, "imapSecurity": "none",
		"smtpHost": "evil.example", "smtpPort": 25, "smtpSecurity": "none", "username": "mallory",
	} {
		body, _ := json.Marshal(map[string]any{"mail": map[string]any{field: value}})
		s.call(s.alice, "PATCH", path, string(body), 400)
		s.call(s.alice, "POST", "/api/v1/accounts/test", withoutPassword(a.ID, map[string]any{field: value}), 400)
	}
	b := decode[accounts.Account](t, s.call(s.alice, "PATCH", path, `{"mail":{"imapHost":"new.example.test"},"password":"mail-password-2"}`, 200))
	if b.Mail.IMAPHost != "new.example.test" {
		t.Errorf("change with password: %+v", b)
	}
}

func TestAccountValidation(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	for _, change := range []map[string]any{
		{"email": "nonsense"}, {"email": "A <a@example.test>"}, {"username": ""}, {"color": "red"}, {"icon": "unicorn"}, {"icon": "Home"},
		{"imapHost": ""}, {"imapHost": "https://imap.example.test"}, {"smtpHost": "a b"},
		{"imapPort": 0}, {"smtpPort": 70000}, {"imapSecurity": "ssl"}, {"imapPort": "993"},
		{"password": ""}, {"password": "a\r\nb"}, {"username": "a\nb"},
	} {
		s.call(s.alice, "POST", "/api/v1/accounts", changedAccount(change), 400)
	}
	s.call(s.alice, "POST", "/api/v1/accounts", "nonsense", 400)
	if list := decode[[]accounts.Account](t, s.call(s.alice, "GET", "/api/v1/accounts", "", 200)); len(list) != 0 {
		t.Errorf("rejected accounts were stored: %+v", list)
	}
}

func TestAccountIcons(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	a := decode[accounts.Account](t, s.call(s.alice, "POST", "/api/v1/accounts", newAccount, 201))
	if a.Icon != accounts.NoIcon {
		t.Errorf("a new account has the icon %q", a.Icon)
	}
	path := fmt.Sprint("/api/v1/accounts/", a.ID)
	stored := func() accounts.Icon {
		return decode[[]accounts.Account](t, s.call(s.alice, "GET", "/api/v1/accounts", "", 200))[0].Icon
	}
	// Also in the database, which has a list of its own.
	for _, icon := range append(accounts.Icons, accounts.IconWork) {
		s.call(s.alice, "PATCH", path, fmt.Sprintf(`{"icon":%q}`, icon), 200)
		if got := stored(); got != icon {
			t.Errorf("%q: got %q", icon, got)
		}
	}
	s.call(s.alice, "PATCH", path, `{"icon":"unicorn"}`, 400)
	s.call(s.alice, "PATCH", path, `{"name":"Other"}`, 200) // from a page that knows no icons yet
	if got := stored(); got != accounts.IconWork {
		t.Errorf("the icon is %q now", got)
	}
	if _, err := s.db.Exec(`UPDATE accounts SET icon = 'unicorn'`); err == nil || !strings.Contains(err.Error(), "accounts_icon") {
		t.Errorf("the database accepts any name: %v", err)
	}
}

func TestAccountsWithoutOrWithOtherKey(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	a := decode[accounts.Account](t, s.call(s.alice, "POST", "/api/v1/accounts", newAccount, 201))
	path := fmt.Sprint("/api/v1/accounts/", a.ID)
	restart := func(box *secrets.Box) {
		s.opts = withMail(Options{DB: s.db, Auth: auth.New(s.db), Accounts: accounts.NewStore(s.db, box), DAVSync: s.opts.DAVSync, Frontend: fstest.MapFS{}})
		s.withCalendar(box, "")
	}
	hasPassword := func() bool {
		return decode[[]accounts.Account](t, s.call(s.alice, "GET", "/api/v1/accounts", "", 200))[0].Mail.HasPassword
	}

	otherKey := make([]byte, 32)
	otherKey[0] = 1
	other, err := secrets.New(otherKey)
	if err != nil {
		t.Fatal(err)
	}
	restart(other)
	if hasPassword() {
		t.Error("hasPassword is true although the key changed")
	}
	s.call(s.alice, "POST", "/api/v1/accounts/test", withoutPassword(a.ID, nil), 400)

	restart(nil)
	if hasPassword() {
		t.Error("hasPassword is true without a key")
	}
	if st := decode[statusResponse](t, s.call(s.alice, "GET", "/api/v1/status", "", 200)); st.HasSecretKey {
		t.Error("status claims there is a key")
	}
	s.call(s.alice, "POST", "/api/v1/accounts", newAccount, 409)
	s.call(s.alice, "PATCH", path, `{"password":"x"}`, 409)
	s.call(s.alice, "POST", "/api/v1/accounts/test", withoutPassword(a.ID, nil), 409)
	s.call(s.alice, "PATCH", path, `{"name":"still editable"}`, 200)
	s.call(s.alice, "DELETE", path, "", 204)
}

type testResult struct{ IMAP, SMTP connectionResult }

func TestConnectionTestReportsEachServer(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	l.Close() // nothing listens here now
	body := withoutPassword(0, map[string]any{
		"password": mailPassword, "imapHost": "127.0.0.1", "imapPort": l.Addr().(*net.TCPAddr).Port, "smtpHost": "nope.invalid",
	})
	got := decode[testResult](t, s.call(s.alice, "POST", "/api/v1/accounts/test", body, 200))
	if got.IMAP.OK || !strings.Contains(got.IMAP.Error.String(), "Nothing answers") || got.SMTP.OK || !strings.Contains(got.SMTP.Error.String(), "does not exist") {
		t.Errorf("got %+v", got)
	}
}

// Needs `make services-up`, see TestGreenMail in internal/mail/connect.
func TestConnectionTestGreenMail(t *testing.T) {
	if conn, err := net.DialTimeout("tcp", "localhost:3143", time.Second); err == nil {
		conn.Close()
	} else if os.Getenv("SCRINIUM_TEST_GREENMAIL") == "" {
		t.Skip("GreenMail is not running, start it with: make services-up")
	}
	s := newAccountServer(t, testBox(t))
	server := map[string]any{
		"imapHost": "localhost", "imapPort": 3143, "imapSecurity": "none",
		"smtpHost": "localhost", "smtpPort": 3025, "smtpSecurity": "none",
	}
	with := func(password string) string {
		m := map[string]any{"password": password}
		for k, v := range server {
			m[k] = v
		}
		return withoutPassword(0, m)
	}
	want := testResult{connectionResult{OK: true}, connectionResult{OK: true}}
	if got := decode[testResult](t, s.call(s.alice, "POST", "/api/v1/accounts/test", with(mailPassword), 200)); !reflect.DeepEqual(got, want) {
		t.Errorf("with password: %+v", got)
	}
	a := decode[accounts.Account](t, s.call(s.alice, "POST", "/api/v1/accounts", with(mailPassword), 201))
	if got := decode[testResult](t, s.call(s.alice, "POST", "/api/v1/accounts/test", withoutPassword(a.ID, server), 200)); !reflect.DeepEqual(got, want) {
		t.Errorf("with the stored password: %+v", got)
	}
}
