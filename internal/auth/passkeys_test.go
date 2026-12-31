package auth

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/webauthn"
	"github.com/juggle55/scrinium/internal/webauthn/webauthntest"
)

var testParty = webauthn.Party{ID: "mail.example.org", Origin: "https://mail.example.org"}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// add makes a passkey for a user.
func add(t *testing.T, s *Service, userID int64, party webauthn.Party, a webauthn.Algorithm) *webauthntest.Passkey {
	t.Helper()
	p := webauthntest.New(t, a)
	req, err := s.AskNewPasskey(t.Context(), userID, party)
	must(t, err)
	p.Handle = req.UserHandle
	must(t, s.AddPasskey(t.Context(), userID, "Key", p.Register(party, req.Challenge)))
	return p
}

func from(ip string) Client { return Client{IP: netip.MustParseAddr(ip), UserAgent: "test agent"} }

func use(t *testing.T, s *Service, p *webauthntest.Passkey, change ...func(*webauthntest.Answer)) (Session, bool, error) {
	t.Helper()
	return s.LoginPasskey(t.Context(), p.Use(testParty, s.AskPasskey(testParty, testIP).Challenge, change...), from("192.0.2.1"))
}

// newPasskeyService has alice (1) and bob (2).
func newPasskeyService(t *testing.T) (*Service, *sql.DB, *clock) {
	t.Helper()
	s, database, c := newTestService(t)
	must(t, addUser(t.Context(), s, "bob", testPassword))
	s.challenges.now = c.now
	return s, database, c
}

func TestPasskeyLogin(t *testing.T) {
	s, _, c := newPasskeyService(t)
	for _, a := range webauthn.Algorithms {
		p := add(t, s, 1, testParty, a)
		c.advance(time.Minute)
		session, copied, err := use(t, s, p)
		must(t, err)
		user, _, err := s.Authenticate(t.Context(), session.Token)
		if err != nil || user.Name != "Alice" || copied {
			t.Errorf("algorithm %d: %+v %v %v", a, user, copied, err)
		}
		must(t, s.NeedConfirmed(t.Context(), 1, session.ID))
	}
	list, err := s.Passkeys(t.Context(), 1, testParty)
	must(t, err)
	if len(list) != 3 || list[0].LastUsedAt <= list[0].CreatedAt || list[0].Elsewhere || list[0].Copied {
		t.Errorf("list = %+v", list)
	}
	if logins, err := s.Logins(t.Context(), 1, 0); err != nil || len(logins) != 3 || logins[0].Method != ByPasskey || logins[0].UserAgent != "test agent" {
		t.Errorf("logins = %+v, %v", logins, err)
	}
	// The handle says nothing about the user, and stays the same.
	one, err := s.AskNewPasskey(t.Context(), 1, testParty)
	must(t, err)
	two, err := s.AskNewPasskey(t.Context(), 1, testParty)
	must(t, err)
	bob, err := s.AskNewPasskey(t.Context(), 2, testParty)
	must(t, err)
	if len(one.UserHandle) != 32 || !bytes.Equal(one.UserHandle, two.UserHandle) || bytes.Equal(one.UserHandle, bob.UserHandle) || len(one.Existing) != 3 || len(bob.Existing) != 0 {
		t.Errorf("requests = %+v %+v", one, bob)
	}
}

// Whatever does not fit, nobody is logged in, and the answer is the same.
func TestRefusedPasskeyLogins(t *testing.T) {
	s, database, c := newPasskeyService(t)
	alice, bob := add(t, s, 1, testParty, webauthn.ES256), add(t, s, 2, testParty, webauthn.ES256)
	other := webauthn.Party{ID: "old.example.org", Origin: "https://old.example.org"}
	moved := add(t, s, 1, other, webauthn.ES256)
	unknown := webauthntest.New(t, webauthn.ES256)
	unknown.Handle = alice.Handle
	ask := func() []byte { return s.AskPasskey(testParty, testIP).Challenge }

	var log bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	for name, attempt := range map[string]func() webauthn.Assertion{
		"unknown passkey": func() webauthn.Assertion { return unknown.Use(testParty, ask()) },
		"type": func() webauthn.Assertion {
			return alice.Use(testParty, ask(), func(a *webauthntest.Answer) { a.Client["type"] = "webauthn.create" })
		},
		"origin": func() webauthn.Assertion {
			return alice.Use(testParty, ask(), func(a *webauthntest.Answer) { a.Client["origin"] = other.Origin })
		},
		"domain": func() webauthn.Assertion {
			return alice.Use(testParty, ask(), func(a *webauthntest.Answer) { a.RPID = other.ID })
		},
		"crossOrigin": func() webauthn.Assertion {
			return alice.Use(testParty, ask(), func(a *webauthntest.Answer) { a.Client["crossOrigin"] = true })
		},
		"not present": func() webauthn.Assertion {
			return alice.Use(testParty, ask(), func(a *webauthntest.Answer) { a.Flags &^= 1 })
		},
		"not verified": func() webauthn.Assertion {
			return alice.Use(testParty, ask(), func(a *webauthntest.Answer) { a.Flags &^= 4 })
		},
		"too short": func() webauthn.Assertion {
			return alice.Use(testParty, ask(), func(a *webauthntest.Answer) { a.Cut = 20 })
		},
		"nothing at all": func() webauthn.Assertion { return webauthn.Assertion{} },
		"signature": func() webauthn.Assertion {
			a := alice.Use(testParty, ask())
			a.Signature[8] ^= 1
			return a
		},
		"key of bob": func() webauthn.Assertion {
			a := bob.Use(testParty, ask())
			a.ID, a.UserHandle = alice.ID, alice.Handle
			return a
		},
		"name of bob": func() webauthn.Assertion {
			a := alice.Use(testParty, ask())
			a.UserHandle = bob.Handle
			return a
		},
		"without a user": func() webauthn.Assertion {
			a := alice.Use(testParty, ask())
			a.UserHandle = nil
			return a
		},
		"another address":     func() webauthn.Assertion { return moved.Use(testParty, ask()) },
		"challenge of nobody": func() webauthn.Assertion { return alice.Use(testParty, make([]byte, 32)) },
		"old challenge": func() webauthn.Assertion {
			raw := ask()
			c.advance(challengeTime)
			return alice.Use(testParty, raw)
		},
		"used challenge": func() webauthn.Assertion {
			a := alice.Use(testParty, ask())
			if _, _, err := s.LoginPasskey(t.Context(), a, from("198.51.100.1")); err != nil {
				t.Fatal(err)
			}
			return a
		},
		"challenge for adding": func() webauthn.Assertion {
			req, err := s.AskNewPasskey(t.Context(), 1, testParty)
			must(t, err)
			return alice.Use(testParty, req.Challenge)
		},
		"challenge for confirming": func() webauthn.Assertion {
			req, err := s.AskConfirmation(t.Context(), 1, testParty)
			must(t, err)
			return alice.Use(testParty, req.Challenge)
		},
	} {
		a := attempt()
		var before, after int
		must(t, database.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&before))
		s.limiter = newLimiter() // which is another test
		session, _, err := s.LoginPasskey(t.Context(), a, from("192.0.2.1"))
		must(t, database.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&after))
		if err != ErrPasskey || session.Token != "" || before != after {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, secret := range [][]byte{alice.ID, alice.Handle, bob.ID} {
		for _, text := range []string{fmt.Sprintf("%x", secret), fmt.Sprint(secret), string(secret)} {
			if strings.Contains(log.String(), text) {
				t.Error("the log has an id or a handle")
			}
		}
	}
	if !strings.Contains(log.String(), "wrong signature") {
		t.Errorf("the log does not say why: %s", log.String())
	}
}

func TestAddingPasskeys(t *testing.T) {
	s, database, c := newPasskeyService(t)
	ctx := t.Context()
	ask := func(userID int64) []byte {
		req, err := s.AskNewPasskey(ctx, userID, testParty)
		must(t, err)
		return req.Challenge
	}
	alice := add(t, s, 1, testParty, webauthn.ES256)
	p := webauthntest.New(t, webauthn.ES256)
	used := ask(1)
	must(t, s.AddPasskey(ctx, 1, "x", p.Register(testParty, used)))
	old := ask(1)
	c.advance(challengeTime)
	for name, err := range map[string]error{
		"used":           s.AddPasskey(ctx, 1, "x", webauthntest.New(t, webauthn.ES256).Register(testParty, used)),
		"old":            s.AddPasskey(ctx, 1, "x", webauthntest.New(t, webauthn.ES256).Register(testParty, old)),
		"of bob":         s.AddPasskey(ctx, 1, "x", webauthntest.New(t, webauthn.ES256).Register(testParty, ask(2))),
		"for a login":    s.AddPasskey(ctx, 1, "x", webauthntest.New(t, webauthn.ES256).Register(testParty, s.AskPasskey(testParty, testIP).Challenge)),
		"alice's by bob": s.AddPasskey(ctx, 2, "x", alice.Register(testParty, ask(2))),
		"twice":          s.AddPasskey(ctx, 1, "x", alice.Register(testParty, ask(1))),
		"not verified": s.AddPasskey(ctx, 1, "x", webauthntest.New(t, webauthn.ES256).Register(testParty, ask(1), func(a *webauthntest.Answer) {
			a.Flags &^= 4
		})),
	} {
		if err != ErrPasskey {
			t.Errorf("%s: %v", name, err)
		}
	}
	var wrong *invalid.Error
	for _, name := range []string{"", " \n", strings.Repeat("x", 61)} {
		if err := s.AddPasskey(ctx, 1, name, webauthn.Registration{}); !errors.As(err, &wrong) {
			t.Errorf("name %q: %v", name, err)
		}
	}
	for range maxPasskeys - 2 {
		add(t, s, 1, testParty, webauthn.ES256)
	}
	if err := s.AddPasskey(ctx, 1, "x", webauthntest.New(t, webauthn.ES256).Register(testParty, ask(1))); !errors.As(err, &wrong) {
		t.Errorf("one too many: %v", err)
	}
	add(t, s, 2, testParty, webauthn.ES256)

	list, err := s.Passkeys(ctx, 1, testParty)
	must(t, err)
	if err := s.DeletePasskey(ctx, 2, list[0].ID); err != ErrNoPasskey {
		t.Errorf("bob deletes: %v", err)
	}
	must(t, s.RenamePasskey(ctx, 1, list[0].ID, " My\nphone "))
	must(t, s.DeletePasskey(ctx, 1, list[1].ID))
	if _, _, err := use(t, s, p); err != ErrPasskey {
		t.Errorf("a deleted one: %v", err)
	}
	// With another address, all are listed, but none works.
	list, err = s.Passkeys(ctx, 1, webauthn.Party{ID: "new.example.org"})
	must(t, err)
	if len(list) != maxPasskeys-1 || !list[0].Elsewhere || list[0].Name != "My phone" {
		t.Errorf("list = %+v", list[0])
	}

	// A new password ends the logins, but not the passkeys.
	session, _, err := use(t, s, alice)
	must(t, err)
	must(t, s.SetPassword(ctx, "alice", "another long password"))
	if _, _, err := s.Authenticate(ctx, session.Token); err != ErrNoSession {
		t.Errorf("still logged in: %v", err)
	}
	if _, _, err := use(t, s, alice); err != nil {
		t.Errorf("after a new password: %v", err)
	}
	var keys int
	must(t, database.QueryRow(`SELECT COUNT(*) FROM passkeys WHERE user_id = 1`).Scan(&keys))
	if keys != maxPasskeys-1 {
		t.Errorf("%d passkeys", keys)
	}
}

func TestCopiedPasskey(t *testing.T) {
	s, _, _ := newPasskeyService(t)
	p := add(t, s, 1, testParty, webauthn.ES256)
	for _, step := range []struct {
		counter      uint32
		copied, ever bool
	}{{5, false, false}, {6, false, false}, {4, true, true}, {5, true, true}, {6, true, true}, {7, false, true}} {
		p.Counter = step.counter
		_, copied, err := use(t, s, p)
		must(t, err) // the key is proven anyway
		list, err := s.Passkeys(t.Context(), 1, testParty)
		must(t, err)
		if copied != step.copied || list[0].Copied != step.ever {
			t.Errorf("counter %d: copied %v, listed %v", step.counter, copied, list[0].Copied)
		}
	}
}

func TestPasskeyLimiter(t *testing.T) {
	s, _, _ := newPasskeyService(t)
	p := add(t, s, 1, testParty, webauthn.ES256)
	for range 20 { // successes do not count
		_, _, err := use(t, s, p)
		must(t, err)
	}
	for range freeFailures {
		if _, _, err := use(t, s, p, func(a *webauthntest.Answer) { a.Flags = 1 }); err != ErrPasskey {
			t.Fatal(err)
		}
	}
	var limited *RateLimitedError
	if _, _, err := use(t, s, p); !errors.As(err, &limited) {
		t.Errorf("after five failures: %v", err)
	}
	if _, err := s.Login(t.Context(), "alice", testPassword, from("192.0.2.1")); !errors.As(err, &limited) {
		t.Errorf("a password from the same address: %v", err)
	}
	// The name is not blocked.
	if _, err := s.Login(t.Context(), "alice", testPassword, from("198.51.100.7")); err != nil {
		t.Errorf("from another address: %v", err)
	}
}

func TestConfirming(t *testing.T) {
	s, _, c := newPasskeyService(t)
	ctx := t.Context()
	alice, bob := add(t, s, 1, testParty, webauthn.ES256), add(t, s, 2, testParty, webauthn.ES256)
	session, err := s.Login(ctx, "alice", testPassword, from("192.0.2.1"))
	must(t, err)
	need := func(want error) {
		t.Helper()
		if err := s.NeedConfirmed(ctx, 1, session.ID); err != want {
			t.Errorf("confirmed: %v, want %v", err, want)
		}
	}
	need(ErrConfirm)
	if err := s.ConfirmPassword(ctx, 1, session.ID, "wrong password", "", testIP); err != ErrInvalidLogin {
		t.Errorf("wrong password: %v", err)
	}
	need(ErrConfirm)
	must(t, s.ConfirmPassword(ctx, 1, session.ID, testPassword, "", testIP))
	need(nil)
	c.advance(confirmTime + time.Second)
	need(ErrConfirm)

	ask := func(userID int64) []byte {
		req, err := s.AskConfirmation(ctx, userID, testParty)
		must(t, err)
		return req.Challenge
	}
	for name, a := range map[string]webauthn.Assertion{
		"bob's passkey":         bob.Use(testParty, ask(1)),
		"bob's challenge":       alice.Use(testParty, ask(2)),
		"challenge for a login": alice.Use(testParty, s.AskPasskey(testParty, testIP).Challenge),
	} {
		if err := s.ConfirmPasskey(ctx, 1, session.ID, a); err != ErrPasskey {
			t.Errorf("%s: %v", name, err)
		}
	}
	need(ErrConfirm)
	a := alice.Use(testParty, ask(1))
	a.UserHandle = nil // allowed if the device was told which passkeys count
	must(t, s.ConfirmPasskey(ctx, 1, session.ID, a))
	need(nil)
	if _, err := s.AskConfirmation(ctx, 1, webauthn.Party{ID: "other.example.org"}); err != ErrNoPasskey {
		t.Errorf("without a passkey: %v", err)
	}
	for range 10 {
		err = s.ConfirmPassword(ctx, 1, session.ID, "wrong password", "", testIP)
	}
	var limited *RateLimitedError
	if !errors.As(err, &limited) {
		t.Errorf("guessing the password in an open window: %v", err)
	}
}

func TestChallenges(t *testing.T) {
	c := newChallenges()
	first := c.give(forLogin, 0, testParty, "ip:first")
	mine := c.give(forLogin, 0, testParty, "ip:me")
	for range maxTicketsEach + 5 {
		c.give(forLogin, 0, testParty, "ip:first")
	}
	if _, ok := c.take(forLogin, 0, first); ok {
		t.Error("one address has more than its share")
	}
	if len(c.open) != maxTicketsEach+1 {
		t.Errorf("%d are open", len(c.open))
	}
	// At the same time, only one gets it.
	var wg sync.WaitGroup
	won := make(chan bool, 50)
	for range cap(won) {
		wg.Go(func() {
			if _, ok := c.take(forLogin, 0, mine); ok {
				won <- true
			}
		})
	}
	wg.Wait()
	if len(won) != 1 {
		t.Errorf("used %d times", len(won))
	}

	clear(c.open)
	oldest := c.give(forLogin, 0, testParty, "ip:a")
	for i := range maxTickets {
		c.open[fmt.Sprint(i)] = ticket[challenge]{owner: fmt.Sprint(i), expires: time.Now().Add(time.Hour), number: uint64(1_000_000 + i)}
	}
	delete(c.open, "0")
	c.give(forLogin, 0, testParty, "ip:b")
	if _, ok := c.open[string(oldest)]; ok || len(c.open) != maxTickets {
		t.Errorf("%d challenges, the oldest is there: %v", len(c.open), ok)
	}
	c.now = func() time.Time { return time.Now().Add(2 * time.Hour) }
	c.give(forLogin, 0, testParty, "ip:b")
	if len(c.open) != 1 {
		t.Errorf("%d are left after their time", len(c.open))
	}
}

func TestKnownBrowsers(t *testing.T) {
	s, _, c := newPasskeyService(t)
	login := func(name, browser string) Session {
		t.Helper()
		session, err := s.Login(context.Background(), name, testPassword, Client{IP: testIP, Browser: browser})
		must(t, err)
		return session
	}
	first := login("alice", "")
	if !first.New || first.Browser == "" {
		t.Errorf("first login = %+v", first)
	}
	if again := login("alice", first.Browser); again.New || again.Browser != first.Browser {
		t.Errorf("again = %+v", again)
	}
	// Bob uses it, too. For him it is new, and alice stays known.
	if bob := login("bob", first.Browser); !bob.New || bob.Browser != first.Browser {
		t.Errorf("bob = %+v", bob)
	}
	if made := login("alice", "made-up"); !made.New || made.Browser == "made-up" {
		t.Errorf("a token from elsewhere = %+v", made)
	}
	c.advance(BrowserLifetime + time.Hour)
	must(t, s.Cleanup(t.Context()))
	if late := login("alice", first.Browser); !late.New {
		t.Error("known after more than a year")
	}
	must(t, s.SetPassword(t.Context(), "bob", testPassword))
	if after := login("bob", first.Browser); !after.New {
		t.Error("known after a new password")
	}
}

func TestEndingLogins(t *testing.T) {
	s, _, _ := newPasskeyService(t)
	ctx := t.Context()
	var ids []int64
	for range 3 {
		session, err := s.Login(ctx, "alice", testPassword, from("192.0.2.1"))
		must(t, err)
		ids = append(ids, session.ID)
	}
	bob, err := s.Login(ctx, "bob", testPassword, from("192.0.2.1"))
	must(t, err)
	if err := s.EndLogin(ctx, 1, bob.ID); err != ErrNoLogin {
		t.Errorf("alice ends bob's: %v", err)
	}
	list, err := s.Logins(ctx, 1, ids[1])
	if err != nil || len(list) != 3 || list[0].ID != ids[1] || !list[0].Current || list[1].Current {
		t.Errorf("list = %+v, %v", list, err)
	}
	must(t, s.EndLogin(ctx, 1, ids[0]))
	ended, err := s.EndOthers(ctx, 1, ids[1])
	if err != nil || len(ended) != 1 || ended[0] != ids[2] {
		t.Errorf("ended %v, %v", ended, err)
	}
	if _, _, err := s.Authenticate(ctx, bob.Token); err != nil {
		t.Errorf("bob: %v", err)
	}
}
