package auth

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/backup"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/webauthn"
)

func count(t *testing.T, database *sql.DB, query string, args ...any) (n int) {
	t.Helper()
	must(t, database.QueryRow(query, args...).Scan(&n))
	return n
}

// entry finds a user in the list.
func entry(t *testing.T, s *Service, id int64) UserEntry {
	t.Helper()
	list, err := s.Users(t.Context())
	must(t, err)
	i := slices.IndexFunc(list, func(u UserEntry) bool { return u.ID == id })
	if i < 0 {
		t.Fatalf("no user %d in %+v", id, list)
	}
	return list[i]
}

func login(s *Service, name, password string) (Session, error) {
	return s.Login(context.Background(), name, password, Client{IP: testIP})
}

func TestFirstUserIsAnAdministrator(t *testing.T) {
	s, _, _ := newPasskeyService(t)
	id, invitation, err := s.Create(t.Context(), NewUser{Name: "carol", Password: testPassword, Admin: true, By: 1})
	if err != nil || invitation != nil {
		t.Fatalf("invitation %v, %v", invitation, err)
	}
	for id, want := range map[int64]bool{1: true, 2: false, id: true} {
		if got := entry(t, s, id).Admin; got != want {
			t.Errorf("user %d is an administrator: %v", id, got)
		}
	}
	session, err := login(s, "carol", testPassword)
	must(t, err)
	if user, _, err := s.Authenticate(t.Context(), session.Token); err != nil || !user.Admin || !session.User.Admin {
		t.Errorf("carol = %+v, %+v, %v", session.User, user, err)
	}
	// From one request to the next.
	must(t, s.SetAdmin(t.Context(), id, false))
	if user, _, err := s.Authenticate(t.Context(), session.Token); err != nil || user.Admin {
		t.Errorf("after taking it back: %+v, %v", user, err)
	}
}

func TestCreatingUsersRejectsBadInput(t *testing.T) {
	s, database, _ := newPasskeyService(t)
	for want, n := range map[string]NewUser{
		"user name":      {Name: "b b", Password: testPassword},
		"at least 12":    {Name: "carol", Password: "short"},
		"longer than":    {Name: "carol", Password: strings.Repeat("x", maxPasswordBytes+1)},
		"already exists": {Name: "BOB", Password: testPassword},
	} {
		if _, _, err := s.Create(t.Context(), n); err == nil || !strings.Contains(strings.ToLower(err.Error()), want) {
			t.Errorf("%q: %v", want, err)
		}
	}
	if _, _, err := s.Create(t.Context(), NewUser{Name: "bob"}); err != ErrUserExists {
		t.Errorf("inviting someone who exists as a new user: %v", err)
	}
	if n := count(t, database, `SELECT COUNT(*) FROM users`) + count(t, database, `SELECT COUNT(*) FROM user_invitations`); n != 2 {
		t.Errorf("%d users and invitations", n)
	}
}

// Only those who can log in count: an administrator who is locked, or has not used
// their invitation, cannot help anyone.
func TestLastAdministrator(t *testing.T) {
	s, database, _ := newPasskeyService(t)
	ctx := t.Context()
	refused := func(when string) {
		t.Helper()
		if !entry(t, s, 1).LastAdmin {
			t.Errorf("%s: the list does not say so", when)
		}
		_, lock := s.Lock(ctx, 1)
		_, del := s.Delete(ctx, 1)
		_, _, reset := s.ResetPassword(ctx, 1, Reset{})
		for what, err := range map[string]error{"demote": s.SetAdmin(ctx, 1, false), "lock": lock, "delete": del, "take the password": reset} {
			if err != ErrLastAdmin {
				t.Errorf("%s: %s: %v", when, what, err)
			}
		}
	}
	token := mustLogin(t, s)
	refused("bob is none")
	must(t, s.SetAdmin(ctx, 2, true))
	if entry(t, s, 1).LastAdmin || entry(t, s, 2).LastAdmin {
		t.Error("there are two")
	}
	_, err := s.Lock(ctx, 2)
	must(t, err)
	refused("bob is locked")
	must(t, s.Unlock(ctx, 2))
	_, _, err = s.ResetPassword(ctx, 2, Reset{})
	must(t, err)
	refused("bob is only invited")
	if _, _, err := s.Authenticate(ctx, token); err != nil {
		t.Errorf("alice was logged out: %v", err)
	}
	// Nobody needs bob, whatever he is.
	must(t, s.SetAdmin(ctx, 2, false))
	must(t, s.SetPassword(ctx, "alice", testPassword))

	must(t, s.SetPassword(ctx, "bob", testPassword))
	must(t, s.SetAdmin(ctx, 2, true))
	_, err = s.Delete(ctx, 1)
	must(t, err)
	if n := count(t, database, `SELECT COUNT(*) FROM users`); n != 1 || !entry(t, s, 2).LastAdmin {
		t.Errorf("%d users, bob = %+v", n, entry(t, s, 2))
	}
}

// Two at once, each of them against the other one. Two services with a connection
// of their own are the server and the command line.
func TestLastAdministratorWithTwoRequests(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	var services [2]*Service
	for i := range services {
		database, err := db.Open(t.Context(), path)
		must(t, err)
		t.Cleanup(func() { database.Close() })
		services[i] = New(database, nil)
	}
	ctx := t.Context()
	change := map[string]func(s *Service, id int64) error{
		"demote":            func(s *Service, id int64) error { return s.SetAdmin(ctx, id, false) },
		"lock":              func(s *Service, id int64) error { _, err := s.Lock(ctx, id); return err },
		"delete":            func(s *Service, id int64) error { _, err := s.Delete(ctx, id); return err },
		"take the password": func(s *Service, id int64) error { _, _, err := s.ResetPassword(ctx, id, Reset{}); return err },
	}
	round := 0
	for first, f := range change {
		for second, g := range change {
			for _, other := range services { // the same process, or another one
				var ids [2]int64
				for i := range ids {
					// Not with a real password, which takes long. The name is new each time.
					must(t, services[0].db.QueryRow(`INSERT INTO users (id, name, password_hash, admin) VALUES (?, ?, 'x', 1) RETURNING id`,
						1000+round, fmt.Sprint("user", round)).Scan(&ids[i]))
					round++
				}
				_, err := services[0].db.Exec(`UPDATE users SET admin = 0 WHERE id NOT IN (?, ?)`, ids[0], ids[1])
				must(t, err)
				var errs [2]error
				start := make(chan struct{})
				var wg sync.WaitGroup
				wg.Go(func() { <-start; errs[0] = f(services[0], ids[0]) })
				wg.Go(func() { <-start; errs[1] = g(other, ids[1]) })
				close(start)
				wg.Wait()
				if (errs[0] == nil) == (errs[1] == nil) || errs[0] != nil && errs[0] != ErrLastAdmin || errs[1] != nil && errs[1] != ErrLastAdmin {
					t.Errorf("%s and %s: %v and %v, want exactly one to be refused", first, second, errs[0], errs[1])
				}
				if n := count(t, services[0].db, `SELECT COUNT(*) FROM working_admins`); n != 1 {
					t.Errorf("%s and %s: %d administrators are left", first, second, n)
				}
			}
		}
	}
}

func TestLockedUser(t *testing.T) {
	s, database, c := newPasskeyService(t)
	ctx := t.Context()
	key := add(t, s, 2, testParty, webauthn.ES256)
	session, err := login(s, "bob", testPassword)
	must(t, err)
	addDevice(t, database, 2, session.ID)
	ended, err := s.Lock(ctx, 2)
	if err != nil || !slices.Equal(ended, []int64{session.ID}) {
		t.Errorf("ended %v, %v, want %d", ended, err, session.ID)
	}
	if _, _, err := s.Authenticate(ctx, session.Token); err != ErrNoSession {
		t.Errorf("the session: %v", err)
	}
	if n := count(t, database, `SELECT COUNT(*) FROM push_devices`); n != 0 {
		t.Errorf("%d devices get notifications", n)
	}
	if u := entry(t, s, 2); !u.Locked || u.LastSeenAt != "" {
		t.Errorf("bob = %+v", u)
	}

	// Who does not prove to be bob learns nothing.
	if _, err := login(s, "bob", "wrong password"); err != ErrInvalidLogin {
		t.Errorf("wrong password: %v", err)
	}
	if _, _, err := s.LoginPasskey(ctx, add(t, s, 1, testParty, webauthn.ES256).Use(testParty, []byte("made up")), from("192.0.2.7")); err != ErrPasskey {
		t.Errorf("wrong passkey: %v", err)
	}
	// Who does is not slowed down for it.
	for range 2 * freeFailures {
		if _, err := login(s, "bob", testPassword); err != ErrLocked {
			t.Fatalf("right password: %v", err)
		}
		if _, _, err := use(t, s, key); err != ErrLocked {
			t.Fatalf("passkey: %v", err)
		}
	}
	if n := count(t, database, `SELECT COUNT(*) FROM sessions`); n != 0 {
		t.Errorf("%d sessions", n)
	}
	// A session that exists for whatever reason does not count.
	_, err = database.Exec(`INSERT INTO sessions (token_hash, user_id, created_at, last_seen_at, expires_at) VALUES (?, 2, ?, ?, ?)`,
		hashToken("t"), db.At(c.now()), db.At(c.now()), db.At(c.now().Add(time.Hour)))
	must(t, err)
	if _, _, err := s.Authenticate(ctx, "t"); err != ErrNoSession {
		t.Errorf("another session: %v", err)
	}

	must(t, s.Unlock(ctx, 2))
	_, err = login(s, "bob", testPassword)
	must(t, err)
	_, _, err = use(t, s, key)
	must(t, err)
}

// A locked user, one without a password and one who does not exist have to look the
// same. All of them check one password, which is what takes the time.
func TestNobodyLooksDifferent(t *testing.T) {
	s, _, _ := newPasskeyService(t)
	_, err := s.Lock(t.Context(), 2)
	must(t, err)
	_, _, err = s.Create(t.Context(), NewUser{Name: "carol"})
	must(t, err)
	for i, name := range []string{"alice", "bob", "carol", "nobody"} {
		ip := from(fmt.Sprint("192.0.2.", 10+i)).IP
		// While both slots are taken, nobody gets an answer.
		s.hashing <- struct{}{}
		s.hashing <- struct{}{}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := s.Login(ctx, name, "wrong password", Client{IP: ip}); !errors.Is(err, context.Canceled) {
			t.Errorf("%s: %v without checking a password", name, err)
		}
		<-s.hashing
		<-s.hashing
		for _, password := range []string{"wrong password", ""} {
			if _, err := s.Login(t.Context(), name, password, Client{IP: ip}); err != ErrInvalidLogin {
				t.Errorf("%s: %v", name, err)
			}
		}
	}
}

func TestInvitations(t *testing.T) {
	s, database, c := newPasskeyService(t)
	ctx := t.Context()
	const chosen = "a password of my own"
	id, invitation, err := s.Create(ctx, NewUser{Name: "carol", By: 1})
	must(t, err)
	if n := count(t, database, `SELECT COUNT(*) FROM user_invitations WHERE instr(CAST(token_hash AS TEXT), ?) OR token_hash = CAST(? AS BLOB)`, invitation.Token, invitation.Token); n != 0 || len(invitation.Token) < 40 {
		t.Error("the token itself is stored, or it is short")
	}
	if n := count(t, database, `SELECT COUNT(*) FROM user_invitations WHERE user_id = ? AND created_by = 1`, id); n != 1 {
		t.Error("nobody knows who has made it")
	}
	if got := invitation.Link("https://mail.example.org"); got != "https://mail.example.org/invite#"+invitation.Token {
		t.Errorf("link = %s", got)
	}
	if u := entry(t, s, id); u.InvitedUntil != invitation.ExpiresAt || u.Admin {
		t.Errorf("carol = %+v", u)
	}

	accept := func(token, password string) (Session, error) {
		session, _, err := s.AcceptInvitation(ctx, token, password, Client{IP: testIP})
		return session, err
	}
	again, err := s.Invite(ctx, id, 1)
	must(t, err)
	if _, err := accept(invitation.Token, chosen); err != ErrInvitation {
		t.Errorf("a replaced one: %v", err)
	}
	if user, err := s.Invited(ctx, again.Token, testIP); err != nil || user.Name != "carol" {
		t.Errorf("invited is %+v, %v", user, err)
	}
	// A password that is too short is no reason to end it, or to slow anyone down.
	for range 2 * freeFailures {
		if _, err := accept(again.Token, "short"); err == nil || !strings.Contains(err.Error(), "12") {
			t.Fatalf("short password: %v", err)
		}
	}
	_, err = s.Lock(ctx, id)
	must(t, err)
	if _, err := accept(again.Token, chosen); err != ErrLocked {
		t.Errorf("while locked: %v", err)
	}
	must(t, s.Unlock(ctx, id))
	session, err := accept(again.Token, chosen)
	must(t, err)
	if user, _, err := s.Authenticate(ctx, session.Token); err != nil || user.ID != id {
		t.Errorf("logged in as %+v, %v", user, err)
	}
	must(t, s.NeedConfirmed(ctx, id, session.ID)) // for a passkey, right after
	if _, err := accept(again.Token, chosen); err != ErrInvitation {
		t.Errorf("twice: %v", err)
	}
	if u := entry(t, s, id); u.InvitedUntil != "" || u.LastSeenAt == "" {
		t.Errorf("carol = %+v", u)
	}
	if n := count(t, database, `SELECT COUNT(*) FROM user_invitations WHERE used_at <> ''`); n != 1 {
		t.Error("nobody knows when it was used")
	}
	_, err = login(s, "carol", chosen)
	must(t, err)

	// Seven days, and not a moment longer.
	late, err := s.Invite(ctx, id, 0)
	must(t, err)
	c.advance(InvitationTime - time.Millisecond)
	_, err = s.Invited(ctx, late.Token, testIP)
	must(t, err)
	c.advance(time.Millisecond)
	if _, err := accept(late.Token, chosen); err != ErrInvitation {
		t.Errorf("after seven days: %v", err)
	}
	if u := entry(t, s, id); u.InvitedUntil != "" {
		t.Errorf("carol = %+v", u)
	}

	// A password that someone sets counts more than a link from before.
	open, err := s.Invite(ctx, id, 1)
	must(t, err)
	must(t, s.SetPassword(ctx, "carol", testPassword))
	if _, err := accept(open.Token, chosen); err != ErrInvitation {
		t.Errorf("after a new password: %v", err)
	}
	open, err = s.Invite(ctx, id, 1)
	must(t, err)
	_, err = s.Delete(ctx, id)
	must(t, err)
	if _, err := accept(open.Token, chosen); err != ErrInvitation {
		t.Errorf("after deleting the user: %v", err)
	}
	if _, err := s.Invite(ctx, id, 1); err != ErrUserNotFound {
		t.Errorf("inviting nobody: %v", err)
	}
}

func TestInvitationOfSomeoneWithLogins(t *testing.T) {
	s, _, _ := newPasskeyService(t)
	ctx := t.Context()
	old, err := login(s, "bob", testPassword)
	must(t, err)
	invitation, err := s.Invite(ctx, 2, 1)
	must(t, err)
	if _, _, err := s.Authenticate(ctx, old.Token); err != nil {
		t.Errorf("the invitation alone has ended the session: %v", err)
	}
	_, err = login(s, "bob", testPassword)
	must(t, err)
	session, ended, err := s.AcceptInvitation(ctx, invitation.Token, "another long password", Client{IP: testIP, Browser: old.Browser})
	if err != nil || len(ended) != 2 || !session.New {
		t.Errorf("ended %v, new %v, %v", ended, session.New, err)
	}
	if _, _, err := s.Authenticate(ctx, old.Token); err != ErrNoSession {
		t.Errorf("the session from before: %v", err)
	}
	if _, err := login(s, "bob", testPassword); err != ErrInvalidLogin {
		t.Errorf("the old password: %v", err)
	}
}

// Two windows with the same link: one of them wins.
func TestInvitationUsedTwiceAtOnce(t *testing.T) {
	s, database, _ := newPasskeyService(t)
	invitation, err := s.Invite(t.Context(), 2, 1)
	must(t, err)
	var errs [2]error
	var wg sync.WaitGroup
	for i := range errs {
		wg.Go(func() {
			_, _, errs[i] = s.AcceptInvitation(t.Context(), invitation.Token, testPassword, from(fmt.Sprint("192.0.2.", i)))
		})
	}
	wg.Wait()
	if !(errs[0] == nil && errs[1] == ErrInvitation || errs[1] == nil && errs[0] == ErrInvitation) {
		t.Errorf("%v and %v", errs[0], errs[1])
	}
	if n := count(t, database, `SELECT COUNT(*) FROM sessions`); n != 1 {
		t.Errorf("%d sessions", n)
	}
}

func TestGuessingInvitationsIsSlow(t *testing.T) {
	s, _, c := newPasskeyService(t)
	invitation, err := s.Invite(t.Context(), 2, 1)
	must(t, err)
	for i := range freeFailures {
		if i%2 == 0 {
			_, err = s.Invited(t.Context(), "wrong", testIP)
		} else {
			_, _, err = s.AcceptInvitation(t.Context(), "wrong", testPassword, Client{IP: testIP})
		}
		if err != ErrInvitation {
			t.Fatalf("got %v", err)
		}
	}
	var limited *RateLimitedError
	if _, err := s.Invited(t.Context(), invitation.Token, testIP); !errors.As(err, &limited) {
		t.Errorf("got %v, want to wait even with the right one", err)
	}
	// It is the limit of the login, for this address and nobody else.
	if _, err := login(s, "alice", testPassword); !errors.As(err, &limited) {
		t.Errorf("login from there: %v", err)
	}
	if _, err := s.Login(t.Context(), "alice", testPassword, from("198.51.100.1")); err != nil {
		t.Errorf("login from elsewhere: %v", err)
	}
	c.advance(limited.RetryAfter)
	_, err = s.Invited(t.Context(), invitation.Token, testIP)
	must(t, err)
}

func TestResetPassword(t *testing.T) {
	s, database, _ := newPasskeyService(t)
	ctx := t.Context()
	key := add(t, s, 2, testParty, webauthn.ES256)
	session, err := login(s, "bob", testPassword)
	must(t, err)
	addDevice(t, database, 2, session.ID)
	alice := mustLogin(t, s)

	ended, invitation, err := s.ResetPassword(ctx, 2, Reset{Password: "another long password"})
	if err != nil || invitation != nil || !slices.Equal(ended, []int64{session.ID}) {
		t.Fatalf("ended %v, invitation %v, %v", ended, invitation, err)
	}
	if n := count(t, database, `SELECT COUNT(*) FROM push_devices`) + count(t, database, `SELECT COUNT(*) FROM browsers WHERE user_id = 2`); n != 0 {
		t.Errorf("%d devices and browsers are left", n)
	}
	_, err = login(s, "bob", "another long password")
	must(t, err)
	_, _, err = use(t, s, key)
	must(t, err)

	// With an invitation, nothing works until it is used, and no passkey after a
	// device was lost.
	ended, invitation, err = s.ResetPassword(ctx, 2, Reset{RemovePasskeys: true, By: 1})
	if err != nil || invitation == nil || len(ended) != 2 {
		t.Fatalf("ended %v, invitation %v, %v", ended, invitation, err)
	}
	if _, err := login(s, "bob", "another long password"); err != ErrInvalidLogin {
		t.Errorf("old password: %v", err)
	}
	if _, err := s.Login(ctx, "bob", "", from("192.0.2.9")); err != ErrInvalidLogin {
		t.Errorf("no password: %v", err)
	}
	if _, _, err := use(t, s, key); err != ErrPasskey {
		t.Errorf("passkey: %v", err)
	}
	_, _, err = s.AcceptInvitation(ctx, invitation.Token, testPassword, Client{IP: testIP})
	must(t, err)
	if _, _, err := s.Authenticate(ctx, alice); err != nil {
		t.Errorf("alice was logged out: %v", err)
	}
	if _, _, err := s.ResetPassword(ctx, 99, Reset{Password: testPassword}); err != ErrUserNotFound {
		t.Errorf("nobody: %v", err)
	}
}

func TestChangePassword(t *testing.T) {
	s, database, _ := newPasskeyService(t)
	ctx := t.Context()
	const next = "another long password"
	here, err := login(s, "bob", testPassword)
	must(t, err)
	there, err := login(s, "bob", testPassword)
	must(t, err)
	addDevice(t, database, 2, here.ID)
	addDevice(t, database, 2, there.ID)
	invitation, err := s.Invite(ctx, 2, 1)
	must(t, err)

	change := func(old, password string) ([]int64, error) {
		return s.ChangePassword(ctx, 2, here.ID, old, password, testIP, here.Browser)
	}
	if _, err := change("wrong password", next); err != ErrInvalidLogin {
		t.Errorf("wrong password: %v", err)
	}
	if _, err := change(testPassword, "short"); err == nil {
		t.Error("short password accepted")
	}
	if n := count(t, database, `SELECT COUNT(*) FROM sessions`); n != 2 {
		t.Errorf("%d sessions, although nothing has changed", n)
	}
	ended, err := change(testPassword, next)
	if err != nil || !slices.Equal(ended, []int64{there.ID}) {
		t.Fatalf("ended %v, %v", ended, err)
	}
	if _, _, err := s.Authenticate(ctx, here.Token); err != nil {
		t.Errorf("the current session: %v", err)
	}
	if _, _, err := s.Authenticate(ctx, there.Token); err != ErrNoSession {
		t.Errorf("the other session: %v", err)
	}
	if n := count(t, database, `SELECT COUNT(*) FROM push_devices WHERE session_id = ?`, here.ID); n != 1 || count(t, database, `SELECT COUNT(*) FROM push_devices`) != 1 {
		t.Error("notifications are wrong")
	}
	if _, err := s.Invited(ctx, invitation.Token, testIP); err != ErrInvitation {
		t.Errorf("an open invitation: %v", err)
	}
	// This browser is still known, the other one is not.
	for browser, isNew := range map[string]bool{here.Browser: false, there.Browser: true} {
		if session, err := s.Login(ctx, "bob", next, Client{IP: testIP, Browser: browser}); err != nil || session.New != isNew {
			t.Errorf("new %v, %v, want %v", session.New, err, isNew)
		}
	}
	must(t, s.Logout(ctx, here.Token))
	if _, err := change(next, testPassword); err != ErrNoSession {
		t.Errorf("without a session: %v", err)
	}

	var limited *RateLimitedError
	for range freeFailures {
		_, err = change("wrong password", testPassword)
	}
	if _, err = change(next, testPassword); !errors.As(err, &limited) {
		t.Errorf("guessing the old one: %v", err)
	}
}

// addDevice turns on notifications.
func addDevice(t *testing.T, database *sql.DB, userID, sessionID int64) {
	t.Helper()
	_, err := database.Exec(`INSERT INTO push_devices (user_id, session_id, endpoint_hash, subscription_enc, contact, name, language, created_at)
		VALUES (?, ?, CAST(? AS BLOB), x'', '', 'Phone', 'en', 1767225600000)`, userID, sessionID, fmt.Sprint(sessionID))
	must(t, err)
}

// ofEveryone are tables that belong to no user.
var ofEveryone = []string{"schema_migrations", "settings", "push_key"}

// everything is one row of every table, for the user ?1.
var everything = []string{
	`INSERT INTO sessions (id, token_hash, user_id, created_at, last_seen_at, expires_at) VALUES (?1, randomblob(32), ?1, 1767225600000, 1767225600000, 1767225600000)`,
	`INSERT INTO passkeys (user_id, credential_id, public_key, algorithm, rp_id, name, created_at) VALUES (?1, randomblob(16), x'', -7, '', 'Key', 1767225600000)`,
	`INSERT INTO browsers (user_id, token_hash, last_login) VALUES (?1, x'00', 1767225600000)`,
	`INSERT INTO second_factors (user_id, key_enc, last_step, created_at) VALUES (?1, x'00', 1, 1767225600000)`,
	`INSERT INTO recovery_codes (user_id, code_hash) VALUES (?1, x'00')`,
	`INSERT INTO pgp_keys (user_id, fingerprint, public_key, key_enc, created_at) VALUES (?1, 'A', x'00', x'00', 1767225600000)`,
	`INSERT INTO pgp_others (user_id, address, fingerprint, public_key, source, added_at) VALUES (?1, 'friend@example.test', 'B', x'00', 'file', 1767225600000)`,
	`INSERT INTO user_invitations (user_id, token_hash, created_at, expires_at) VALUES (?1, randomblob(32), 1767225600000, 1767225600000)`,
	`INSERT INTO push_devices (user_id, session_id, endpoint_hash, subscription_enc, contact, name, language, created_at) VALUES (?1, ?1, randomblob(32), x'', '', '', '', 1767225600000)`,
	`INSERT INTO shown_reminders (user_id, mark, at, again_at, expires_at) VALUES (?1, x'00', NULL, NULL, 1767225600000)`,
	`INSERT INTO image_senders (user_id, address) VALUES (?1, 'news@example.test')`,
	`INSERT INTO templates (user_id, name, subject, body, updated_at) VALUES (?1, 'Thanks', '', '', 1767225600000)`,
	`INSERT INTO tags (user_id, keyword, name, color) VALUES (?1, 'tax', 'Tax', '')`,
	`INSERT INTO unsubscribed (user_id, list, way, at) VALUES (?1, 'from:news@example.test', 'mail', 1767225600000)`,

	// The account has its sender by a trigger.
	`INSERT INTO accounts (id, user_id, name, color) VALUES (?1, ?1, 'me@example.test', ''); INSERT INTO logins (id, account_id, username) VALUES (?1, ?1, ''); INSERT INTO mail_settings (account_id, login_id, email, imap_host, smtp_host) VALUES (?1, ?1, 'me@example.test', '', '')`,
	`INSERT INTO account_pictures (account_id, version, png) VALUES (?1, 'v', x'')`,
	`INSERT INTO addresses (account_id, addr, name, written, last_at) VALUES (?1, 'friend@example.test', '', 0, 1767225600000)`,
	`INSERT INTO mailboxes (id, account_id, name, role) VALUES (?1, ?1, 'INBOX', 'inbox')`,
	`INSERT INTO messages (mailbox_id, uid, subject, received_at, conversation) VALUES (?1, 1, 'Subject', 1767225600000, 1)`,
	`INSERT INTO message_search (rowid, subject, sender, recipients, snippet) SELECT id, subject, '', '', '' FROM messages WHERE mailbox_id = ?1`,
	`INSERT INTO later (account_id, cached_id, message_id, home_id, since, due_at) VALUES (?1, ?1, 'id', ?1, 1767225600000, 1767225600000)`,
	`INSERT INTO awaited (account_id, message_id, due_at) VALUES (?1, 'id', 1767225600000)`,
	`INSERT INTO seen_here (user_id, message_id) SELECT ?1, id FROM messages WHERE mailbox_id = ?1`,
	`INSERT INTO conversation_ids (account_id, message_id, conversation) VALUES (?1, 'id', 1)`,
	`INSERT INTO drafts (id, user_id, account_id, sender_id, created_at, updated_at) VALUES (?1, ?1, ?1, (SELECT id FROM senders WHERE account_id = ?1), 1767225600000, 1767225600000)`,
	`INSERT INTO uploads (draft_id, name, type, size, data) VALUES (?1, '', '', 0, x'')`,
	`INSERT INTO draft_copies (account_id, draft_id, message_id, digest) VALUES (?1, ?1, '', '')`,
	`INSERT INTO outbox (user_id, account_id, draft_id, message_id, sender, recipients, subject, message, next_attempt_at, created_at) VALUES (?1, ?1, ?1, '', '', '[]', '', x'', 1767225600000, 1767225600000)`,

	`INSERT INTO accounts (id, user_id, name, color) VALUES (7000 + ?1, ?1, 'Scrinium', ''); INSERT INTO logins (id, account_id, username) VALUES (7000 + ?1, 7000 + ?1, 'me'); INSERT INTO dav_settings (account_id, login_id, builtin) VALUES (7000 + ?1, 7000 + ?1, 1)`,
	`INSERT INTO dav_collections (id, user_id, account_id, kind, path, name, color, read_only) VALUES (?1, ?1, 7000 + ?1, 'calendar', '/c/', '', '', 0)`,
	`INSERT INTO subscriptions (collection_id, address_enc, host, next_at) VALUES (?1, x'', '', 1767225600000)`,
	`INSERT INTO dav_objects (id, collection_id, path, etag, uid, data) VALUES (?1 * 10, ?1, '/c/e', '', '', ''), (?1 * 10 + 1, ?1, '/c/p', '', '', '')`,
	`INSERT INTO events (object_id, collection_id, first_at) VALUES (?1 * 10, ?1, 0)`,
	`INSERT INTO event_texts (id, object_id, key, repeats) VALUES (?1, ?1 * 10, '', 0)`,
	`INSERT INTO event_search (rowid, text) VALUES (?1, 'Birthday')`,
	`INSERT INTO dav_objects (id, collection_id, path, etag, uid, data) VALUES (?1 * 10 + 2, ?1, '/c/t', '', '', '')`,
	`INSERT INTO tasks (object_id, collection_id, done, done_at, parent) VALUES (?1 * 10 + 2, ?1, 0, NULL, '')`,
	`INSERT INTO task_search (rowid, text) VALUES (?1 * 10 + 2, 'Milk')`,
	`INSERT INTO tasks_to_read (object_id) VALUES (?1 * 10 + 2)`,
	`INSERT INTO contacts (object_id, collection_id, name, first_name, last_name, nickname, organization, phones, has_photo) VALUES (?1 * 10 + 1, ?1, 'Friend', '', '', '', '', '[]', 0)`,
	`INSERT INTO contact_emails (object_id, position, addr, domain) VALUES (?1 * 10 + 1, 0, 'friend@example.test', 'example.test')`,
	`INSERT INTO not_duplicates (user_id, uid, other) VALUES (?1, 'a', 'b')`,
	`INSERT INTO contact_categories (object_id, name) VALUES (?1 * 10 + 1, 'Choir')`,
	`INSERT INTO contact_groups (object_id, collection_id, name) VALUES (?1 * 10 + 1, ?1, 'Choir')`,
	`INSERT INTO contact_group_members (group_id, position, uid, addr) VALUES (?1 * 10 + 1, 0, 'x', '')`,
	`INSERT INTO contact_words (rowid, words) VALUES (?1 * 10 + 1, 'friend')`,
	`INSERT INTO contact_search (rowid, name) VALUES (?1 * 10 + 1, 'friend')`,

	// With the first user, in both directions. It is about the one who is deleted.
	`INSERT INTO shares (owner_id, grantee_id, kind, mailbox_id, permission, created_at) SELECT ?1, id, 'mailbox', ?1, 'read', 1767225600000 FROM users WHERE id <> ?1 LIMIT 1`,
	`INSERT INTO shares (owner_id, grantee_id, kind, mailbox_id, permission, created_at) SELECT user_id, ?1, 'mailbox', b.id, 'read', 1767225600000 FROM mailboxes AS b JOIN accounts AS a ON a.id = b.account_id WHERE user_id <> ?1 LIMIT 1`,
	`INSERT INTO ended_shares (owner_id, account_id, grantee_id, folder, since, at) SELECT ?1, ?1, id, 'Family', 1767225600000, 1767225600000 FROM users WHERE id <> ?1 LIMIT 1`,
	`INSERT INTO ended_shares (owner_id, account_id, grantee_id, folder, since, at) SELECT user_id, id, ?1, 'Family', 1767225600000, 1767225600000 FROM accounts WHERE user_id <> ?1 LIMIT 1`,
	`INSERT INTO seen_again (mailbox_id, message_id, user_id) VALUES (?1, 'id', ?1)`,
	`INSERT INTO share_log (at, owner_id, actor_id, actor_name, kind, target_id, target_name, action, count) VALUES (1767225600000, ?1, ?1, 'me', 'mailbox', ?1, 'INBOX', 'seen', 1)`,
	`UPDATE users SET passkey_handle = randomblob(32) WHERE id = ?1`,
	// Their rows are there by a trigger, like that of a draft in draft_sync.
	`UPDATE user_settings SET invitation_calendar = ?1 WHERE user_id = ?1`,
	`UPDATE reminder_state SET reminders_since = 1767225600000 WHERE user_id = ?1`,
}

// tablesOf returns the tables with rows that belong to someone, and which of them are
// indexes for searching.
func tablesOf(t *testing.T, database *sql.DB) (tables, indexes []string) {
	t.Helper()
	rows, err := database.Query(`SELECT name, sql LIKE 'CREATE VIRTUAL%' FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	must(t, err)
	for rows.Next() {
		var name string
		var virtual bool
		must(t, rows.Scan(&name, &virtual))
		if virtual {
			indexes = append(indexes, name)
		}
		tables = append(tables, name)
	}
	must(t, rows.Err())
	tables = slices.DeleteFunc(tables, func(name string) bool {
		// What an index for searching consists of has no rows that belong to anyone.
		return slices.Contains(ofEveryone, name) || slices.ContainsFunc(indexes, func(index string) bool { return strings.HasPrefix(name, index+"_") })
	})
	return tables, indexes
}

// contentsOf returns all rows of each table as text.
func contentsOf(t *testing.T, database *sql.DB, tables, indexes []string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, table := range tables {
		columns := "*"
		if slices.Contains(indexes, table) {
			columns = "rowid, *"
		}
		rows, err := database.Query(`SELECT ` + columns + ` FROM "` + table + `" ORDER BY 1`)
		must(t, err)
		names, err := rows.Columns()
		must(t, err)
		for rows.Next() {
			values := make([]any, len(names))
			for i := range values {
				values[i] = new(any)
			}
			must(t, rows.Scan(values...))
			for i := range values {
				out[table] += fmt.Sprintf("%s=%v ", names[i], *values[i].(*any))
			}
			out[table] += "\n"
		}
		must(t, rows.Err())
	}
	return out
}

// TestEverythingComesBackFromABackup is here because of the rows in everything: a new
// table is in the backup by itself, but has to be thought of if it must not come back.
func TestEverythingComesBackFromABackup(t *testing.T) {
	s, database, _ := newTestService(t)
	fill := func(userID int64) {
		for _, statement := range everything {
			_, err := database.Exec(statement, userID)
			must(t, err)
		}
	}
	fill(1)
	bob, _, err := s.Create(t.Context(), NewUser{Name: "bob", Password: testPassword})
	must(t, err)
	fill(bob)
	tables, indexes := tablesOf(t, database)
	tables = append(tables, "users")
	want := contentsOf(t, database, tables, indexes)
	for _, table := range []string{"sessions", "push_devices", "user_invitations", "recovery_codes"} {
		want[table] = ""
	}

	var path string
	must(t, database.QueryRow(`SELECT file FROM pragma_database_list WHERE name = 'main'`).Scan(&path))
	dir := t.TempDir()
	target := filepath.Join(dir, "restored.db")
	_, err = backup.Make(t.Context(), path, filepath.Join(dir, "backup.db"), time.Now())
	must(t, err)
	found, err := backup.OpenFile(t.Context(), filepath.Join(dir, "backup.db"), dir, nil)
	must(t, err)
	_, err = found.Restore(t.Context(), target, backup.Since{}, time.Now())
	must(t, err)

	restored, err := db.Open(t.Context(), target)
	must(t, err)
	defer restored.Close()
	got := contentsOf(t, restored, tables, indexes)
	for _, table := range tables {
		if table == "outbox" { // held back
			if strings.Count(got[table], "state=unclear") != 2 {
				t.Errorf("outbox:\n%s", got[table])
			}
			continue
		}
		if got[table] != want[table] {
			t.Errorf("%s before:\n%safterwards:\n%s", table, want[table], got[table])
		}
	}
	for _, index := range indexes {
		if _, err := restored.Exec(fmt.Sprintf(`INSERT INTO %s (%[1]s) VALUES ('integrity-check')`, index)); err != nil {
			t.Errorf("%s: %v", index, err)
		}
	}
	must(t, restored.QueryRow(`SELECT 1 WHERE NOT EXISTS (SELECT 1 FROM pragma_foreign_key_check)`).Scan(new(int)))
}

// TestDeletingAUserLeavesNothing has one row of every table for two users, and
// deletes one of them. It reads the names of the tables from the database, so that a
// new one is not forgotten.
func TestDeletingAUserLeavesNothing(t *testing.T) {
	s, database, _ := newTestService(t)
	fill := func(userID int64) {
		t.Helper()
		for _, statement := range everything {
			if _, err := database.Exec(statement, userID); err != nil {
				t.Fatalf("%s: %v", statement, err)
			}
		}
	}
	tables, indexes := tablesOf(t, database)
	if len(tables) < 25 || len(indexes) != 5 {
		t.Fatalf("tables = %v, indexes = %v", tables, indexes)
	}
	contents := func() map[string]string { return contentsOf(t, database, tables, indexes) }

	fill(1)
	before := contents()
	bob, _, err := s.Create(t.Context(), NewUser{Name: "bob", Password: testPassword})
	must(t, err)
	fill(bob)
	// Not only the tables that have rows.
	filled := contents()
	for _, table := range tables {
		if strings.Count(filled[table], "\n") <= strings.Count(before[table], "\n") {
			t.Errorf("%s is new, or bob has nothing in it. Add a row for him to everything, or the table to ofEveryone", table)
		}
	}
	had, err := s.Delete(t.Context(), bob)
	if err != nil || !slices.Equal(had.Sessions, []int64{bob}) || !slices.Equal(had.Accounts, []int64{bob, 7000 + bob}) {
		t.Fatalf("had %+v, %v", had, err)
	}
	left := contents()
	for _, table := range tables {
		if left[table] != before[table] {
			t.Errorf("%s before:\n%safter deleting bob:\n%s", table, before[table], left[table])
		}
	}
	for _, index := range indexes {
		if _, err := database.Exec(fmt.Sprintf(`INSERT INTO %s (%[1]s) VALUES ('integrity-check')`, index)); err != nil {
			t.Errorf("%s: %v", index, err)
		}
	}
	must(t, database.QueryRow(`SELECT 1 WHERE NOT EXISTS (SELECT 1 FROM pragma_foreign_key_check)`).Scan(new(int)))

	if _, err := s.Delete(t.Context(), bob); err != ErrUserNotFound {
		t.Errorf("twice: %v", err)
	}
}

// Whatever still runs for a deleted user must not hit the next one.
func TestIDsAreNotUsedAgain(t *testing.T) {
	s, _, _ := newPasskeyService(t)
	var ids []int64
	for range 2 {
		id, _, err := s.Create(t.Context(), NewUser{Name: "carol"})
		must(t, err)
		_, err = s.Delete(t.Context(), id)
		must(t, err)
		ids = append(ids, id)
	}
	_, err := s.Delete(t.Context(), 2) // the last id was higher
	must(t, err)
	id, _, err := s.Create(t.Context(), NewUser{Name: "carol"})
	must(t, err)
	if ids = append(ids, id); !slices.Equal(ids, []int64{3, 4, 5}) {
		t.Errorf("ids = %v", ids)
	}
}

// Whoever has made an invitation may be gone when it is used.
func TestInvitationOfADeletedAdministrator(t *testing.T) {
	s, _, _ := newPasskeyService(t)
	must(t, s.SetAdmin(t.Context(), 2, true))
	_, invitation, err := s.Create(t.Context(), NewUser{Name: "carol", By: 2})
	must(t, err)
	_, err = s.Delete(t.Context(), 2)
	must(t, err)
	_, _, err = s.AcceptInvitation(t.Context(), invitation.Token, testPassword, Client{IP: testIP})
	must(t, err)
}

func TestDeletedUserHasNoChallenges(t *testing.T) {
	s, _, _ := newPasskeyService(t)
	for _, id := range []int64{1, 2} {
		_, err := s.AskNewPasskey(t.Context(), id, testParty)
		must(t, err)
	}
	s.AskPasskey(testParty, testIP)
	_, err := s.Delete(t.Context(), 2)
	must(t, err)
	if len(s.challenges.open) != 2 {
		t.Errorf("%d challenges, want those of alice and for the login", len(s.challenges.open))
	}
}

func TestNothingSecretInTheLog(t *testing.T) {
	s, _, _ := newPasskeyService(t)
	var log bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	invitation, err := s.Invite(t.Context(), 2, 1)
	must(t, err)
	for range freeFailures + 2 {
		s.AcceptInvitation(t.Context(), "x"+invitation.Token, testPassword, from("192.0.2.3")) //nolint:errcheck
	}
	_, _, err = s.AcceptInvitation(t.Context(), invitation.Token, testPassword, Client{IP: testIP})
	must(t, err)
	if text := log.String(); strings.Contains(text, invitation.Token) || strings.Contains(text, testPassword) {
		t.Error(text)
	}
}
