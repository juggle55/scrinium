package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/auth/authtest"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/db/dbtest"
)

const goodLogin = `{"name":"alice","password":"correct horse battery"}`

// newTestServer returns the full handler with one user, alice.
func newTestServer(t *testing.T, opts Options) http.Handler {
	t.Helper()
	database, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	dbtest.CheckAtEnd(t, database)
	opts.DB, opts.Auth = database, auth.New(database, nil)
	if opts.Accounts == nil {
		opts.Accounts = accounts.NewStore(database, testBox(t))
	}
	opts.Frontend = fstest.MapFS{"index.html": {Data: []byte("<html>app</html>")}}
	authtest.AddUser(t, database, "alice")
	return New(withMail(opts))
}

// do sends a request the way our own frontend would.
func do(h http.Handler, method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Origin", "https://"+req.Host)
	req.Header.Set("Accept-Encoding", "gzip, deflate, br, zstd") // like a browser
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	// Nearly all tests of the API come by here, with what the routes really answer. See compressed.go.
	if strings.HasPrefix(path, "/api/") && rec.Header().Get("Content-Encoding") != "" {
		panic(method + " " + path + ": the API must not compress its answers")
	}
	return rec
}

func loginCookie(t *testing.T, h http.Handler) *http.Cookie {
	t.Helper()
	rec := do(h, "POST", "/api/v1/auth/login", goodLogin, nil)
	if rec.Code != 200 {
		t.Fatalf("login: %d %s", rec.Code, rec.Body)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 2 || cookies[1].Name != strings.Replace(cookies[0].Name, "session", "browser", 1) || cookies[1].MaxAge <= cookies[0].MaxAge || !cookies[1].HttpOnly || strings.HasPrefix(cookies[0].Name, "__Host-") != cookies[0].Secure {
		t.Fatalf("cookies = %v", cookies)
	}
	return cookies[0]
}

func TestLoginLogout(t *testing.T) {
	t.Parallel()
	h := newTestServer(t, Options{})

	cookie := loginCookie(t, h)
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" || cookie.MaxAge != 30*24*3600 {
		t.Errorf("cookie attributes: %+v", cookie)
	}
	rec := do(h, "GET", "/api/v1/auth/me", "", cookie)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"name":"alice"`) {
		t.Errorf("me: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "GET", "/api/v1/status", "", cookie); rec.Code != 200 {
		t.Errorf("status: %d", rec.Code)
	}

	rec = do(h, "POST", "/api/v1/auth/logout", "", cookie)
	if rec.Code != 204 {
		t.Errorf("logout: %d %s", rec.Code, rec.Body)
	}
	if c := rec.Result().Cookies(); len(c) != 1 || c[0].MaxAge >= 0 {
		t.Errorf("logout does not delete the cookie: %v", c)
	}
	if rec := do(h, "GET", "/api/v1/auth/me", "", cookie); rec.Code != 401 {
		t.Errorf("old cookie after logout: %d, want 401", rec.Code)
	}
}

func TestInsecureCookies(t *testing.T) {
	t.Parallel()
	h := newTestServer(t, Options{InsecureCookies: true})
	cookie := loginCookie(t, h)
	if cookie.Secure {
		t.Error("cookie is Secure despite InsecureCookies")
	}
	if rec := do(h, "GET", "/api/v1/auth/me", "", cookie); rec.Code != 200 {
		t.Errorf("me = %d", rec.Code)
	}
}

func TestEverythingButLoginNeedsASession(t *testing.T) {
	t.Parallel()
	h := newTestServer(t, Options{})
	for _, route := range []string{
		"GET /api/v1/status", "GET /api/v1/auth/me", "GET /api/v1/accounts", "POST /api/v1/accounts",
		"POST /api/v1/accounts/test", "PATCH /api/v1/accounts/1", "DELETE /api/v1/accounts/1", "POST /api/v1/auth/logout",
		"GET /api/v1/auth/login", "GET /api/v1/nope", "GET /api/", "POST /api/v1/status",
	} {
		method, path, _ := strings.Cut(route, " ")
		for _, cookie := range []*http.Cookie{nil, {Name: "__Host-" + sessionCookie, Value: "forged"}} {
			rec := do(h, method, path, "", cookie)
			if rec.Code != 401 || rec.Header().Get("Content-Type") != "application/json" {
				t.Errorf("%s with cookie %v: %d %s, want 401 as JSON", route, cookie, rec.Code, rec.Header().Get("Content-Type"))
			}
		}
	}
	for _, path := range []string{"/healthz", "/", "/inbox/1"} {
		if rec := do(h, "GET", path, "", nil); rec.Code != 200 {
			t.Errorf("GET %s: %d, want it to stay public", path, rec.Code)
		}
	}
}

func TestFailedLogins(t *testing.T) {
	t.Parallel()
	h := newTestServer(t, Options{})
	wrong := do(h, "POST", "/api/v1/auth/login", `{"name":"alice","password":"wrong"}`, nil)
	unknown := do(h, "POST", "/api/v1/auth/login", `{"name":"nobody","password":"wrong"}`, nil)
	if wrong.Code != 401 || unknown.Code != 401 || wrong.Body.String() != unknown.Body.String() {
		t.Errorf("answers differ: %d %s / %d %s", wrong.Code, wrong.Body, unknown.Code, unknown.Body)
	}
	if len(wrong.Result().Cookies()) != 0 {
		t.Error("failed login sets a cookie")
	}
	for _, body := range []string{"", "nonsense", `{"name":"` + strings.Repeat("x", 20<<10) + `"}`} {
		if rec := do(h, "POST", "/api/v1/auth/login", body, nil); rec.Code != 400 {
			t.Errorf("bad body: %d, want 400", rec.Code)
		}
	}

	for range 3 { // all from the same address, so five failures in total
		do(h, "POST", "/api/v1/auth/login", `{"name":"alice","password":"wrong"}`, nil)
	}
	rec := do(h, "POST", "/api/v1/auth/login", goodLogin, nil)
	if rec.Code != 429 || rec.Header().Get("Retry-After") != "1" || !strings.Contains(rec.Body.String(), `"retryAfterSeconds":1`) {
		t.Errorf("after five failures: %d, Retry-After %q, %s", rec.Code, rec.Header().Get("Retry-After"), rec.Body)
	}
}

func TestCSRF(t *testing.T) {
	t.Parallel()
	h := newTestServer(t, Options{})
	tests := []struct {
		name, host, origin, referer string
		want                        int
	}{
		{"same origin", "mail.example", "https://mail.example", "", 200},
		{"same origin with port", "localhost:8080", "http://localhost:8080", "", 200},
		{"default port spelled out", "mail.example:443", "https://mail.example", "", 200},
		{"referer only", "mail.example", "", "https://mail.example/inbox", 200},
		{"neither header", "mail.example", "", "", 403},
		{"other site", "mail.example", "https://evil.example", "", 403},
		{"other site, matching referer", "mail.example", "https://evil.example", "https://mail.example/", 403},
		{"other port", "localhost:8080", "http://localhost:9999", "", 403},
		{"subdomain", "mail.example", "https://x.mail.example", "", 403},
		{"opaque origin", "mail.example", "null", "https://mail.example/", 403},
		{"other referer", "mail.example", "", "https://evil.example/mail.example", 403},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(goodLogin))
			req.Host = tt.host
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			if tt.referer != "" {
				req.Header.Set("Referer", tt.referer)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d (%s)", rec.Code, tt.want, rec.Body)
			}
		})
	}
}

func TestClientIP(t *testing.T) {
	t.Parallel()
	trusted := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	tests := []struct {
		name, remote string
		forwarded    []string
		trusted      []netip.Prefix
		want         string
	}{
		{"no proxy", "192.0.2.1:5000", nil, nil, "192.0.2.1"},
		{"header without trusted proxies", "10.0.0.1:5000", []string{"203.0.113.9"}, nil, "10.0.0.1"},
		{"header from an untrusted peer", "192.0.2.1:5000", []string{"203.0.113.9"}, trusted, "192.0.2.1"},
		{"trusted proxy", "10.0.0.1:5000", []string{"203.0.113.9"}, trusted, "203.0.113.9"},
		{"client made up an entry", "10.0.0.1:5000", []string{"1.2.3.4, 203.0.113.9"}, trusted, "203.0.113.9"},
		{"two proxies, two headers", "10.0.0.1:5000", []string{"1.2.3.4, 203.0.113.9", "10.0.0.2"}, trusted, "203.0.113.9"},
		{"trusted proxy without header", "10.0.0.1:5000", nil, trusted, "10.0.0.1"},
		{"garbage", "10.0.0.1:5000", []string{"203.0.113.9, unknown"}, trusted, "10.0.0.1"},
		{"IPv4-mapped peer", "[::ffff:10.0.0.1]:5000", []string{"2001:db8::1"}, trusted, "2001:db8::1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			r.RemoteAddr = tt.remote
			r.Header["X-Forwarded-For"] = tt.forwarded
			s := &server{opts: Options{TrustedProxies: tt.trusted}}
			if got := s.clientIP(r).String(); got != tt.want {
				t.Errorf("clientIP = %s, want %s", got, tt.want)
			}
		})
	}
}
