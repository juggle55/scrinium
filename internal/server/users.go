package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/backup"
	"github.com/juggle55/scrinium/internal/phrase"
)

// requireAdmin answers 403 unless the user manages the others. It comes after
// requireSession.
func requireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !currentUser(r.Context()).Admin {
			writeError(w, http.StatusForbidden, phrase.OnlyAdministrators.Say())
			return
		}
		next.ServeHTTP(w, r)
	})
}

// endSessions tells open pages that their sessions are over.
func (s *server) endSessions(owner int64, ids []int64) {
	for _, id := range ids {
		s.opts.Events.EndSession(owner, id)
	}
	s.opts.PGP.Lock(ids...)
}

// --- what administrators do --------------------------------------------------------
//
// The ids here are those of users, so internal/access has no say: it decides about
// what users have, where administrators may do no more than anyone else. Whoever gets
// here has passed requireAdmin.

// userList is every user, and why nobody can be invited.
type userList struct {
	Users []auth.UserEntry `json:"users"`
	// NoInvitations is missing if there can be invitations.
	NoInvitations phrase.Text `json:"noInvitations,omitempty"`
}

func (s *server) listUsers(ctx context.Context, _ none) (out userList, err error) {
	if s.opts.PublicURL == "" {
		_, out.NoInvitations = explain(auth.ErrNoAddress)
	}
	out.Users, err = s.opts.Auth.Users(ctx)
	return out, err
}

// userInvitation is shown once: Scrinium does not know the link afterwards.
type userInvitation struct {
	Link      string `json:"link"`
	ExpiresAt string `json:"expiresAt"`
}

func (s *server) link(i *auth.Invitation) *userInvitation {
	if i == nil {
		return nil
	}
	return &userInvitation{i.Link(s.opts.PublicURL), i.ExpiresAt}
}

// passwordOrInvitation checks what an administrator has chosen: a password, or none
// for an invitation. Then the result is empty.
func (s *server) passwordOrInvitation(password *string) (string, error) {
	if password != nil {
		return *password, auth.ValidatePassword(*password)
	}
	if s.opts.PublicURL == "" {
		return "", auth.ErrNoAddress
	}
	return "", nil
}

// newUser is someone who gets access. Without a password, they get an invitation.
type newUser struct {
	Name     string  `json:"name"`
	Admin    bool    `json:"admin"`
	Password *string `json:"password,omitempty"`
}

// createdUser has the invitation if there was no password.
type createdUser struct {
	ID         int64           `json:"id"`
	Invitation *userInvitation `json:"invitation,omitempty"`
}

// createUser adds a user. For an administrator, status 403 can ask for a
// confirmation, see confirm.
func (s *server) createUser(ctx context.Context, in with[newUser]) (out createdUser, err error) {
	password, err := s.passwordOrInvitation(in.Body.Password)
	if err == nil && in.Body.Admin {
		_, err = s.confirmed(ctx)
	}
	if err != nil {
		return out, err
	}
	id, invitation, err := s.opts.Auth.Create(ctx, auth.NewUser{Name: in.Body.Name, Password: password, Admin: in.Body.Admin, By: userID(ctx)})
	return createdUser{id, s.link(invitation)}, err
}

// inviteUser makes a new invitation, for someone who has lost theirs. It ends no
// session before it is used. Whoever has the link can log in as the user, so status
// 403 can ask for a confirmation, see confirm.
func (s *server) inviteUser(ctx context.Context, in byID) (userInvitation, error) {
	if _, err := s.passwordOrInvitation(nil); err != nil {
		return userInvitation{}, err
	}
	if _, err := s.confirmed(ctx); err != nil {
		return userInvitation{}, err
	}
	invitation, err := s.opts.Auth.Invite(ctx, in.ID, userID(ctx))
	return found(s.link(invitation), err)
}

// passwordReset replaces a password. Without a new one, the user gets an invitation.
type passwordReset struct {
	Password *string `json:"password,omitempty"`
	// RemovePasskeys is for a lost device. Otherwise they keep working.
	RemovePasskeys bool `json:"removePasskeys"`
	// RemoveSecondFactor is for a lost phone, too, if there are no recovery codes any more.
	RemoveSecondFactor bool `json:"removeSecondFactor"`
}

// passwordResetDone has the invitation if there was no password.
type passwordResetDone struct {
	Invitation *userInvitation `json:"invitation,omitempty"`
}

// resetPassword also logs the user out everywhere. Status 403 can ask for a
// confirmation, see confirm.
func (s *server) resetPassword(ctx context.Context, in byIDWith[passwordReset]) (out passwordResetDone, err error) {
	password, err := s.passwordOrInvitation(in.Body.Password)
	if err == nil {
		_, err = s.confirmed(ctx)
	}
	if err != nil {
		return out, err
	}
	ended, invitation, err := s.opts.Auth.ResetPassword(ctx, in.ID, auth.Reset{
		Password: password, RemovePasskeys: in.Body.RemovePasskeys, RemoveSecondFactor: in.Body.RemoveSecondFactor, By: userID(ctx),
	})
	if err != nil {
		return out, err
	}
	s.endSessions(in.ID, ended)
	return passwordResetDone{s.link(invitation)}, nil
}

type userLock struct {
	Locked bool `json:"locked"`
}

// lockUser ends all logins of a user and allows no new ones, or takes that back.
func (s *server) lockUser(ctx context.Context, in byIDWith[userLock]) error {
	if !in.Body.Locked {
		return s.opts.Auth.Unlock(ctx, in.ID)
	}
	ended, err := s.opts.Auth.Lock(ctx, in.ID)
	if err == nil {
		s.endSessions(in.ID, ended)
	}
	return err
}

type userRole struct {
	Admin bool `json:"admin"`
}

// setAdmin makes someone an administrator, or takes it back. For the first, status
// 403 can ask for a confirmation, see confirm.
func (s *server) setAdmin(ctx context.Context, in byIDWith[userRole]) error {
	if in.Body.Admin {
		if _, err := s.confirmed(ctx); err != nil {
			return err
		}
	}
	return s.opts.Auth.SetAdmin(ctx, in.ID, in.Body.Admin)
}

// deletedUser says what is left elsewhere.
type deletedUser struct {
	Notice phrase.Text `json:"notice"`
}

// deleteUser removes everything that Scrinium has of a user. Status 403 can ask for a
// confirmation, see confirm.
func (s *server) deleteUser(ctx context.Context, in byID) (out deletedUser, err error) {
	if _, err := s.confirmed(ctx); err != nil {
		return out, err
	}
	// Whoever had something of them has to notice that it is gone.
	grantees, err := s.opts.Shares.GranteesOf(ctx, in.ID)
	if err != nil {
		return out, err
	}
	var had auth.Deleted
	if err := s.opts.Sync.RemoveUser(in.ID, func() (accounts []int64, err error) {
		had, err = s.opts.Auth.Delete(ctx, in.ID)
		return had.Accounts, err
	}); err != nil {
		return out, err
	}
	// From here on it is only about what is in memory. None of it can come back: what
	// a request that is still running wants to store belongs to nobody any more, and
	// no other user gets the same id.
	s.endSessions(in.ID, had.Sessions)
	s.sharesChanged(grantees...)
	for _, account := range had.Accounts {
		s.opts.Send.AccountChanged(in.ID, account)
	}
	s.opts.DAVSync.Forget(in.ID)
	s.opts.Transfer.Forget(in.ID)
	s.opts.Unsubscribe.Forget(in.ID)
	s.opts.CalendarEditor.Forget(in.ID)
	s.opts.TaskEditor.Forget(in.ID)
	s.opts.Feeds.Forget(in.ID)
	s.opts.PGP.Forget(in.ID)
	s.opts.ContactsEditor.Forget(in.ID)
	s.opts.Events.Forget(in.ID) // the last one, as the others announce something
	return deletedUser{phrase.UserDeleted.Say()}, nil
}

// --- one's own password --------------------------------------------------------------

type passwordChange struct {
	Old string `json:"old"`
	New string `json:"new"`
}

// changePassword is for users themselves. It ends all their other logins.
func (s *server) changePassword(ctx context.Context, in with[passwordChange]) error {
	session, owner, err := s.session(ctx)
	if err != nil {
		return err
	}
	c := s.client(ctx)
	ended, err := s.opts.Auth.ChangePassword(ctx, owner, session, in.Body.Old, in.Body.New, c.IP, c.Browser)
	if err != nil {
		return err
	}
	s.endSessions(owner, ended)
	s.loginsChanged(owner)
	return nil
}

// --- using an invitation ---------------------------------------------------------------

type invitationToken struct {
	Token string `json:"token"`
}

// invitedUser is who an invitation is for.
type invitedUser struct {
	Name string `json:"name"`
}

// readUserInvitation returns the name for the page on which a password is chosen. The
// invitation stays as it is.
func (s *server) readUserInvitation(ctx context.Context, in with[invitationToken]) (invitedUser, error) {
	user, err := s.opts.Auth.Invited(ctx, in.Body.Token, s.clientIP(requestOf(ctx)))
	return invitedUser{user.Name}, s.invitationError(ctx, err)
}

// chosenPassword is what someone answers to an invitation to Scrinium.
type chosenPassword struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

// acceptUserInvitation sets the password and logs in. Someone with a second factor needs a code, too.
func (s *server) acceptUserInvitation(ctx context.Context, in with[chosenPassword]) (out loginAnswer, err error) {
	session, ended, err := s.opts.Auth.AcceptInvitation(ctx, in.Body.Token, in.Body.Password, s.client(ctx))
	if err != nil {
		return out, s.invitationError(ctx, err)
	}
	s.endSessions(session.User.ID, ended)
	return s.answerLogin(ctx, session), nil
}

// invitationError notes where someone tries links. The token stays out of the log.
func (s *server) invitationError(ctx context.Context, err error) error {
	if errors.Is(err, auth.ErrInvitation) {
		slog.Warn("failed invitation", "ip", s.clientIP(requestOf(ctx)))
	}
	return err
}

// getBackups says when the last backup was made. The backups themselves are not for the
// browser: an open session would be enough to take everything of everybody.
func (s *server) getBackups(context.Context, none) (backup.State, error) {
	return s.opts.Backups.State(), nil
}
