package server

import (
	"context"
	"net/http"
	"net/url"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/webauthn"
)

// otherAddress means that passkeys only work at the configured address.
type otherAddress struct{ address string }

func (e *otherAddress) Error() string { return "passkeys only work at " + e.address }

// party is Scrinium as passkeys see it: the configured address, otherwise that of
// the page. Its host was compared with that of the request, see checkOrigin.
func (s *server) party(r *http.Request) (webauthn.Party, error) {
	if s.opts.PublicURL == "" {
		return webauthn.NewParty(r.Header.Get("Origin"))
	}
	if u, err := url.Parse(s.opts.PublicURL); err != nil || !sameHost(u, r.Host) {
		return webauthn.Party{}, &otherAddress{s.opts.PublicURL}
	}
	return webauthn.NewParty(s.opts.PublicURL)
}

// loginsChanged makes open settings load the lists again.
func (s *server) loginsChanged(userID int64) {
	s.opts.Events.Publish(userID, events.Event{Type: events.TypeLoginsChanged, Data: struct{}{}})
}

// --- logging in ------------------------------------------------------------------

// askPasskey begins a login with a passkey.
func (s *server) askPasskey(ctx context.Context, _ none) (req auth.PasskeyRequest, err error) {
	party, err := s.party(requestOf(ctx))
	if err != nil {
		return req, err
	}
	return s.opts.Auth.AskPasskey(party, s.clientIP(requestOf(ctx))), nil
}

// passkeyLogin is the answer to a login with a passkey.
type passkeyLogin struct {
	User auth.User `json:"user"`
	// Copied means that there may be a copy of the passkey.
	Copied bool `json:"copied"`
}

func (s *server) loginPasskey(ctx context.Context, in with[webauthn.Assertion]) (out passkeyLogin, err error) {
	session, copied, err := s.opts.Auth.LoginPasskey(ctx, in.Body, s.client(ctx))
	if err != nil {
		return out, s.loginError(ctx, err, phrase.WrongPasskey)
	}
	s.loggedIn(ctx, session)
	return passkeyLogin{session.User, copied}, nil
}

// --- proving again who one is ------------------------------------------------------

// askConfirmation begins a confirmation with a passkey.
func (s *server) askConfirmation(ctx context.Context, _ none) (req auth.PasskeyRequest, err error) {
	party, err := s.party(requestOf(ctx))
	if err != nil {
		return req, err
	}
	return s.opts.Auth.AskConfirmation(ctx, userID(ctx), party)
}

// confirmation has a password or a passkey.
type confirmation struct {
	Password string `json:"password,omitempty"`
	// Code belongs to the password, for users with a second factor.
	Code    string              `json:"code,omitempty"`
	Passkey *webauthn.Assertion `json:"passkey,omitempty"`
}

// confirm proves with a password or a passkey who the user is. It counts for five
// minutes.
func (s *server) confirm(ctx context.Context, in with[confirmation]) error {
	session, owner, err := s.session(ctx)
	switch {
	case err != nil:
		return err
	case in.Body.Passkey != nil:
		return s.opts.Auth.ConfirmPasskey(ctx, owner, session, *in.Body.Passkey)
	}
	err = s.opts.Auth.ConfirmPassword(ctx, owner, session, in.Body.Password, in.Body.Code, s.clientIP(requestOf(ctx)))
	s.tellAboutCodes(err)
	return err
}

// confirmed returns the user, who has to have proven a moment ago who they are.
func (s *server) confirmed(ctx context.Context) (owner int64, err error) {
	session, owner, err := s.session(ctx)
	if err == nil {
		err = s.opts.Auth.NeedConfirmed(ctx, owner, session)
	}
	return owner, err
}

// --- the passkeys of a user --------------------------------------------------------

// passkeySettings are the passkeys of a user, and why there cannot be any.
type passkeySettings struct {
	Passkeys []auth.Passkey `json:"passkeys"`
	Problem  phrase.Text    `json:"problem,omitempty"`
}

func (s *server) listPasskeys(ctx context.Context, _ none) (out passkeySettings, err error) {
	// Browsers send no Origin with GET. Whether there is https, the page knows.
	asked := requestOf(ctx).Clone(ctx)
	asked.Header.Set("Origin", "https://"+asked.Host)
	party, err := s.party(asked)
	if err != nil {
		_, out.Problem = explain(err)
	}
	out.Passkeys, err = s.opts.Auth.Passkeys(ctx, userID(ctx), party)
	return out, err
}

// askNewPasskey begins to add a passkey. Status 403 asks for a confirmation, see
// confirm.
func (s *server) askNewPasskey(ctx context.Context, _ none) (req auth.NewPasskeyRequest, err error) {
	party, err := s.party(requestOf(ctx))
	if err != nil {
		return req, err
	}
	owner, err := s.confirmed(ctx)
	if err != nil {
		return req, err
	}
	return s.opts.Auth.AskNewPasskey(ctx, owner, party)
}

// newPasskey is a passkey that the browser has made.
type newPasskey struct {
	Name    string                `json:"name"`
	Passkey webauthn.Registration `json:"passkey"`
}

// addPasskey stores a passkey. Status 403 asks for a confirmation, see confirm.
func (s *server) addPasskey(ctx context.Context, in with[newPasskey]) error {
	owner, err := s.confirmed(ctx)
	if err == nil {
		err = s.opts.Auth.AddPasskey(ctx, owner, in.Body.Name, in.Body.Passkey)
	}
	if err == nil {
		s.loginsChanged(owner)
	}
	return err
}

type passkeyName struct {
	Name string `json:"name"`
}

func (s *server) renamePasskey(ctx context.Context, in byIDWith[passkeyName]) error {
	g, err := s.may(ctx, access.Write, access.Passkey, in.ID)
	if err == nil {
		err = s.opts.Auth.RenamePasskey(ctx, g.Owner, in.ID, in.Body.Name)
	}
	if err == nil {
		s.loginsChanged(g.Owner)
	}
	return err
}

// deletePasskey removes a passkey. Status 403 asks for a confirmation, see confirm.
func (s *server) deletePasskey(ctx context.Context, in byID) error {
	g, err := s.may(ctx, access.Write, access.Passkey, in.ID)
	if err == nil {
		_, err = s.confirmed(ctx)
	}
	if err == nil {
		err = s.opts.Auth.DeletePasskey(ctx, g.Owner, in.ID)
	}
	if err == nil {
		s.loginsChanged(g.Owner)
	}
	return err
}

// --- where a user is logged in -------------------------------------------------------

func (s *server) listLogins(ctx context.Context, _ none) ([]auth.Login, error) {
	session, owner, err := s.session(ctx)
	if err != nil {
		return nil, err
	}
	return s.opts.Auth.Logins(ctx, owner, session)
}

func (s *server) endLogin(ctx context.Context, in byID) error {
	g, err := s.may(ctx, access.Write, access.Session, in.ID)
	if err == nil {
		err = s.opts.Auth.EndLogin(ctx, g.Owner, in.ID)
	}
	if err == nil {
		s.opts.Events.EndSession(g.Owner, in.ID)
		s.opts.PGP.Lock(in.ID)
		s.loginsChanged(g.Owner)
	}
	return err
}

// endOtherLogins logs out all browsers but the one that asks.
func (s *server) endOtherLogins(ctx context.Context, _ none) error {
	session, owner, err := s.session(ctx)
	if err != nil {
		return err
	}
	ended, err := s.opts.Auth.EndOthers(ctx, owner, session)
	s.endSessions(owner, ended)
	if err == nil {
		s.loginsChanged(owner)
	}
	return err
}
