package server

import (
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/juggle55/scrinium/internal/auth"
)

// TestSetup creates the first user in the browser.
func TestSetup(t *testing.T) {
	s := newAccountServer(t, testBox(t))
	hasCode(t, s.call(nil, "GET", "/api/v1/auth/me", "", 401), "notLoggedIn")
	hasCode(t, s.call(nil, "POST", "/api/v1/setup", `{"code":"x","name":"me","password":"correct horse battery"}`, 404), "setupOver")

	if _, err := s.db.Exec(`DELETE FROM users`); err != nil {
		t.Fatal(err)
	}
	log, before := &logBuffer{}, slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(before) })
	s.opts.Auth = auth.New(s.db, nil)
	code, err := s.opts.Auth.OpenSetup(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	s.h = newServer(s.opts).handler()
	body := func(code, name, password string) string {
		return fmt.Sprintf(`{"code":%q,"name":%q,"password":%q}`, code, name, password)
	}
	const password = "correct horse battery"
	hasCode(t, s.call(nil, "GET", "/api/v1/auth/me", "", 401), "setupNeeded")
	hasCode(t, s.call(s.alice, "GET", "/api/v1/accounts", "", 401), "setupNeeded") // a cookie from before
	hasCode(t, s.call(nil, "POST", "/api/v1/setup", body("2222-2222-2222", "me", password), 403), "wrongSetupCode")
	hasCode(t, s.call(nil, "POST", "/api/v1/setup", body(code, "me", "short"), 400), "passwordTooShort")
	rec := s.call(nil, "POST", "/api/v1/setup", body(code, " me ", password), 200)
	if user := decode[auth.User](t, rec); user.Name != "me" || !user.Admin {
		t.Errorf("%+v", user)
	}
	cookie := rec.Result().Cookies()[0]
	s.call(cookie, "GET", "/api/v1/admin/users", "", 200)
	hasCode(t, s.call(nil, "GET", "/api/v1/auth/me", "", 401), "notLoggedIn")
	hasCode(t, s.call(nil, "POST", "/api/v1/setup", body(code, "other", password), 404), "setupOver")
	for _, secret := range []string{code, password, "2222-2222"} {
		if strings.Contains(log.String(), secret) {
			t.Errorf("%q is in the log of the requests", secret)
		}
	}
}
