package auth

import (
	"bytes"
	"database/sql"
	"encoding/base32"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/secrets"
	"github.com/juggle55/scrinium/internal/webauthn"
)

func testBox(t *testing.T) *secrets.Box {
	t.Helper()
	box, err := secrets.New(make([]byte, 32))
	must(t, err)
	return box
}

// The values of RFC 6238, appendix B, of which apps show the last six digits.
func TestCodesOfTheStandard(t *testing.T) {
	for at, want := range map[int64]string{59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924", 2000000000: "279037", 20000000000: "353130"} {
		if got := codeAt([]byte("12345678901234567890"), at/codePeriod); got != want {
			t.Errorf("at %d: %s, want %s", at, got, want)
		}
	}
}

// newFactorService has alice (1) and bob (2), and the time of the tickets.
func newFactorService(t *testing.T) (*Service, *sql.DB, *clock) {
	t.Helper()
	s, database, c := newPasskeyService(t)
	s.halfway.now, s.newFactors.now = c.now, c.now
	return s, database, c
}

// app is the one of a user. It shows a code for a time.
type app struct {
	t   *testing.T
	c   *clock
	key []byte
}

func (a app) code() string { return codeAt(a.key, a.c.t.Unix()/codePeriod) }

// next waits for a code that was not used.
func (a app) next() string { a.c.advance(codePeriod * time.Second); return a.code() }

func (a app) wrong() string {
	if a.code() == "123456" {
		return "123457"
	}
	return "123456"
}

// turnOn gives a user a second factor.
func turnOn(t *testing.T, s *Service, c *clock, userID, sessionID int64) (app, []string) {
	t.Helper()
	n, err := s.AskSecondFactor(userID, sessionID)
	must(t, err)
	key, err := base32.StdEncoding.DecodeString(n.Key)
	must(t, err)
	a := app{t, c, key}
	codes, err := s.AddSecondFactor(t.Context(), userID, sessionID, n.Setup, a.code())
	must(t, err)
	return a, codes
}

func fromTicket(t *testing.T, ticket string) []byte {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(ticket)
	must(t, err)
	return raw
}

func logIn(t *testing.T, s *Service) Session {
	t.Helper()
	out, err := s.Login(t.Context(), "alice", testPassword, from("192.0.2.1"))
	must(t, err)
	return out
}

func TestTurningOnTheSecondFactor(t *testing.T) {
	s, database, c := newFactorService(t)
	first := logIn(t, s)
	other := logIn(t, s)
	if f, err := s.SecondFactor(t.Context(), 1); err != nil || f != (SecondFactor{}) {
		t.Errorf("before: %+v, %v", f, err)
	}
	n, err := s.AskSecondFactor(1, first.ID)
	must(t, err)
	key, err := base32.StdEncoding.DecodeString(n.Key)
	must(t, err)
	a := app{t, c, key}
	for name, try := range map[string]func() ([]string, error){
		"a wrong code":  func() ([]string, error) { return s.AddSecondFactor(t.Context(), 1, first.ID, n.Setup, a.wrong()) },
		"another login": func() ([]string, error) { return s.AddSecondFactor(t.Context(), 1, other.ID, n.Setup, a.code()) },
		"another user":  func() ([]string, error) { return s.AddSecondFactor(t.Context(), 2, first.ID, n.Setup, a.code()) },
		"no ticket":     func() ([]string, error) { return s.AddSecondFactor(t.Context(), 1, first.ID, "", a.code()) },
	} {
		if codes, err := try(); !errors.Is(err, ErrWrongCode) && !errors.Is(err, ErrSetupOver) || codes != nil {
			t.Errorf("%s: %v, %v", name, codes, err)
		}
	}
	if logIn(t, s).Token == "" {
		t.Error("it is on before the app has proven anything")
	}

	c.advance(20 * time.Minute) // someone installs an app
	code := a.code()
	codes, err := s.AddSecondFactor(t.Context(), 1, first.ID, n.Setup, code[:3]+" "+code[3:])
	must(t, err)
	if len(codes) != recoveryCodes || len(codes[0]) != len("ABCD-EFGH-JKLM-NPQR") || codes[0] == codes[1] {
		t.Errorf("recovery codes: %v", codes)
	}
	if f, err := s.SecondFactor(t.Context(), 1); err != nil || !f.On || f.Since != db.At(c.t).String() || f.CodesLeft != recoveryCodes {
		t.Errorf("after: %+v, %v", f, err)
	}
	if _, err := s.AddSecondFactor(t.Context(), 1, first.ID, n.Setup, a.next()); err != ErrSetupOver {
		t.Errorf("once more: %v", err)
	}
	users, err := s.Users(t.Context())
	must(t, err)
	if !users[0].SecondFactor || users[1].SecondFactor {
		t.Errorf("users: %+v", users)
	}
	// Neither the key nor a recovery code can be read in the database.
	var sealed []byte
	must(t, database.QueryRow(`SELECT key_enc FROM second_factors`).Scan(&sealed))
	var plain int
	must(t, database.QueryRow(`SELECT COUNT(*) FROM recovery_codes WHERE CAST(code_hash AS TEXT) = ?`, plainCode(codes[0])).Scan(&plain))
	if bytes.Contains(sealed, key) || plain != 0 {
		t.Error("something is stored as it is")
	}

	if _, err := New(database, nil).AskSecondFactor(1, first.ID); err != secrets.ErrNoKey {
		t.Errorf("without a secret key: %v", err)
	}
}

func TestTurningOnTakesTooLong(t *testing.T) {
	s, _, c := newFactorService(t)
	n, err := s.AskSecondFactor(1, 1)
	must(t, err)
	c.advance(setupTime)
	key, _ := base32.StdEncoding.DecodeString(n.Key)
	if _, err := s.AddSecondFactor(t.Context(), 1, 1, n.Setup, app{t, c, key}.code()); err != ErrSetupOver {
		t.Error(err)
	}
}

func TestLoginWithACode(t *testing.T) {
	s, _, c := newFactorService(t)
	a, codes := turnOn(t, s, c, 1, logIn(t, s).ID)
	tries := 0
	try := func(ticket, code string) (Session, *int64, error) {
		tries++ // from another address each time, whose limit has a test of its own
		return s.LoginCode(t.Context(), ticket, code, from(fmt.Sprint("198.51.100.", tries)))
	}

	half := logIn(t, s)
	if half.Token != "" || half.ID != 0 || half.Browser != "" || half.Ticket == "" {
		t.Fatalf("after the password: %+v", half)
	}
	if _, _, err := s.Authenticate(t.Context(), half.Ticket); err != ErrNoSession {
		t.Errorf("the ticket as a session: %v", err)
	}
	if _, _, err := try(half.Ticket, a.code()); err != ErrWrongCode { // it has turned on the second factor
		t.Errorf("a used code: %v", err)
	}
	for _, wrong := range []string{"", a.wrong(), "abc", "12345", codes[0][:14], strings.Repeat("9", 5000)} {
		if out, _, err := try(half.Ticket, wrong); !errors.Is(err, ErrWrongCode) || out.Token != "" {
			t.Errorf("%.20q: %+v, %v", wrong, out, err)
		}
		c.advance(20 * time.Second)
	}
	code := a.next()
	c.advance(25 * time.Second) // it is an old one now, but a clock can be off
	out, left, err := try(half.Ticket, code)
	if err != nil || out.User.Name != "Alice" || left != nil {
		t.Fatalf("with a code: %+v, %v, %v", out, left, err)
	}
	if user, _, err := s.Authenticate(t.Context(), out.Token); err != nil || user.ID != 1 {
		t.Errorf("%+v, %v", user, err)
	}
	must(t, s.NeedConfirmed(t.Context(), 1, out.ID)) // both were just entered
	if _, _, err := try(half.Ticket, a.next()); err != ErrLoginOver {
		t.Errorf("a ticket twice: %v", err)
	}
	if _, _, err := try(logIn(t, s).Ticket, code); err != ErrWrongCode {
		t.Errorf("a code twice: %v", err)
	}
	if _, _, err := try("", a.next()); err != ErrLoginOver {
		t.Errorf("no ticket: %v", err)
	}
	late := logIn(t, s)
	c.advance(halfwayTime)
	if _, _, err := try(late.Ticket, a.code()); err != ErrLoginOver {
		t.Errorf("too late: %v", err)
	}
	old := a.next()
	c.advance(90 * time.Second)
	if _, _, err := try(logIn(t, s).Ticket, old); err != ErrWrongCode {
		t.Errorf("an old code: %v", err)
	}

	// People type recovery codes in their own way, and each works once.
	typed := strings.ToLower(strings.ReplaceAll(codes[3], "-", " "))
	if _, left, err := try(logIn(t, s).Ticket, typed); err != nil || left == nil || *left != recoveryCodes-1 {
		t.Errorf("a recovery code: %v, %v", left, err)
	}
	if _, _, err := try(logIn(t, s).Ticket, codes[3]); err != ErrWrongCode {
		t.Errorf("a recovery code twice: %v", err)
	}
	// Those of others are of no use.
	_, bobs := turnOn(t, s, c, 2, 99999)
	if _, _, err := try(logIn(t, s).Ticket, bobs[0]); err != ErrWrongCode {
		t.Errorf("a recovery code of bob: %v", err)
	}
}

func TestWhatHappensBetweenPasswordAndCode(t *testing.T) {
	for name, tt := range map[string]struct {
		change func(s *Service) error
		want   error
	}{
		"a new password":  {func(s *Service) error { return s.SetPassword(t.Context(), "alice", "another password") }, ErrLoginOver},
		"locked":          {func(s *Service) error { _, err := s.Lock(t.Context(), 1); return err }, ErrLocked},
		"turned off":      {func(s *Service) error { return s.RemoveSecondFactor(t.Context(), 1) }, ErrLoginOver},
		"deleted":         {func(s *Service) error { _, err := s.Delete(t.Context(), 1); return err }, ErrLoginOver},
		"nothing special": {func(*Service) error { return nil }, nil},
	} {
		t.Run(name, func(t *testing.T) {
			s, _, c := newFactorService(t)
			must(t, s.SetAdmin(t.Context(), 2, true))
			a, _ := turnOn(t, s, c, 1, logIn(t, s).ID)
			half := logIn(t, s)
			must(t, tt.change(s))
			if out, _, err := s.LoginCode(t.Context(), half.Ticket, a.next(), from("192.0.2.1")); err != tt.want || (out.Token != "") != (err == nil) {
				t.Errorf("%+v, %v", out, err)
			}
		})
	}
}

// Someone who is locked is told only after the code, as after the password without one.
func TestLockedUserNeedsTheCode(t *testing.T) {
	s, _, c := newFactorService(t)
	must(t, s.SetAdmin(t.Context(), 2, true))
	a, _ := turnOn(t, s, c, 1, logIn(t, s).ID)
	_, err := s.Lock(t.Context(), 1)
	must(t, err)
	if _, _, err := s.LoginCode(t.Context(), logIn(t, s).Ticket, a.next(), from("192.0.2.1")); err != ErrLocked {
		t.Error(err)
	}
}

func TestWrongCodesTakeLonger(t *testing.T) {
	s, _, c := newFactorService(t)
	a, codes := turnOn(t, s, c, 1, logIn(t, s).ID)
	c.advance(time.Minute)
	ticket, tries, told := logIn(t, s).Ticket, 0, 0
	attempt := func(ip, code string) (wait time.Duration) {
		t.Helper()
		_, _, err := s.LoginCode(t.Context(), ticket, code, from(ip))
		var limited *RateLimitedError
		var many *WrongCodesError
		switch {
		case errors.As(err, &limited):
			return limited.RetryAfter
		case errors.As(err, &many):
			told++
			if many.UserID != 1 || !errors.Is(err, ErrWrongCode) {
				t.Errorf("%+v", many)
			}
		case !errors.Is(err, ErrWrongCode):
			t.Fatal(err)
		}
		tries++
		return 0
	}
	// A ticket as after the right password, without the time that checking one takes.
	h, _ := s.halfway.look(fromTicket(t, ticket))
	again := func() { ticket = base64.RawURLEncoding.EncodeToString(s.halfway.give("someone", h)) }
	// From other addresses, for a whole day.
	for end := c.t.Add(24 * time.Hour); c.t.Before(end); {
		again()
		c.advance(max(time.Second, attempt("203.0.113."+string(rune('0'+tries%10)), a.wrong())))
	}
	if tries < 90 || tries > 120 {
		t.Errorf("%d wrong codes in a day", tries)
	}
	if told != 1 {
		t.Errorf("the user was told %d times", told)
	}
	again()
	attempt("203.0.113.77", a.wrong())
	if wait := attempt("203.0.113.78", a.code()); wait < 10*time.Minute {
		t.Errorf("the right one has to wait, too: %v", wait)
	}
	// Whoever knows the password cannot keep the user out.
	if _, _, err := s.LoginCode(t.Context(), logIn(t, s).Ticket, codes[0], from("192.0.2.44")); err != nil {
		t.Errorf("a recovery code: %v", err)
	}
	c.advance(codeMaxDelay)
	if _, _, err := s.LoginCode(t.Context(), logIn(t, s).Ticket, a.code(), from("192.0.2.44")); err != nil {
		t.Errorf("after waiting: %v", err)
	}
	told = 0
	ticket = logIn(t, s).Ticket
	for range freeFailures {
		if wait := attempt("203.0.113.90", a.wrong()); wait != 0 {
			t.Errorf("a right one has not cleared the wrong ones: %v", wait)
		}
	}
	if told != 1 {
		t.Errorf("told %d times about new ones", told)
	}
}

func TestRecoveryCodesAreLimitedByAddress(t *testing.T) {
	s, _, c := newFactorService(t)
	_, codes := turnOn(t, s, c, 1, logIn(t, s).ID)
	ticket := logIn(t, s).Ticket
	for range freeFailures {
		s.LoginCode(t.Context(), ticket, "2222-2222-2222-2222", from("203.0.113.5")) //nolint:errcheck
	}
	var limited *RateLimitedError
	if _, _, err := s.LoginCode(t.Context(), ticket, codes[0], from("203.0.113.5")); !errors.As(err, &limited) {
		t.Error(err)
	}
}

func TestConfirmingWithACode(t *testing.T) {
	s, _, c := newFactorService(t)
	session := logIn(t, s)
	a, codes := turnOn(t, s, c, 1, session.ID)
	confirm := func(password, code string) error {
		return s.ConfirmPassword(t.Context(), 1, session.ID, password, code, testIP)
	}
	unconfirmed := func(what string, got, want error) {
		t.Helper()
		if !errors.Is(got, want) || s.NeedConfirmed(t.Context(), 1, session.ID) != ErrConfirm {
			t.Errorf("%s: %v", what, got)
		}
	}
	unconfirmed("only the password", confirm(testPassword, ""), ErrCodeNeeded)
	unconfirmed("a wrong code", confirm(testPassword, a.wrong()), ErrWrongCode)
	unconfirmed("a wrong password", confirm("wrong", a.next()), ErrInvalidLogin)
	// A new password asks for no code, so it does not open the way to a new passkey.
	_, err := s.ChangePassword(t.Context(), 1, session.ID, testPassword, "another password", testIP, "")
	must(t, err)
	unconfirmed("a new password", nil, nil)
	if _, err := s.ChangePassword(t.Context(), 1, 4711, "another password", testPassword, testIP, ""); err != ErrNoSession {
		t.Errorf("a login that is over: %v", err)
	}
	must(t, confirm("another password", a.next()))
	must(t, s.NeedConfirmed(t.Context(), 1, session.ID))
	c.advance(confirmTime + time.Second)
	must(t, confirm("another password", codes[0]))
	must(t, s.NeedConfirmed(t.Context(), 1, session.ID))
}

func TestPasskeysNeedNoCode(t *testing.T) {
	s, _, c := newFactorService(t)
	key := add(t, s, 1, testParty, webauthn.ES256)
	turnOn(t, s, c, 1, logIn(t, s).ID)
	if out, _, err := use(t, s, key); err != nil || out.Token == "" {
		t.Errorf("%+v, %v", out, err)
	}
}

// Whoever has the link of an invitation does not have the app.
func TestInvitationsNeedTheCode(t *testing.T) {
	s, _, c := newFactorService(t)
	a, _ := turnOn(t, s, c, 2, 99999)
	invitation, err := s.Invite(t.Context(), 2, 1)
	must(t, err)
	half, _, err := s.AcceptInvitation(t.Context(), invitation.Token, "another password", from("192.0.2.3"))
	if err != nil || half.Token != "" || half.Ticket == "" || half.User.Name != "bob" {
		t.Fatalf("%+v, %v", half, err)
	}
	out, _, err := s.LoginCode(t.Context(), half.Ticket, a.next(), from("192.0.2.3"))
	if err != nil || out.Token == "" {
		t.Errorf("%+v, %v", out, err)
	}
	// The password counts, although the code came later.
	if out, err := s.Login(t.Context(), "bob", "another password", from("192.0.2.3")); err != nil || out.Ticket == "" {
		t.Errorf("%+v, %v", out, err)
	}
}

func TestTurningOffTheSecondFactor(t *testing.T) {
	s, database, c := newFactorService(t)
	_, codes := turnOn(t, s, c, 1, logIn(t, s).ID)
	newCodes, err := s.NewRecoveryCodes(t.Context(), 1)
	must(t, err)
	if _, _, err := s.LoginCode(t.Context(), logIn(t, s).Ticket, codes[0], from("192.0.2.1")); err != ErrWrongCode || len(newCodes) != recoveryCodes {
		t.Errorf("one of those before: %v", err)
	}
	must(t, s.RemoveSecondFactor(t.Context(), 1))
	if logIn(t, s).Token == "" {
		t.Error("a code is still needed")
	}
	if err := s.RemoveSecondFactor(t.Context(), 1); err != ErrNoFactor {
		t.Errorf("twice: %v", err)
	}
	if _, err := s.NewRecoveryCodes(t.Context(), 1); err != ErrNoFactor {
		t.Errorf("recovery codes without it: %v", err)
	}

	// An administrator can do it, but it is not what a new password does.
	turnOn(t, s, c, 2, 99999)
	for _, remove := range []bool{false, true, true} {
		_, _, err := s.ResetPassword(t.Context(), 2, Reset{Password: testPassword, RemoveSecondFactor: remove, By: 1})
		must(t, err)
		if f, err := s.SecondFactor(t.Context(), 2); err != nil || f.On == remove {
			t.Errorf("reset, remove %v: %+v, %v", remove, f, err)
		}
	}
	var left int
	must(t, database.QueryRow(`SELECT COUNT(*) FROM recovery_codes`).Scan(&left))
	if left != 0 {
		t.Errorf("%d recovery codes are left", left)
	}
}

func TestAnotherSecretKey(t *testing.T) {
	s, _, c := newFactorService(t)
	a, codes := turnOn(t, s, c, 1, logIn(t, s).ID)
	other, err := secrets.New(bytes.Repeat([]byte{7}, 32))
	must(t, err)
	for _, s.box = range []*secrets.Box{nil, other} {
		if _, _, err := s.LoginCode(t.Context(), logIn(t, s).Ticket, a.next(), from("192.0.2.1")); err != ErrFactorKey {
			t.Errorf("a code: %v", err)
		}
	}
	if _, _, err := s.LoginCode(t.Context(), logIn(t, s).Ticket, codes[0], from("192.0.2.1")); err != nil {
		t.Errorf("a recovery code: %v", err)
	}
}

func TestNoCodesInTheLog(t *testing.T) {
	s, _, c := newFactorService(t)
	var log bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	a, codes := turnOn(t, s, c, 1, logIn(t, s).ID)
	c.advance(time.Minute)
	ticket := logIn(t, s).Ticket
	for range freeFailures {
		s.LoginCode(t.Context(), ticket, a.wrong(), from("192.0.2.1")) //nolint:errcheck
	}
	text := log.String()
	for _, secret := range append(codes, a.code(), a.wrong(), ticket, base32.StdEncoding.EncodeToString(a.key), "alice") {
		if strings.Contains(strings.ToLower(text), strings.ToLower(secret)) {
			t.Errorf("%q is in the log:\n%s", secret, text)
		}
	}
	if !strings.Contains(text, "many wrong codes") {
		t.Errorf("nothing about the attempts:\n%s", text)
	}
}
