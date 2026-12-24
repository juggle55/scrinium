// Package auth manages users, passwords and login sessions.
package auth

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/juggle55/scrinium/internal/auth/queries"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/locale"
	"github.com/juggle55/scrinium/internal/phrase"
)

const (
	// SessionLifetime is how long a session lasts without being used.
	SessionLifetime = 30 * 24 * time.Hour
	refreshInterval = time.Hour

	minPasswordChars = 12
	maxPasswordBytes = 1024
	maxUserAgent     = 256

	// Each password check needs 64 MiB, so only a few run at the same time.
	maxParallelHashes = 2
)

var (
	ErrInvalidLogin = errors.New("wrong user name or password")
	ErrNoSession    = errors.New("no valid session")
	ErrUserExists   = errors.New("user already exists")
	ErrUserNotFound = errors.New("user not found")
)

// RateLimitedError is returned by Login after too many failed attempts.
type RateLimitedError struct{ RetryAfter time.Duration }

func (e *RateLimitedError) Error() string { return "too many failed login attempts" }

// User is a person who can log in.
type User struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Service implements login and sessions on top of the database.
type Service struct {
	db      *sql.DB
	q       *queries.Queries
	limiter *limiter
	// challenges are what passkeys were asked to sign.
	challenges *challenges
	hashing    chan struct{}
	now        func() time.Time
}

func New(db *sql.DB) *Service {
	return &Service{
		db:         db,
		q:          queries.New(db),
		limiter:    newLimiter(),
		challenges: newChallenges(),
		hashing:    make(chan struct{}, maxParallelHashes),
		now:        time.Now,
	}
}

var validName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@-]{0,63}$`)

// ValidateName checks a new user name. Names are ASCII because SQLite's
// NOCASE, which makes them case-insensitive, only knows ASCII.
func ValidateName(name string) error {
	if !validName.MatchString(name) {
		return errors.New("user name must be 1 to 64 letters, digits or . _ @ - and start with a letter or digit")
	}
	return nil
}

// ValidatePassword checks a new password.
func ValidatePassword(password string) error {
	if utf8.RuneCountInString(password) < minPasswordChars {
		return fmt.Errorf("password must have at least %d characters", minPasswordChars)
	}
	if len(password) > maxPasswordBytes {
		return fmt.Errorf("password must not be longer than %d bytes", maxPasswordBytes)
	}
	return nil
}

// AddUser creates a user.
func (s *Service) AddUser(ctx context.Context, name, password string) error {
	if err := ValidateName(name); err != nil {
		return err
	}
	if err := ValidatePassword(password); err != nil {
		return err
	}
	n, err := s.q.AddUser(ctx, queries.AddUserParams{Name: name, PasswordHash: hashPassword(password)})
	return expectRow(ErrUserExists, n, err)
}

// SetPassword changes a user's password and ends all their sessions. Passkeys
// stay.
func (s *Service) SetPassword(ctx context.Context, name, password string) error {
	if err := ValidatePassword(password); err != nil {
		return err
	}
	hash := hashPassword(password)

	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		n, err := q.SetPassword(ctx, queries.SetPasswordParams{PasswordHash: hash, UpdatedAt: db.Timestamp(s.now()), Name: name})
		if err := expectRow(ErrUserNotFound, n, err); err != nil {
			return err
		}
		if err := q.EndSessions(ctx, name); err != nil {
			return err
		}
		// Whoever knew the old one may have used a browser that counts as known.
		return q.ForgetBrowsers(ctx, name)
	})
}

// UserExists reports whether a user with this name exists.
func (s *Service) UserExists(ctx context.Context, name string) (bool, error) {
	return s.q.UserExists(ctx, name)
}

// HasUsers reports whether anyone can log in at all.
func (s *Service) HasUsers(ctx context.Context) (bool, error) {
	return s.q.HasUsers(ctx)
}

// unknownUserHash is checked when the user does not exist, so that the answer
// takes as long as for a wrong password. No password matches it in practice.
var unknownUserHash = formatHash(make([]byte, saltLen), make([]byte, keyLen))

// checkPassword returns the user with a name and password, and the hash that was
// compared. It counts as a failure until the limiter hears of a success.
func (s *Service) checkPassword(ctx context.Context, name, password string, ip netip.Addr) (user User, hash string, err error) {
	// Such input can never match, and must not fill the limiter or the CPU.
	if ValidateName(name) != nil || len(password) > maxPasswordBytes {
		name, password = "", ""
	}
	if wait := s.limiter.begin(name, ip); wait > 0 {
		return User{}, "", &RateLimitedError{RetryAfter: wait}
	}

	hash = unknownUserHash
	found, err := s.q.UserByName(ctx, name)
	if err == nil {
		user, hash = User{ID: found.ID, Name: found.Name}, found.PasswordHash
	} else if !errors.Is(err, sql.ErrNoRows) {
		return User{}, "", err
	}

	select {
	case s.hashing <- struct{}{}:
	case <-ctx.Done():
		return User{}, "", ctx.Err()
	}
	ok, err := verifyPassword(hash, password)
	<-s.hashing
	if err != nil {
		return User{}, "", err
	}
	if !ok || user.ID == 0 {
		return User{}, "", ErrInvalidLogin
	}
	return user, hash, nil
}

// Login checks a password and creates a session.
func (s *Service) Login(ctx context.Context, name, password string, c Client) (out Session, err error) {
	user, hash, err := s.checkPassword(ctx, name, password, c.IP)
	if err != nil {
		return Session{}, err
	}
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		// The password may have changed since the check.
		same, err := q.PasswordIsStill(ctx, queries.PasswordIsStillParams{ID: user.ID, PasswordHash: hash})
		if err != nil {
			return err
		}
		if !same {
			return ErrInvalidLogin
		}
		out, err = s.start(ctx, q, user, ByPassword, false, c)
		return err
	})
	if err != nil {
		return Session{}, err
	}
	s.limiter.succeeded(name, c.IP)
	return out, nil
}

// Authenticate returns the user a session token belongs to, or ErrNoSession.
// refreshed is true when the expiry was extended; the cookie must then be
// sent again.
func (s *Service) Authenticate(ctx context.Context, token string) (user User, refreshed bool, err error) {
	now := s.now().UTC()
	hash := hashToken(token)
	found, err := s.q.SessionUser(ctx, queries.SessionUserParams{TokenHash: hash, Now: db.Timestamp(now)})
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, false, ErrNoSession
	}
	if err != nil {
		return User{}, false, err
	}
	user = User{ID: found.ID, Name: found.Name}
	if found.LastSeenAt > db.Timestamp(now.Add(-refreshInterval)) {
		return user, false, nil
	}
	err = s.q.ExtendSession(ctx, queries.ExtendSessionParams{
		LastSeenAt: db.Timestamp(now), ExpiresAt: db.Timestamp(now.Add(SessionLifetime)), TokenHash: hash,
	})
	if err != nil {
		return User{}, false, err
	}
	return user, true, nil
}

// SessionID returns the id of a session, for what belongs to it.
func (s *Service) SessionID(ctx context.Context, token string) (id int64, err error) {
	id, err = s.q.SessionID(ctx, hashToken(token))
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNoSession
	}
	return id, err
}

// Logout ends the session. An unknown token is not an error.
func (s *Service) Logout(ctx context.Context, token string) error {
	return s.q.Logout(ctx, hashToken(token))
}

// ContactOrder is the name that counts when contacts are sorted.
type ContactOrder string

const (
	ByLastName  ContactOrder = "last"
	ByFirstName ContactOrder = "first"
)

// NotifyDetail is how much a notification says. Others may see the screen.
type NotifyDetail string

const (
	NotifySubject NotifyDetail = "subject" // sender and subject
	NotifySender  NotifyDetail = "sender"  // only the sender
	NotifyNothing NotifyDetail = "none"    // only that there is something new
)

// Preferences are what users can choose for themselves.
type Preferences struct {
	MarkSeenOnOpen bool `json:"markSeenOnOpen"`
	// Language is the code of one, or empty for that of the browser.
	Language     string       `json:"language"`
	ContactOrder ContactOrder `json:"contactOrder"`
	NotifyDetail NotifyDetail `json:"notifyDetail"`
	// Formatting is on in new messages.
	Formatting bool `json:"formatting"`
	// Conversations are one entry in the lists of messages.
	Conversations bool `json:"conversations"`
	// Reminders of events are shown as notifications.
	Reminders bool `json:"reminders"`
	// UnreadBadge shows the number of unread messages on the app's icon.
	UnreadBadge bool `json:"unreadBadge"`
	// UndoSeconds is how long a message can be taken back after sending: 0, 5, 10,
	// 20 or 30.
	UndoSeconds int `json:"undoSeconds"`
}

// Preferences returns what a user has chosen.
func (s *Service) Preferences(ctx context.Context, userID int64) (Preferences, error) {
	p, err := s.q.Preferences(ctx, userID)
	return Preferences{
		MarkSeenOnOpen: p.MarkSeenOnOpen, Language: p.Language, ContactOrder: ContactOrder(p.ContactOrder),
		NotifyDetail: NotifyDetail(p.NotifyDetail), Formatting: p.Formatting, Conversations: p.Conversations,
		Reminders: p.Reminders, UnreadBadge: p.UnreadBadge, UndoSeconds: p.UndoSeconds,
	}, err
}

// SetPreferences replaces what a user has chosen.
func (s *Service) SetPreferences(ctx context.Context, userID int64, p Preferences) error {
	if p.Language != "" && !locale.Known(p.Language) {
		return invalid.New(phrase.BadRequest.Say())
	}
	switch p.NotifyDetail {
	case NotifySubject, NotifySender, NotifyNothing:
	default:
		return invalid.New(phrase.BadRequest.Say())
	}
	if p.ContactOrder != ByLastName && p.ContactOrder != ByFirstName {
		return invalid.New(phrase.BadRequest.Say())
	}
	if !slices.Contains([]int{0, 5, 10, 20, 30}, p.UndoSeconds) {
		return invalid.New(phrase.BadRequest.Say())
	}
	return s.q.SetPreferences(ctx, queries.SetPreferencesParams{
		MarkSeenOnOpen: p.MarkSeenOnOpen, Language: p.Language, ContactOrder: string(p.ContactOrder),
		NotifyDetail: string(p.NotifyDetail), Formatting: p.Formatting, Conversations: p.Conversations,
		Reminders: p.Reminders, UnreadBadge: p.UnreadBadge, UndoSeconds: p.UndoSeconds,
		Now: s.now().Unix(), ID: userID,
	})
}

// Cleanup deletes expired sessions and forgotten login failures.
func (s *Service) Cleanup(ctx context.Context) error {
	s.limiter.prune()
	if err := s.q.DeleteOldBrowsers(ctx, db.Timestamp(s.now().Add(-BrowserLifetime))); err != nil {
		return err
	}
	return s.q.DeleteExpiredSessions(ctx, db.Timestamp(s.now()))
}

// RunCleanup calls Cleanup now and then once per hour until ctx ends.
func (s *Service) RunCleanup(ctx context.Context) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		if err := s.Cleanup(ctx); err != nil && ctx.Err() == nil {
			slog.Error("session cleanup failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func truncate(s string, n int) string {
	if len(s) > n {
		s = s[:n]
	}
	return strings.ToValidUTF8(s, "")
}

// expectRow returns missing if a statement changed nothing.
func expectRow(missing error, changed int64, err error) error {
	if err == nil && changed == 0 {
		return missing
	}
	return err
}
