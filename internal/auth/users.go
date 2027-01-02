package auth

import (
	"context"
	"database/sql"
	"errors"
	"net/netip"

	"github.com/juggle55/scrinium/internal/auth/queries"
	"github.com/juggle55/scrinium/internal/db"
)

// This file is what administrators do with users, in the browser and on the command
// line, and what users do with their own password. Who may do it is up to the
// caller.

// ErrLastAdmin means that nobody would be left who can manage users.
var ErrLastAdmin = errors.New("this is the last administrator who can log in, make someone else an administrator first")

// UserEntry is a user as administrators see them. It says nothing about what they
// have in Scrinium.
type UserEntry struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Admin  bool   `json:"admin"`
	Locked bool   `json:"locked"`
	// LastSeenAt is empty if they are logged in nowhere. To the hour.
	LastSeenAt string `json:"lastSeenAt"`
	// InvitedUntil is when their invitation ends. It is empty without an open one.
	InvitedUntil string `json:"invitedUntil"`
	// LastAdmin means that they have to stay an administrator who can log in, because
	// there is no other one.
	LastAdmin bool `json:"lastAdmin"`
	// SecondFactor means that they need a code after the password.
	SecondFactor bool `json:"secondFactor"`
}

// Users lists all users by name.
func (s *Service) Users(ctx context.Context) ([]UserEntry, error) {
	found, err := s.q.Users(ctx, db.At(s.now()))
	if err != nil {
		return nil, err
	}
	list := []UserEntry{}
	for _, u := range found {
		list = append(list, UserEntry{u.ID, u.Name, u.Admin, u.Locked, db.OrNone(u.LastSeenAt).String(), db.OrNone(u.InvitedUntil).String(), u.LastAdmin, u.SecondFactor})
	}
	return list, nil
}

// UserID finds a user by name.
func (s *Service) UserID(ctx context.Context, name string) (int64, error) {
	found, err := s.q.UserByName(ctx, name)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrUserNotFound
	}
	return found.ID, err
}

// NewUser is someone who gets access to Scrinium.
type NewUser struct {
	Name string
	// Password is empty for someone who gets an invitation instead.
	Password string
	Admin    bool // the first user is one in any case
	By       int64
}

// Create adds a user. The invitation is nil if there is a password.
func (s *Service) Create(ctx context.Context, n NewUser) (id int64, invitation *Invitation, err error) {
	if err := ValidateName(n.Name); err != nil {
		return 0, nil, err
	}
	hash, err := s.newHash(ctx, n.Password)
	if err != nil {
		return 0, nil, err
	}
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) (err error) {
		q := s.q.WithTx(tx)
		id, err = q.AddUser(ctx, queries.AddUserParams{Name: n.Name, PasswordHash: hash, Admin: n.Admin})
		if errors.Is(err, sql.ErrNoRows) {
			return ErrUserExists
		}
		if err == nil && hash == "" {
			invitation, err = s.invite(ctx, q, id, n.By)
		}
		return err
	})
	return id, invitation, err
}

// newHash is empty if there is no password, for users with an invitation.
func (s *Service) newHash(ctx context.Context, password string) (hash string, err error) {
	if password == "" {
		return "", nil
	}
	if err := ValidatePassword(password); err != nil {
		return "", err
	}
	err = s.inTurn(ctx, func() { hash = hashPassword(password) })
	return hash, err
}

// putPassword stores the hash of a new password, or none. An open invitation ends:
// it would let someone replace what was just chosen.
func (s *Service) putPassword(ctx context.Context, q *queries.Queries, id int64, hash string) error {
	n, err := q.SetPassword(ctx, queries.SetPasswordParams{PasswordHash: hash, UpdatedAt: db.At(s.now()), ID: id})
	if err := expectRow(ErrUserNotFound, n, err); err != nil {
		return err
	}
	return q.WithdrawInvitation(ctx, id)
}

// endAll ends all logins of a user and returns their ids. Notifications end with
// them.
func endAll(ctx context.Context, q *queries.Queries, id int64) (ended []int64, err error) {
	// Whoever knew the password may have used a browser that counts as known.
	if err := q.ForgetBrowsers(ctx, queries.ForgetBrowsersParams{UserID: id, Keep: []byte{}}); err != nil {
		return nil, err
	}
	return q.EndOthers(ctx, queries.EndOthersParams{UserID: id})
}

// SetPassword changes a user's password and ends all their sessions. Passkeys
// and the second factor stay.
func (s *Service) SetPassword(ctx context.Context, name, password string) error {
	if err := ValidatePassword(password); err != nil {
		return err
	}
	id, err := s.UserID(ctx, name)
	if err != nil {
		return err
	}
	_, _, err = s.ResetPassword(ctx, id, Reset{Password: password})
	return err
}

// Reset is how to replace a password that the user has lost, or that someone else
// may know.
type Reset struct {
	// Password is empty for someone who gets an invitation instead. The old one does
	// not work any more in both cases.
	Password string
	// RemovePasskeys is for a lost device.
	RemovePasskeys bool
	// RemoveSecondFactor is for someone who has neither the app nor a recovery code any more.
	RemoveSecondFactor bool
	By                 int64
}

// ResetPassword changes a password and ends all sessions of the user, whose ids it
// returns. The invitation is nil if there is a password.
func (s *Service) ResetPassword(ctx context.Context, id int64, r Reset) (ended []int64, invitation *Invitation, err error) {
	hash, err := s.newHash(ctx, r.Password)
	if err != nil {
		return nil, nil, err
	}
	change := func(q *queries.Queries) (err error) {
		if err := s.putPassword(ctx, q, id, hash); err != nil {
			return err
		}
		if r.RemovePasskeys {
			if err := q.DeletePasskeys(ctx, id); err != nil {
				return err
			}
		}
		if r.RemoveSecondFactor {
			if err := removeSecondFactor(ctx, q, id); err != nil && !errors.Is(err, ErrNoFactor) {
				return err
			}
		}
		if hash == "" {
			if invitation, err = s.invite(ctx, q, id, r.By); err != nil {
				return err
			}
		}
		ended, err = endAll(ctx, q, id)
		return err
	}
	if hash == "" { // until the invitation is used
		err = s.unlessLast(ctx, id, change)
	} else {
		err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error { return change(s.q.WithTx(tx)) })
	}
	return ended, invitation, err
}

// ChangePassword is for users themselves, who need the old password. It ends all
// their other sessions, whose ids it returns. Guessing is as slow as at the login. It counts as a
// confirmation, but not with a second factor: it asks for no code.
func (s *Service) ChangePassword(ctx context.Context, userID, sessionID int64, old, password string, ip netip.Addr, browser string) (ended []int64, err error) {
	name, err := s.q.UserName(ctx, userID)
	if err != nil {
		return nil, err
	}
	_, checked, err := s.checkPassword(ctx, name, old, ip)
	if err != nil {
		return nil, err
	}
	s.limiter.succeeded(name, ip)
	if err := ValidatePassword(password); err != nil {
		return nil, err
	}
	hash, err := s.newHash(ctx, password)
	if err != nil {
		return nil, err
	}
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		// The session or the password may have ended since the check.
		has, err := q.HasSecondFactor(ctx, userID)
		if err != nil {
			return err
		}
		if !has {
			err = s.confirmed(ctx, q, userID, sessionID)
		} else if _, err = q.ConfirmedAt(ctx, queries.ConfirmedAtParams{ID: sessionID, UserID: userID}); errors.Is(err, sql.ErrNoRows) {
			err = ErrNoSession
		}
		if err != nil {
			return err
		}
		same, err := q.PasswordIsStill(ctx, queries.PasswordIsStillParams{ID: userID, PasswordHash: checked})
		if err != nil {
			return err
		}
		if !same {
			return ErrInvalidLogin
		}
		if err := s.putPassword(ctx, q, userID, hash); err != nil {
			return err
		}
		if err := q.ForgetBrowsers(ctx, queries.ForgetBrowsersParams{UserID: userID, Keep: hashToken(browser)}); err != nil {
			return err
		}
		ended, err = q.EndOthers(ctx, queries.EndOthersParams{UserID: userID, CurrentID: sessionID})
		return err
	})
	return ended, err
}

// unlessLast runs a change after which a user cannot manage others any more, unless
// nobody else could. Transactions have the lock for writing from their start, so two
// changes at once, also from the command line, cannot both see the other one's
// administrator.
func (s *Service) unlessLast(ctx context.Context, id int64, change func(q *queries.Queries) error) error {
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		if last, err := q.IsLastAdmin(ctx, id); err != nil {
			return err
		} else if last {
			return ErrLastAdmin
		}
		return change(q)
	})
}

// SetAdmin makes someone an administrator, or takes it back.
func (s *Service) SetAdmin(ctx context.Context, id int64, admin bool) error {
	set := func(q *queries.Queries) error {
		n, err := q.SetAdmin(ctx, queries.SetAdminParams{Admin: admin, UpdatedAt: db.At(s.now()), ID: id})
		return expectRow(ErrUserNotFound, n, err)
	}
	if admin {
		return set(s.q)
	}
	return s.unlessLast(ctx, id, set)
}

// Lock ends all sessions of a user, whose ids it returns, and lets them make no new
// ones. Everything they have stays, and their accounts are still synced.
func (s *Service) Lock(ctx context.Context, id int64) (ended []int64, err error) {
	err = s.unlessLast(ctx, id, func(q *queries.Queries) error {
		if err := s.setLocked(ctx, q, id, true); err != nil {
			return err
		}
		ended, err = q.EndOthers(ctx, queries.EndOthersParams{UserID: id})
		return err
	})
	return ended, err
}

// Unlock lets a user log in again.
func (s *Service) Unlock(ctx context.Context, id int64) error {
	return s.setLocked(ctx, s.q, id, false)
}

func (s *Service) setLocked(ctx context.Context, q *queries.Queries, id int64, locked bool) error {
	n, err := q.SetLocked(ctx, queries.SetLockedParams{Locked: locked, UpdatedAt: db.At(s.now()), ID: id})
	return expectRow(ErrUserNotFound, n, err)
}

// Deleted is what a deleted user had, for ending what still works with it.
type Deleted struct {
	Sessions []int64
	Accounts []int64 // for mail
}

// Delete removes a user and everything that Scrinium has of them. It does not know
// what is in memory elsewhere, such as the sync of their accounts.
func (s *Service) Delete(ctx context.Context, id int64) (had Deleted, err error) {
	err = s.unlessLast(ctx, id, func(q *queries.Queries) (err error) {
		if had.Sessions, err = q.EndOthers(ctx, queries.EndOthersParams{UserID: id}); err != nil {
			return err
		}
		if had.Accounts, err = q.AccountsOf(ctx, id); err != nil {
			return err
		}
		n, err := q.DeleteUser(ctx, id)
		return expectRow(ErrUserNotFound, n, err)
	})
	if err == nil {
		s.challenges.forget(func(c challenge) bool { return c.userID == id })
		s.halfway.forget(func(h halfway) bool { return h.userID == id })
		s.newFactors.forget(func(f newFactor) bool { return f.userID == id })
	}
	return had, err
}
