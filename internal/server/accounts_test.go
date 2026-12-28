package server

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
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
	newAccount   = `{"email":"alice@example.test","color":"#AA3300","username":"alice","password":"` + mailPassword + `",
		"imapHost":"IMAP.example.test ","imapPort":993,"imapSecurity":"tls",
		"smtpHost":"smtp.example.test","smtpPort":587,"smtpSecurity":"starttls"}`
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
	s.h = New(s.opts)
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
	if a.DisplayName != "alice@example.test" || a.IMAPHost != "imap.example.test" || a.Color != "#aa3300" || !a.HasPassword || !a.Enabled {
		t.Errorf("created %+v", a)
	}
	path := fmt.Sprint("/api/v1/accounts/", a.ID)

	var sealed []byte
	if err := s.db.QueryRow(`SELECT secret_enc FROM accounts WHERE id = ?`, a.ID).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	if len(sealed) == 0 || strings.Contains(string(sealed), mailPassword) {
		t.Error("password is not stored encrypted")
	}
	if got, err := testBox(t).Open(sealed, fmt.Sprintf("account:%d:secret", a.ID)); err != nil || string(got) != mailPassword {
		t.Errorf("stored password = %q, %v", got, err)
	}

	// Only the named fields change, and the password stays.
	b := decode[accounts.Account](t, s.call(s.alice, "PATCH", path, `{"displayName":"Work"}`, 200))
	want := a
	want.DisplayName = "Work"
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
	s.call(s.bob, "PATCH", path, `{"displayName":"mine"}`, 404)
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
	m := map[string]any{}
	json.Unmarshal([]byte(newAccount), &m) //nolint:errcheck
	delete(m, "password")
	m["accountId"] = id
	for k, v := range change {
		m[k] = v
	}
	b, _ := json.Marshal(m)
	return string(b)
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
		body, _ := json.Marshal(map[string]any{field: value})
		s.call(s.alice, "PATCH", path, string(body), 400)
		s.call(s.alice, "POST", "/api/v1/accounts/test", withoutPassword(a.ID, map[string]any{field: value}), 400)
	}
	b := decode[accounts.Account](t, s.call(s.alice, "PATCH", path, `{"imapHost":"new.example.test","password":"mail-password-2"}`, 200))
	if b.IMAPHost != "new.example.test" {
		t.Errorf("change with password: %+v", b)
	}
}

func TestAccountValidation(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	for _, change := range []map[string]any{
		{"email": "nonsense"}, {"email": "A <a@example.test>"}, {"username": ""}, {"color": "red"},
		{"imapHost": ""}, {"imapHost": "https://imap.example.test"}, {"smtpHost": "a b"},
		{"imapPort": 0}, {"smtpPort": 70000}, {"imapSecurity": "ssl"}, {"imapPort": "993"},
		{"password": ""}, {"password": "a\r\nb"}, {"username": "a\nb"},
	} {
		m := map[string]any{}
		json.Unmarshal([]byte(newAccount), &m) //nolint:errcheck
		for k, v := range change {
			m[k] = v
		}
		body, _ := json.Marshal(m)
		s.call(s.alice, "POST", "/api/v1/accounts", string(body), 400)
	}
	s.call(s.alice, "POST", "/api/v1/accounts", "nonsense", 400)
	if list := decode[[]accounts.Account](t, s.call(s.alice, "GET", "/api/v1/accounts", "", 200)); len(list) != 0 {
		t.Errorf("rejected accounts were stored: %+v", list)
	}
}

func TestAccountsWithoutOrWithOtherKey(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	a := decode[accounts.Account](t, s.call(s.alice, "POST", "/api/v1/accounts", newAccount, 201))
	path := fmt.Sprint("/api/v1/accounts/", a.ID)
	restart := func(box *secrets.Box) {
		s.h = New(withMail(Options{DB: s.db, Auth: auth.New(s.db), Accounts: accounts.NewStore(s.db, box), Frontend: fstest.MapFS{}}))
	}
	hasPassword := func() bool {
		return decode[[]accounts.Account](t, s.call(s.alice, "GET", "/api/v1/accounts", "", 200))[0].HasPassword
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
	s.call(s.alice, "PATCH", path, `{"displayName":"still editable"}`, 200)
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
