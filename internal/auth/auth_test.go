package auth

import (
	"context"
	"database/sql"
	"errors"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/db"
)

const testPassword = "correct horse battery"

var testIP = netip.MustParseAddr("192.0.2.1")

// clock is a settable time source.
type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }

func newTestService(t *testing.T) (*Service, *sql.DB, *clock) {
	t.Helper()
	database, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	c := &clock{t: time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)}
	s := New(database, testBox(t))
	s.now, s.limiter.now = c.now, c.now
	if err := addUser(context.Background(), s, "Alice", testPassword); err != nil {
		t.Fatal(err)
	}
	return s, database, c
}

func mustLogin(t *testing.T, s *Service) string {
	t.Helper()
	session, err := s.Login(context.Background(), "alice", testPassword, Client{IP: testIP, UserAgent: "test agent"})
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	return session.Token
}

func TestPasswordHash(t *testing.T) {
	hash := hashPassword(testPassword)
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=65536,t=3,p=4$") {
		t.Errorf("hash %q does not have the expected parameters", hash)
	}
	if hashPassword(testPassword) == hash {
		t.Error("two hashes of one password are equal, want a random salt")
	}
	if ok, err := verifyPassword(hash, testPassword); err != nil || !ok {
		t.Errorf("right password: ok = %v, err = %v", ok, err)
	}
	if ok, err := verifyPassword(hash, "wrong"); err != nil || ok {
		t.Errorf("wrong password: ok = %v, err = %v", ok, err)
	}
}

// A hash from the reference implementation with other parameters: they must
// be read from the string, or raising them later would lock everyone out.
func TestVerifyReadsParametersFromHash(t *testing.T) {
	const hash = "$argon2id$v=19$m=65536,t=2,p=1$c29tZXNhbHQ$CTFhFdXPJO1aFaMaO6Mm5c8y7cJHAph8ArZWb2GRPPc"
	if ok, err := verifyPassword(hash, "password"); err != nil || !ok {
		t.Errorf("ok = %v, err = %v", ok, err)
	}
	for _, bad := range []string{"", "plain", "$argon2i$v=19$m=1,t=1,p=1$YQ$YQ", "$argon2id$v=19$m=8,t=0,p=1$YQ$YQ", "$argon2id$v=19$m=8,t=1,p=1$YQ$"} {
		if ok, err := verifyPassword(bad, "x"); ok || err == nil {
			t.Errorf("verifyPassword(%q) = %v, %v, want an error", bad, ok, err)
		}
	}
}

func TestAddUserRejectsBadInput(t *testing.T) {
	s, _, _ := newTestService(t)
	ctx := context.Background()
	if err := addUser(ctx, s, "ALICE", testPassword); !errors.Is(err, ErrUserExists) {
		t.Errorf("same name in other case: %v, want ErrUserExists", err)
	}
	if err := addUser(ctx, s, "bob", "short"); err == nil {
		t.Error("short password accepted")
	}
	if err := addUser(ctx, s, "b b", testPassword); err == nil {
		t.Error("name with a space accepted")
	}
}

func TestLogin(t *testing.T) {
	s, database, _ := newTestService(t)
	ctx := context.Background()

	session, err := s.Login(ctx, "alice", testPassword, Client{IP: testIP, UserAgent: "test agent"})
	token, user := session.Token, session.User
	if err != nil {
		t.Fatal(err)
	}
	if user.Name != "Alice" {
		t.Errorf("user = %+v, want Alice", user)
	}
	got, refreshed, err := s.Authenticate(ctx, token)
	if err != nil || got != user || refreshed {
		t.Errorf("Authenticate = %+v, %v, %v", got, refreshed, err)
	}

	var stored int
	if err := database.QueryRow(`SELECT COUNT(*) FROM sessions WHERE token_hash = ? OR CAST(token_hash AS TEXT) = ?`, token, token).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != 0 {
		t.Error("the session token itself is stored in the database")
	}

	for _, c := range [][2]string{{"alice", "wrong password"}, {"nobody", testPassword}, {"", ""}, {"alice", strings.Repeat("x", 5000)}} {
		if _, err := s.Login(ctx, c[0], c[1], Client{IP: testIP}); err != ErrInvalidLogin {
			t.Errorf("login as %q: %v, want ErrInvalidLogin", c[0], err)
		}
	}
	if _, _, err := s.Authenticate(ctx, "made up"); !errors.Is(err, ErrNoSession) {
		t.Errorf("unknown token: %v, want ErrNoSession", err)
	}
}

func TestSessionExpiry(t *testing.T) {
	s, database, c := newTestService(t)
	ctx := context.Background()
	token := mustLogin(t, s)

	c.advance(59 * time.Minute)
	if _, refreshed, err := s.Authenticate(ctx, token); err != nil || refreshed {
		t.Fatalf("within the hour: refreshed = %v, err = %v", refreshed, err)
	}
	c.advance(2 * time.Minute)
	if _, refreshed, err := s.Authenticate(ctx, token); err != nil || !refreshed {
		t.Fatalf("after an hour: refreshed = %v, err = %v", refreshed, err)
	}
	// Past the original expiry, but within the extended one.
	c.advance(SessionLifetime - time.Minute)
	if _, _, err := s.Authenticate(ctx, token); err != nil {
		t.Fatalf("sliding expiry: %v", err)
	}
	c.advance(SessionLifetime)
	if _, _, err := s.Authenticate(ctx, token); !errors.Is(err, ErrNoSession) {
		t.Fatalf("expired session: %v, want ErrNoSession", err)
	}

	fresh := mustLogin(t, s)
	if err := s.Cleanup(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := database.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("%d sessions after cleanup, want only the fresh one", n)
	}
	if _, _, err := s.Authenticate(ctx, fresh); err != nil {
		t.Errorf("fresh session after cleanup: %v", err)
	}
}

func TestLogoutEndsOnlyThatSession(t *testing.T) {
	s, _, _ := newTestService(t)
	ctx := context.Background()
	first, second := mustLogin(t, s), mustLogin(t, s)
	if err := s.Logout(ctx, first); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Authenticate(ctx, first); !errors.Is(err, ErrNoSession) {
		t.Errorf("after logout: %v, want ErrNoSession", err)
	}
	if _, _, err := s.Authenticate(ctx, second); err != nil {
		t.Errorf("other session: %v", err)
	}
}

func TestSetPasswordEndsSessions(t *testing.T) {
	s, _, _ := newTestService(t)
	ctx := context.Background()
	token := mustLogin(t, s)
	if err := s.SetPassword(ctx, "alice", "another long password"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Authenticate(ctx, token); !errors.Is(err, ErrNoSession) {
		t.Errorf("old session: %v, want ErrNoSession", err)
	}
	if _, err := s.Login(ctx, "alice", testPassword, Client{IP: testIP}); err != ErrInvalidLogin {
		t.Errorf("old password: %v, want ErrInvalidLogin", err)
	}
	if _, err := s.Login(ctx, "alice", "another long password", Client{IP: testIP}); err != nil {
		t.Errorf("new password: %v", err)
	}
	if err := s.SetPassword(ctx, "nobody", testPassword); !errors.Is(err, ErrUserNotFound) {
		t.Errorf("unknown user: %v, want ErrUserNotFound", err)
	}
}

func TestLoginIsRateLimited(t *testing.T) {
	s, _, c := newTestService(t)
	ctx := context.Background()
	for range freeFailures {
		if _, err := s.Login(ctx, "alice", "wrong password", Client{IP: testIP}); err != ErrInvalidLogin {
			t.Fatalf("got %v, want ErrInvalidLogin", err)
		}
	}
	var limited *RateLimitedError
	if _, err := s.Login(ctx, "alice", testPassword, Client{IP: testIP}); !errors.As(err, &limited) {
		t.Fatalf("got %v, want RateLimitedError even for the right password", err)
	}
	c.advance(limited.RetryAfter)
	mustLogin(t, s)
}

// addUser is Create without what most tests do not need.
func addUser(ctx context.Context, s *Service, name, password string) error {
	_, _, err := s.Create(ctx, NewUser{Name: name, Password: password})
	return err
}
