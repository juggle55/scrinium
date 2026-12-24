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
	limiter *limiter
	// challenges are what passkeys were asked to sign.
	challenges *challenges
	hashing    chan struct{}
	now        func() time.Time
}

func New(db *sql.DB) *Service {
	return &Service{
		db:         db,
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
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO users (name, password_hash) VALUES (?, ?) ON CONFLICT (name) DO NOTHING`,
		name, hashPassword(password))
	return expectRow(ErrUserExists, res, err)
}

// SetPassword changes a user's password and ends all their sessions. Passkeys
// stay.
func (s *Service) SetPassword(ctx context.Context, name, password string) error {
	if err := ValidatePassword(password); err != nil {
		return err
	}
	hash := hashPassword(password)

	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`UPDATE users SET password_hash = ?, updated_at = ? WHERE name = ?`,
			hash, db.Timestamp(s.now()), name)
		if err := expectRow(ErrUserNotFound, res, err); err != nil {
			return err
		}
		// Whoever knew the old one may have used a browser that counts as known.
		for _, table := range []string{"sessions", "browsers"} {
			if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE user_id = (SELECT id FROM users WHERE name = ?)`, name); err != nil {
				return err
			}
		}
		return nil
	})
}

// UserExists reports whether a user with this name exists.
func (s *Service) UserExists(ctx context.Context, name string) (bool, error) {
	var ok bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE name = ?)`, name).Scan(&ok)
	return ok, err
}

// HasUsers reports whether anyone can log in at all.
func (s *Service) HasUsers(ctx context.Context) (bool, error) {
	var ok bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users)`).Scan(&ok)
	return ok, err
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
	err = s.db.QueryRowContext(ctx,
		`SELECT id, name, password_hash FROM users WHERE name = ?`, name).Scan(&user.ID, &user.Name, &hash)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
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
		// The password may have changed since the check.
		var same bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = ? AND password_hash = ?)`, user.ID, hash).Scan(&same); err != nil {
			return err
		}
		if !same {
			return ErrInvalidLogin
		}
		out, err = s.start(ctx, tx, user, ByPassword, false, c)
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
	var lastSeen string
	err = s.db.QueryRowContext(ctx, `
		SELECT u.id, u.name, s.last_seen_at
		FROM sessions AS s JOIN users AS u ON u.id = s.user_id
		WHERE s.token_hash = ? AND s.expires_at > ?`,
		hash, db.Timestamp(now)).Scan(&user.ID, &user.Name, &lastSeen)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, false, ErrNoSession
	}
	if err != nil {
		return User{}, false, err
	}
	if lastSeen > db.Timestamp(now.Add(-refreshInterval)) {
		return user, false, nil
	}
	_, err = s.db.ExecContext(ctx,
		`UPDATE sessions SET last_seen_at = ?, expires_at = ? WHERE token_hash = ?`,
		db.Timestamp(now), db.Timestamp(now.Add(SessionLifetime)), hash)
	if err != nil {
		return User{}, false, err
	}
	return user, true, nil
}

// SessionID returns the id of a session, for what belongs to it.
func (s *Service) SessionID(ctx context.Context, token string) (id int64, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT id FROM sessions WHERE token_hash = ?`, hashToken(token)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNoSession
	}
	return id, err
}

// Logout ends the session. An unknown token is not an error.
func (s *Service) Logout(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hashToken(token))
	return err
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
func (s *Service) Preferences(ctx context.Context, userID int64) (p Preferences, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT mark_seen_on_open, language, contact_order, notify_detail, reminders, unread_badge, conversations, formatting, undo_seconds FROM users WHERE id = ?`, userID).Scan(&p.MarkSeenOnOpen, &p.Language, &p.ContactOrder, &p.NotifyDetail, &p.Reminders, &p.UnreadBadge, &p.Conversations, &p.Formatting, &p.UndoSeconds)
	return p, err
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
	_, err := s.db.ExecContext(ctx, `UPDATE users SET undo_seconds = ?, mark_seen_on_open = ?, language = ?, contact_order = ?, notify_detail = ?, unread_badge = ?, conversations = ?, formatting = ?,
		-- What was due before is not made up for.
		reminders_since = iif(? AND NOT reminders, ?, reminders_since), reminders = ? WHERE id = ?`,
		p.UndoSeconds, p.MarkSeenOnOpen, p.Language, p.ContactOrder, p.NotifyDetail, p.UnreadBadge, p.Conversations, p.Formatting, p.Reminders, s.now().Unix(), p.Reminders, userID)
	return err
}

// Cleanup deletes expired sessions and forgotten login failures.
func (s *Service) Cleanup(ctx context.Context) error {
	s.limiter.prune()
	if _, err := s.db.ExecContext(ctx, `DELETE FROM browsers WHERE last_login <= ?`, db.Timestamp(s.now().Add(-BrowserLifetime))); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, db.Timestamp(s.now()))
	return err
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
func expectRow(missing error, res sql.Result, err error) error {
	changed, err := db.Changed(res, err)
	if err == nil && !changed {
		return missing
	}
	return err
}
