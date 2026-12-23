// Package auth manages users, passwords and login sessions.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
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

	timeFormat = "2006-01-02T15:04:05.000Z" // same as the schema's strftime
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
	hashing chan struct{}
	now     func() time.Time
}

func New(db *sql.DB) *Service {
	return &Service{
		db:      db,
		limiter: newLimiter(),
		hashing: make(chan struct{}, maxParallelHashes),
		now:     time.Now,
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
	if err != nil {
		return err
	}
	return expectRow(res, ErrUserExists)
}

// SetPassword changes a user's password and ends all their sessions.
func (s *Service) SetPassword(ctx context.Context, name, password string) error {
	if err := ValidatePassword(password); err != nil {
		return err
	}
	hash := hashPassword(password)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit

	res, err := tx.ExecContext(ctx,
		`UPDATE users SET password_hash = ?, updated_at = ? WHERE name = ?`,
		hash, s.now().UTC().Format(timeFormat), name)
	if err != nil {
		return err
	}
	if err := expectRow(res, ErrUserNotFound); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM sessions WHERE user_id = (SELECT id FROM users WHERE name = ?)`, name); err != nil {
		return err
	}
	return tx.Commit()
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

// Login checks a password and creates a session. The returned token goes into
// the cookie; it cannot be recovered from the database.
func (s *Service) Login(ctx context.Context, name, password string, ip netip.Addr, userAgent string) (string, User, error) {
	// Such input can never match, and must not fill the limiter or the CPU.
	if ValidateName(name) != nil || len(password) > maxPasswordBytes {
		name, password = "", ""
	}
	if wait := s.limiter.begin(name, ip); wait > 0 {
		return "", User{}, &RateLimitedError{RetryAfter: wait}
	}

	var user User
	hash := unknownUserHash
	err := s.db.QueryRowContext(ctx,
		`SELECT id, name, password_hash FROM users WHERE name = ?`, name).Scan(&user.ID, &user.Name, &hash)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", User{}, err
	}

	select {
	case s.hashing <- struct{}{}:
	case <-ctx.Done():
		return "", User{}, ctx.Err()
	}
	ok, err := verifyPassword(hash, password)
	<-s.hashing
	if err != nil {
		return "", User{}, err
	}
	if !ok || user.ID == 0 {
		return "", User{}, ErrInvalidLogin
	}

	raw := make([]byte, 32)
	rand.Read(raw) //nolint:errcheck // never fails, see crypto/rand
	token := base64.RawURLEncoding.EncodeToString(raw)

	now := s.now().UTC()
	// The hash condition covers a password change since the check above.
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO sessions (token_hash, user_id, created_at, last_seen_at, expires_at, user_agent)
		SELECT ?, id, ?, ?, ?, ? FROM users WHERE id = ? AND password_hash = ?`,
		hashToken(token), now.Format(timeFormat), now.Format(timeFormat),
		now.Add(SessionLifetime).Format(timeFormat), truncate(userAgent, maxUserAgent), user.ID, hash)
	if err != nil {
		return "", User{}, err
	}
	if err := expectRow(res, ErrInvalidLogin); err != nil {
		return "", User{}, err
	}
	s.limiter.succeeded(name, ip)
	return token, user, nil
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
		hash, now.Format(timeFormat)).Scan(&user.ID, &user.Name, &lastSeen)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, false, ErrNoSession
	}
	if err != nil {
		return User{}, false, err
	}
	if lastSeen > now.Add(-refreshInterval).Format(timeFormat) {
		return user, false, nil
	}
	_, err = s.db.ExecContext(ctx,
		`UPDATE sessions SET last_seen_at = ?, expires_at = ? WHERE token_hash = ?`,
		now.Format(timeFormat), now.Add(SessionLifetime).Format(timeFormat), hash)
	if err != nil {
		return User{}, false, err
	}
	return user, true, nil
}

// Logout ends the session. An unknown token is not an error.
func (s *Service) Logout(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hashToken(token))
	return err
}

// Cleanup deletes expired sessions and forgotten login failures.
func (s *Service) Cleanup(ctx context.Context) error {
	s.limiter.prune()
	_, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, s.now().UTC().Format(timeFormat))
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

func expectRow(res sql.Result, missing error) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return missing
	}
	return nil
}
