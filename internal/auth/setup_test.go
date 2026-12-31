package auth

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/invalid"
)

// newInstallation has no user yet.
func newInstallation(t *testing.T) (s *Service, database *sql.DB, c *clock, code string) {
	t.Helper()
	database, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	must(t, err)
	t.Cleanup(func() { database.Close() })
	c = &clock{t: time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)}
	s = New(database, nil)
	s.now, s.limiter.now = c.now, c.now
	code, err = s.OpenSetup(t.Context())
	must(t, err)
	return s, database, c, code
}

func (s *Service) needs(t *testing.T) bool {
	t.Helper()
	needed, err := s.NeedsSetup(t.Context())
	must(t, err)
	return needed
}

func TestSetup(t *testing.T) {
	s, database, _, code := newInstallation(t)
	if !regexp.MustCompile(`^[2-9A-HJ-NP-Z]{4}-[2-9A-HJ-NP-Z]{4}-[2-9A-HJ-NP-Z]{4}$`).MatchString(code) {
		t.Fatalf("code = %q", code)
	}
	me := Client{IP: testIP}
	if !s.needs(t) {
		t.Error("nobody is there, and it does not say so")
	}
	for _, wrong := range []string{"", "-", "2222-2222-2222", code[:13], code + "2"} {
		if _, err := s.Setup(t.Context(), wrong, "me", testPassword, Client{IP: addr(len(wrong))}); !errors.Is(err, ErrSetupCode) {
			t.Errorf("%q: %v", wrong, err)
		}
	}
	// With the right code, a mistake in the rest can be corrected.
	var refused *invalid.Error
	for _, bad := range [][2]string{{"", testPassword}, {"a b", testPassword}, {"me", "short"}} {
		if _, err := s.Setup(t.Context(), code, bad[0], bad[1], me); !errors.As(err, &refused) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if n := count(t, database, `SELECT COUNT(*) FROM users`); n != 0 {
		t.Fatalf("%d users", n)
	}
	// As people type it.
	session, err := s.Setup(t.Context(), " "+strings.ToLower(strings.ReplaceAll(code, "-", " "))+"\n", "me", testPassword, me)
	must(t, err)
	if user, _, err := s.Authenticate(t.Context(), session.Token); err != nil || user.Name != "me" || !user.Admin {
		t.Errorf("logged in as %+v, %v", user, err)
	}
	must(t, s.NeedConfirmed(t.Context(), session.User.ID, session.ID)) // for a passkey right after
	if s.needs(t) {
		t.Error("it is not over")
	}
	if _, err := s.Setup(t.Context(), code, "other", testPassword, me); !errors.Is(err, ErrNoSetup) {
		t.Errorf("a second time: %v", err)
	}
	if code, err := s.OpenSetup(t.Context()); code != "" || err != nil {
		t.Errorf("after a restart: %q, %v", code, err)
	}
	if _, err := login(s, "me", testPassword); err != nil {
		t.Error(err)
	}
}

func TestNoSetup(t *testing.T) {
	s, _, _ := newTestService(t)
	if code, err := s.OpenSetup(t.Context()); code != "" || err != nil || s.needs(t) {
		t.Errorf("there is a user, but also the code %q, %v", code, err)
	}
	if _, err := s.Setup(t.Context(), "", "me", testPassword, Client{IP: testIP}); !errors.Is(err, ErrNoSetup) {
		t.Error(err)
	}
}

// TestSetupAfterTheCommandLine creates a user in another process, while the page is open.
func TestSetupAfterTheCommandLine(t *testing.T) {
	s, database, _, code := newInstallation(t)
	must(t, addUser(t.Context(), New(database, nil), "alice", testPassword))
	if _, err := s.Setup(t.Context(), code, "me", testPassword, Client{IP: testIP}); !errors.Is(err, ErrNoSetup) || s.needs(t) {
		t.Errorf("%v", err)
	}
}

func TestSetupTwiceAtOnce(t *testing.T) {
	s, database, _, code := newInstallation(t)
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Go(func() {
			if i == 0 { // the command line
				errs[i] = addUser(context.Background(), New(database, nil), "x0", testPassword)
				return
			}
			_, errs[i] = s.Setup(context.Background(), code, "x"+string(rune('0'+i)), testPassword, Client{IP: addr(i)})
		})
	}
	wg.Wait()
	worked := 0
	for i, err := range errs[1:] {
		if err == nil {
			worked++
		} else if !errors.Is(err, ErrNoSetup) {
			t.Errorf("%d: %v", i+1, err)
		}
	}
	// The command line can always add someone, but the browser only the first one.
	users, admins := count(t, database, `SELECT COUNT(*) FROM users`), count(t, database, `SELECT COUNT(*) FROM users WHERE admin`)
	if errs[0] != nil || worked > 1 || users != worked+1 || admins != 1 {
		t.Errorf("%d worked in the browser, %d users, %d administrators, %v", worked, users, admins, errs[0])
	}
}

func TestSetupIsLimited(t *testing.T) {
	s, _, c, code := newInstallation(t)
	var limited *RateLimitedError
	for i := range freeFailures + 1 {
		_, err := s.Setup(t.Context(), "wrong", "me", testPassword, Client{IP: testIP})
		if i < freeFailures && !errors.Is(err, ErrSetupCode) || i == freeFailures && !errors.As(err, &limited) {
			t.Errorf("attempt %d: %v", i, err)
		}
	}
	if _, err := s.Setup(t.Context(), code, "me", testPassword, Client{IP: testIP}); !errors.As(err, &limited) {
		t.Errorf("the right one at once: %v", err)
	}
	c.t = c.t.Add(limited.RetryAfter)
	if _, err := s.Setup(t.Context(), code, "me", testPassword, Client{IP: testIP}); err != nil {
		t.Errorf("after waiting: %v", err)
	}
}
