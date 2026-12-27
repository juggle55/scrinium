package server

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/webauthn"
	"github.com/juggle55/scrinium/internal/webauthn/webauthntest"
)

// Requests in tests come from here.
var testParty = webauthn.Party{ID: "example.com", Origin: "https://example.com"}

func inBody(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func (s *accountServer) confirm(who *http.Cookie) {
	s.t.Helper()
	s.call(who, "POST", "/api/v1/auth/confirm", `{"password":"correct horse battery"}`, 204)
}

// addPasskey goes through all steps.
func (s *accountServer) addPasskey(who *http.Cookie, p *webauthntest.Passkey, name string) {
	s.t.Helper()
	s.confirm(who)
	req := decode[auth.NewPasskeyRequest](s.t, s.call(who, "POST", "/api/v1/auth/passkeys/options", "", 200))
	p.Handle = req.UserHandle
	s.call(who, "POST", "/api/v1/auth/passkeys", inBody(newPasskey{name, p.Register(testParty, req.Challenge)}), 204)
}

func (s *accountServer) askPasskey() webauthn.Bytes {
	s.t.Helper()
	return decode[auth.PasskeyRequest](s.t, s.call(nil, "POST", "/api/v1/auth/passkey/options", "", 200)).Challenge
}

func TestPasskeysAPI(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	const path = "/api/v1/auth/passkeys"
	s.call(s.alice, "POST", path+"/options", "", 403)
	s.call(s.alice, "POST", "/api/v1/auth/confirm", `{"password":"wrong"}`, 400) // not 401, the login is fine
	s.call(s.alice, "POST", "/api/v1/auth/confirm/options", "", 404)
	p := webauthntest.New(t, webauthn.ES256)
	s.addPasskey(s.alice, p, "Phone")
	list := decode[passkeySettings](t, s.call(s.alice, "GET", path, "", 200))
	if len(list.Passkeys) != 1 || list.Passkeys[0].Name != "Phone" || list.Problem != nil {
		t.Fatalf("list = %+v", list)
	}
	one := fmt.Sprint(path, "/", list.Passkeys[0].ID)
	s.call(s.alice, "PATCH", one, `{"name":"My phone"}`, 204)

	rec := s.call(nil, "POST", "/api/v1/auth/passkey", inBody(p.Use(testParty, s.askPasskey())), 200)
	if got := decode[passkeyLogin](t, rec); got.User.Name != "alice" || got.Copied {
		t.Errorf("login = %+v", got)
	}
	cookie := rec.Result().Cookies()[0]
	s.call(cookie, "GET", "/api/v1/auth/me", "", 200)

	wrong := p.Use(testParty, s.askPasskey())
	wrong.Signature[9] ^= 1
	unknown := webauthntest.New(t, webauthn.ES256)
	unknown.Handle = p.Handle
	a := s.call(nil, "POST", "/api/v1/auth/passkey", inBody(wrong), 401)
	b := s.call(nil, "POST", "/api/v1/auth/passkey", inBody(unknown.Use(testParty, s.askPasskey())), 401)
	if a.Body.String() != b.Body.String() || len(a.Result().Cookies()) != 0 {
		t.Errorf("the answers differ: %s / %s", a.Body, b.Body)
	}
	for _, body := range []string{"", "{}", `{"id":"not base64!"}`} {
		if rec := do(s.h, "POST", "/api/v1/auth/passkey", body, nil); rec.Code != 400 && rec.Code != 401 {
			t.Errorf("%q: %d", body, rec.Code)
		}
	}

	// Alice's own passkey can confirm, and then delete itself.
	fresh := s.login("alice")
	s.call(fresh, "DELETE", one, "", 403)
	req := decode[auth.PasskeyRequest](t, s.call(fresh, "POST", "/api/v1/auth/confirm/options", "", 200))
	assertion := p.Use(testParty, req.Challenge)
	s.call(fresh, "POST", "/api/v1/auth/confirm", inBody(confirmation{Passkey: &assertion}), 204)
	s.call(fresh, "DELETE", one, "", 204)
	s.call(nil, "POST", "/api/v1/auth/passkey", inBody(p.Use(testParty, s.askPasskey())), 401)
}

func (s *accountServer) login(name string) *http.Cookie {
	s.t.Helper()
	return s.call(nil, "POST", "/api/v1/auth/login", strings.Replace(goodLogin, "alice", name, 1), 200).Result().Cookies()[0]
}

func TestWherePasskeysWork(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ public, host, scheme, code string }{
		{"", "mail.example.org", "https", ""},
		{"", "localhost:8080", "http", ""},
		{"", "mail.example.org", "http", "passkeyInsecure"},
		{"", "192.0.2.1", "https", "passkeyNoIp"},
		{"https://mail.example.org", "mail.example.org", "https", ""},
		{"https://mail.example.org", "mail.example.org", "http", ""}, // the browser refuses it, and the origin does not fit
		{"https://mail.example.org", "other.example.org", "https", "passkeyAddress"},
		{"http://127.0.0.1:8080", "127.0.0.1:8080", "http", "passkeyNoIp"},
	} {
		h := newTestServer(t, Options{PublicURL: c.public})
		send := func(method, path string, cookie *http.Cookie) *httptest.ResponseRecorder {
			r := httptest.NewRequest(method, path, nil)
			r.Host = c.host
			if method != "GET" {
				r.Header.Set("Origin", c.scheme+"://"+c.host)
			}
			if cookie != nil {
				r.AddCookie(cookie)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, r)
			return rec
		}
		rec := send("POST", "/api/v1/auth/passkey/options", nil)
		if (rec.Code == 200) != (c.code == "") || !strings.Contains(rec.Body.String(), c.code) {
			t.Errorf("%+v: %d %s", c, rec.Code, rec.Body)
		}
		rec = send("GET", "/api/v1/auth/passkeys", loginCookie(t, h))
		if got := decode[passkeySettings](t, rec).Problem; c.code != "passkeyInsecure" && (got == nil) != (c.code == "") {
			t.Errorf("%+v: the settings say %v", c, got)
		}
	}
}

// openPage opens the stream of events. next returns what comes, and "end".
func openPage(t *testing.T, url string, cookie *http.Cookie) (next func() string) {
	t.Helper()
	req, _ := http.NewRequest("GET", url+"/api/v1/events", nil)
	req.AddCookie(cookie)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	lines := make(chan string)
	go func() {
		defer close(lines)
		for in := bufio.NewScanner(res.Body); in.Scan(); {
			if kind, ok := strings.CutPrefix(in.Text(), "event: "); ok {
				lines <- kind
			} else if in.Text() == ": connected" {
				lines <- "connected"
			}
		}
	}()
	return func() string {
		select {
		case line, open := <-lines:
			if !open {
				return "end"
			}
			return line
		case <-time.After(3 * time.Second): // much less than between two heartbeats
			return "nothing"
		}
	}
}

func TestEndingLoginsAPI(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	srv := httptest.NewServer(s.h)
	t.Cleanup(srv.Close) // after the pages have gone
	phone, laptop := s.login("alice"), s.login("alice")
	s.call(phone, "PUT", "/api/v1/notifications/device", deviceBody(t, "https://push.test/phone"), 204)

	list := decode[[]auth.Login](t, s.call(s.alice, "GET", "/api/v1/auth/sessions", "", 200))
	if len(list) != 3 || !list[0].Current {
		t.Fatalf("logins = %+v", list)
	}
	byPhone := decode[[]auth.Login](t, s.call(phone, "GET", "/api/v1/auth/sessions", "", 200))[0]
	if byPhone.DeviceID == 0 || byPhone.DeviceName == "" {
		t.Errorf("phone = %+v", byPhone)
	}
	onPhone, onLaptop, here, atBobs := openPage(t, srv.URL, phone), openPage(t, srv.URL, laptop), openPage(t, srv.URL, s.alice), openPage(t, srv.URL, s.bob)
	for _, next := range []func() string{onPhone, onLaptop, here, atBobs} {
		if got := next(); got != "connected" {
			t.Fatal(got)
		}
	}

	path := fmt.Sprint("/api/v1/auth/sessions/", byPhone.ID)
	s.call(s.bob, "DELETE", path, "", 404)
	s.call(s.alice, "DELETE", path, "", 204)
	if got := onPhone() + " " + onPhone(); got != "session.ended end" {
		t.Errorf("the phone gets %q", got)
	}
	s.call(phone, "GET", "/api/v1/auth/me", "", 401)
	var devices int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM push_devices`).Scan(&devices); err != nil || devices != 0 {
		t.Errorf("%d devices get notifications, %v", devices, err)
	}
	if got := onLaptop() + " " + here(); got != "logins.changed logins.changed" {
		t.Errorf("the others get %q", got)
	}
	s.call(s.alice, "DELETE", path, "", 404)

	s.call(s.alice, "DELETE", "/api/v1/auth/sessions", "", 204)
	if got := onLaptop() + " " + onLaptop(); got != "session.ended end" {
		t.Errorf("the laptop gets %q", got)
	}
	s.call(s.alice, "GET", "/api/v1/auth/me", "", 200)
	s.call(s.bob, "GET", "/api/v1/auth/me", "", 200)
	here() // logins.changed

	// Another window of the same browser.
	s.call(s.alice, "POST", "/api/v1/auth/logout", "", 204)
	if got := here() + " " + here(); got != "session.ended end" {
		t.Errorf("the other window gets %q", got)
	}
	s.call(s.bob, "POST", "/api/v1/auth/confirm", `{"password":"correct horse battery"}`, 204)
}
