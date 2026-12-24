package auth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/netip"
	"time"

	"github.com/juggle55/scrinium/internal/db"
)

const (
	// BrowserLifetime is how long a browser is known after a login. No cookie
	// lives longer.
	BrowserLifetime = 400 * 24 * time.Hour
	// confirmTime is how long a user does not have to prove again who they are.
	confirmTime = 5 * time.Minute
)

// ErrConfirm means that the user has to prove first who they are.
var ErrConfirm = errors.New("the user has to confirm who they are")

// ErrNoLogin means that a session in the list does not exist any more. That of the
// user who asks does: see ErrNoSession.
var ErrNoLogin = errors.New("no such login")

// Method is how someone has logged in.
type Method string

const (
	ByPassword Method = "password"
	ByPasskey  Method = "passkey"
)

// Client is where a login comes from.
type Client struct {
	IP        netip.Addr
	UserAgent string
	Browser   string // the token from an earlier login, or empty
}

// Session is a new login.
type Session struct {
	Token string // for the cookie. It cannot be recovered from the database
	ID    int64
	User  User
	// Browser is the token by which the browser is known from now on. New means
	// that the user has not logged in with it before.
	Browser string
	New     bool
}

func newToken() string {
	raw := make([]byte, 32)
	rand.Read(raw) //nolint:errcheck // never fails, see crypto/rand
	return base64.RawURLEncoding.EncodeToString(raw)
}

// start creates a session. confirmed means that the user does not have to prove
// again who they are for a while.
func (s *Service) start(ctx context.Context, tx *sql.Tx, user User, method Method, confirmed bool, c Client) (Session, error) {
	out := Session{Token: newToken(), User: user, Browser: c.Browser}
	now := s.now().UTC()
	at := ""
	if confirmed {
		at = db.Timestamp(now)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO sessions (token_hash, user_id, created_at, last_seen_at, expires_at, user_agent, method, confirmed_at)
		VALUES (?1, ?2, ?3, ?3, ?4, ?5, ?6, ?7) RETURNING id`,
		hashToken(out.Token), user.ID, db.Timestamp(now), db.Timestamp(now.Add(SessionLifetime)), truncate(c.UserAgent, maxUserAgent), method, at).Scan(&out.ID); err != nil {
		return out, err
	}

	// A token that Scrinium has not given out itself counts for nothing. Several
	// users of a browser share one.
	var given bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM browsers WHERE token_hash = ?1),
		NOT EXISTS (SELECT 1 FROM browsers WHERE token_hash = ?1 AND user_id = ?2)`, hashToken(c.Browser), user.ID).Scan(&given, &out.New); err != nil {
		return out, err
	}
	if !given {
		out.Browser = newToken()
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO browsers (user_id, token_hash, last_login) VALUES (?, ?, ?)
		ON CONFLICT DO UPDATE SET last_login = excluded.last_login`, user.ID, hashToken(out.Browser), db.Timestamp(now))
	return out, err
}

// Login is a session as shown to its user.
type Login struct {
	ID         int64  `json:"id"`
	UserAgent  string `json:"userAgent"`
	CreatedAt  string `json:"createdAt"`
	LastSeenAt string `json:"lastSeenAt"` // to the hour
	Method     Method `json:"method"`
	// Current is the login of the browser that asks.
	Current bool `json:"current"`
	// DeviceID is set if the browser gets notifications, and DeviceName is what
	// it has called itself then.
	DeviceID   int64  `json:"deviceId,omitempty"`
	DeviceName string `json:"deviceName,omitempty"`
}

// Logins lists where a user is logged in, the current one first, then the last
// used.
func (s *Service) Logins(ctx context.Context, userID, currentID int64) ([]Login, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT s.id, s.user_agent, s.created_at, s.last_seen_at, s.method, s.id = ?1 AS current, COALESCE(d.id, 0), COALESCE(d.name, '')
		FROM sessions AS s LEFT JOIN push_devices AS d ON d.session_id = s.id
		WHERE s.user_id = ?2 AND s.expires_at > ?3 ORDER BY current DESC, s.last_seen_at DESC, s.id DESC`,
		currentID, userID, db.Timestamp(s.now()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Login{}
	for rows.Next() {
		var l Login
		if err := rows.Scan(&l.ID, &l.UserAgent, &l.CreatedAt, &l.LastSeenAt, &l.Method, &l.Current, &l.DeviceID, &l.DeviceName); err != nil {
			return nil, err
		}
		list = append(list, l)
	}
	return list, rows.Err()
}

// EndLogin ends one session of a user.
func (s *Service) EndLogin(ctx context.Context, userID, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE id = ? AND user_id = ?`, id, userID)
	return expectRow(ErrNoLogin, res, err)
}

// EndOthers ends all sessions of a user but one, and returns their ids.
func (s *Service) EndOthers(ctx context.Context, userID, currentID int64) (ids []int64, err error) {
	rows, err := s.db.QueryContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND id <> ? RETURNING id`, userID, currentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// ConfirmPassword notes that the user of a session has just entered their
// password. Guessing is as slow as at the login.
func (s *Service) ConfirmPassword(ctx context.Context, userID, sessionID int64, password string, ip netip.Addr) error {
	var name string
	if err := s.db.QueryRowContext(ctx, `SELECT name FROM users WHERE id = ?`, userID).Scan(&name); err != nil {
		return err
	}
	if _, _, err := s.checkPassword(ctx, name, password, ip); err != nil {
		return err
	}
	s.limiter.succeeded(name, ip)
	return s.confirmed(ctx, s.db, userID, sessionID)
}

type execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func (s *Service) confirmed(ctx context.Context, q execer, userID, sessionID int64) error {
	res, err := q.ExecContext(ctx, `UPDATE sessions SET confirmed_at = ? WHERE id = ? AND user_id = ?`, db.Timestamp(s.now()), sessionID, userID)
	return expectRow(ErrNoSession, res, err)
}

// NeedConfirmed returns ErrConfirm unless the user of a session has proven a
// moment ago who they are.
func (s *Service) NeedConfirmed(ctx context.Context, userID, sessionID int64) error {
	var at string
	err := s.db.QueryRowContext(ctx, `SELECT confirmed_at FROM sessions WHERE id = ? AND user_id = ?`, sessionID, userID).Scan(&at)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNoSession
	}
	if err == nil && at < db.Timestamp(s.now().Add(-confirmTime)) {
		return ErrConfirm
	}
	return err
}
