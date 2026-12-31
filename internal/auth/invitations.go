package auth

import (
	"context"
	"database/sql"
	"errors"
	"net/netip"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/auth/queries"
	"github.com/juggle55/scrinium/internal/db"
)

// InvitationTime is how long an invitation can be used.
const InvitationTime = 7 * 24 * time.Hour

var (
	// ErrInvitation means that an invitation has ended, was replaced or never
	// existed. It does not say which.
	ErrInvitation = errors.New("the invitation is not valid")
	// ErrNoAddress means that a link would lead nowhere.
	ErrNoAddress = errors.New("invitations need SCRINIUM_PUBLIC_URL, the address that users open")
)

// Invitation lets a user choose a password, once.
type Invitation struct {
	Token     string // for the link. It cannot be recovered from the database
	ExpiresAt string
}

// Link is what the user opens. The browser does not send what is after the #, so
// the token gets into no log on the way.
func (i Invitation) Link(publicURL string) string {
	return strings.TrimSuffix(publicURL, "/") + "/invite#" + i.Token
}

// Invite makes an invitation for a user who exists. An earlier one ends. Their
// password and their sessions stay until it is used.
func (s *Service) Invite(ctx context.Context, id, by int64) (invitation *Invitation, err error) {
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		if _, err := q.UserName(ctx, id); errors.Is(err, sql.ErrNoRows) {
			return ErrUserNotFound
		} else if err != nil {
			return err
		}
		invitation, err = s.invite(ctx, q, id, by)
		return err
	})
	return invitation, err
}

// invite stores a new invitation. by is an administrator, or 0 for the command line.
func (s *Service) invite(ctx context.Context, q *queries.Queries, id, by int64) (*Invitation, error) {
	now := s.now()
	i := Invitation{Token: newToken(), ExpiresAt: db.Timestamp(now.Add(InvitationTime))}
	return &i, q.PutInvitation(ctx, queries.PutInvitationParams{
		UserID: id, TokenHash: hashToken(i.Token), CreatedBy: sql.NullInt64{Int64: by, Valid: by != 0},
		CreatedAt: db.Timestamp(now), ExpiresAt: i.ExpiresAt,
	})
}

// Invited returns who an invitation is for. ErrLocked is only for those who have a
// valid one. Wrong tokens count as failed logins of an address.
func (s *Service) Invited(ctx context.Context, token string, ip netip.Addr) (User, error) {
	if wait := s.limiter.beginAddress(ip); wait > 0 {
		return User{}, &RateLimitedError{RetryAfter: wait}
	}
	user, err := s.invited(ctx, s.q, token)
	if err == nil || errors.Is(err, ErrLocked) {
		s.limiter.succeededAddress(ip)
	}
	return user, err
}

func (s *Service) invited(ctx context.Context, q *queries.Queries, token string) (User, error) {
	found, err := q.OpenInvitation(ctx, queries.OpenInvitationParams{TokenHash: hashToken(token), Now: db.Timestamp(s.now())})
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return User{}, ErrInvitation
	case err != nil:
		return User{}, err
	case found.Locked:
		return User{}, ErrLocked
	}
	return User{ID: found.ID, Name: found.Name, Admin: found.Admin}, nil
}

// AcceptInvitation sets the password that a user has chosen, and logs them in. It
// ends all sessions from before, whose ids it returns. With a second factor, it returns a
// ticket, as Login does: whoever has the link does not have the app.
func (s *Service) AcceptInvitation(ctx context.Context, token, password string, c Client) (out Session, ended []int64, err error) {
	if _, err := s.Invited(ctx, token, c.IP); err != nil {
		return out, nil, err
	}
	if err := ValidatePassword(password); err != nil {
		return out, nil, err
	}
	hash, err := s.newHash(ctx, password)
	if err != nil {
		return out, nil, err
	}
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		user, err := s.invited(ctx, q, token) // someone may have been faster
		if err != nil {
			return err
		}
		if err := q.UseInvitation(ctx, queries.UseInvitationParams{UsedAt: db.Timestamp(s.now()), UserID: user.ID}); err != nil {
			return err
		}
		if err := s.putPassword(ctx, q, user.ID, hash); err != nil {
			return err
		}
		if ended, err = endAll(ctx, q, user.ID); err != nil {
			return err
		}
		// They have chosen the password a moment ago, so nobody has to ask for it.
		out, err = s.startOrAsk(ctx, q, user, proof{method: ByPassword, confirmed: true}, hash, c)
		return err
	})
	if err != nil {
		return Session{}, nil, err
	}
	return out, ended, nil
}
