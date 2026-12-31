package auth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"net/netip"
	"time"

	"github.com/juggle55/scrinium/internal/auth/queries"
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
	// Ticket is all there is, apart from User, if a code is still needed. There is no session yet, see LoginCode.
	Ticket string
}

// proof is how someone has proven who they are.
type proof struct {
	method Method
	code   bool // from the second factor
	// confirmed means that the user does not have to prove it again for a while.
	confirmed bool
}

func newToken() string {
	raw := make([]byte, 32)
	rand.Read(raw) //nolint:errcheck // never fails, see crypto/rand
	return base64.RawURLEncoding.EncodeToString(raw)
}

// startOrAsk is start for a password, whose hash is given. If a code is needed, too, it returns a ticket.
func (s *Service) startOrAsk(ctx context.Context, q *queries.Queries, user User, p proof, hash string, c Client) (out Session, err error) {
	out, err = s.start(ctx, q, user, p, c)
	if errors.Is(err, ErrCodeNeeded) {
		ticket := s.halfway.give(ipKey(c.IP), halfway{user.ID, user.Name, hash})
		return Session{User: user, Ticket: base64.RawURLEncoding.EncodeToString(ticket)}, nil
	}
	return out, err
}

// start creates a session, for someone who has proven who they are. It is the only
// place that does, so this is where locked users are refused, and passwords without the
// code that they need.
func (s *Service) start(ctx context.Context, q *queries.Queries, user User, p proof, c Client) (out Session, err error) {
	if p.method == ByPassword && !p.code {
		if has, err := q.HasSecondFactor(ctx, user.ID); err != nil {
			return out, err
		} else if has {
			return out, ErrCodeNeeded
		}
	}
	if locked, err := q.IsLocked(ctx, user.ID); err != nil {
		return out, err
	} else if locked {
		return out, ErrLocked
	}
	out = Session{Token: newToken(), User: user, Browser: c.Browser}
	now := s.now().UTC()
	at := ""
	if p.confirmed {
		at = db.Timestamp(now)
	}
	if out.ID, err = q.AddSession(ctx, queries.AddSessionParams{
		TokenHash: hashToken(out.Token), UserID: user.ID, Now: db.Timestamp(now), ExpiresAt: db.Timestamp(now.Add(SessionLifetime)),
		UserAgent: truncate(c.UserAgent, maxUserAgent), Method: string(p.method), ConfirmedAt: at,
	}); err != nil {
		return out, err
	}

	// A token that Scrinium has not given out itself counts for nothing. Several
	// users of a browser share one.
	browser, err := q.KnowsBrowser(ctx, queries.KnowsBrowserParams{TokenHash: hashToken(c.Browser), UserID: user.ID})
	if err != nil {
		return out, err
	}
	out.New = browser.New
	if !browser.Given {
		out.Browser = newToken()
	}
	return out, q.RememberBrowser(ctx, queries.RememberBrowserParams{UserID: user.ID, TokenHash: hashToken(out.Browser), LastLogin: db.Timestamp(now)})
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
	found, err := s.q.Logins(ctx, queries.LoginsParams{CurrentID: currentID, UserID: userID, Now: db.Timestamp(s.now())})
	if err != nil {
		return nil, err
	}
	list := []Login{}
	for _, l := range found {
		list = append(list, Login{
			ID: l.ID, UserAgent: l.UserAgent, CreatedAt: l.CreatedAt, LastSeenAt: l.LastSeenAt, Method: Method(l.Method),
			Current: l.Current, DeviceID: l.DeviceID, DeviceName: l.DeviceName,
		})
	}
	return list, nil
}

// EndLogin ends one session of a user.
func (s *Service) EndLogin(ctx context.Context, userID, id int64) error {
	n, err := s.q.EndLogin(ctx, queries.EndLoginParams{ID: id, UserID: userID})
	return expectRow(ErrNoLogin, n, err)
}

// EndOthers ends all sessions of a user but one, and returns their ids.
func (s *Service) EndOthers(ctx context.Context, userID, currentID int64) ([]int64, error) {
	return s.q.EndOthers(ctx, queries.EndOthersParams{UserID: userID, CurrentID: currentID})
}

// ConfirmPassword notes that the user of a session has just entered their
// password, and a code if they have a second factor. Guessing is as slow as at the login.
func (s *Service) ConfirmPassword(ctx context.Context, userID, sessionID int64, password, code string, ip netip.Addr) error {
	name, err := s.q.UserName(ctx, userID)
	if err != nil {
		return err
	}
	if _, _, err := s.checkPassword(ctx, name, password, ip); err != nil {
		return err
	}
	s.limiter.succeeded(name, ip)
	if has, err := s.q.HasSecondFactor(ctx, userID); err != nil {
		return err
	} else if !has {
		return s.confirmed(ctx, s.q, userID, sessionID)
	}
	if code == "" {
		return ErrCodeNeeded
	}
	_, err = s.useCode(ctx, userID, code, ip, func(q *queries.Queries) error { return s.confirmed(ctx, q, userID, sessionID) })
	return err
}

func (s *Service) confirmed(ctx context.Context, q *queries.Queries, userID, sessionID int64) error {
	n, err := q.Confirm(ctx, queries.ConfirmParams{ConfirmedAt: db.Timestamp(s.now()), ID: sessionID, UserID: userID})
	return expectRow(ErrNoSession, n, err)
}

// NeedConfirmed returns ErrConfirm unless the user of a session has proven a
// moment ago who they are.
func (s *Service) NeedConfirmed(ctx context.Context, userID, sessionID int64) error {
	at, err := s.q.ConfirmedAt(ctx, queries.ConfirmedAtParams{ID: sessionID, UserID: userID})
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNoSession
	}
	if err == nil && at < db.Timestamp(s.now().Add(-confirmTime)) {
		return ErrConfirm
	}
	return err
}
