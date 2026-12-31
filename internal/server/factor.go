package server

import (
	"context"
	"errors"

	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/secrets"
)

// loginAnswer has one of both: the user, who is logged in now, or a ticket for the second step.
type loginAnswer struct {
	User *auth.User `json:"user,omitempty"`
	// Ticket goes back with a code. It works for five minutes.
	Ticket string `json:"ticket,omitempty"`
}

// answerLogin ends a login with a password, or asks for the code.
func (s *server) answerLogin(ctx context.Context, session auth.Session) loginAnswer {
	if session.Ticket != "" {
		return loginAnswer{Ticket: session.Ticket}
	}
	s.loggedIn(ctx, session)
	return loginAnswer{User: &session.User}
}

// loginWithCode is the second step of a login. The code is from an app, or a recovery code.
type loginWithCode struct {
	Ticket string `json:"ticket"`
	Code   string `json:"code"`
}

// codeLogin is the answer to a login with a code.
type codeLogin struct {
	User auth.User `json:"user"`
	// CodesLeft is how many recovery codes are left, if it was one.
	CodesLeft *int64 `json:"codesLeft,omitempty"`
}

func (s *server) loginCode(ctx context.Context, in with[loginWithCode]) (out codeLogin, err error) {
	session, left, err := s.opts.Auth.LoginCode(ctx, in.Body.Ticket, in.Body.Code, s.client(ctx))
	if err != nil {
		s.tellAboutCodes(err)
		return out, s.loginError(ctx, err, phrase.WrongCode)
	}
	s.loggedIn(ctx, session)
	return codeLogin{session.User, left}, nil
}

// tellAboutCodes tells a user that someone has their password, but not the code.
func (s *server) tellAboutCodes(err error) {
	var many *auth.WrongCodesError
	if errors.As(err, &many) {
		s.opts.Push.WrongCodes(many.UserID)
	}
}

// secondFactor is that of a user, and why it cannot be turned on.
type secondFactor struct {
	auth.SecondFactor
	Problem phrase.Text `json:"problem,omitempty"`
}

func (s *server) getSecondFactor(ctx context.Context, _ none) (out secondFactor, err error) {
	if !s.opts.Auth.HasKey() {
		_, out.Problem = explain(secrets.ErrNoKey)
	}
	out.SecondFactor, err = s.opts.Auth.SecondFactor(ctx, userID(ctx))
	return out, err
}

// askSecondFactor begins to turn it on. Status 403 asks for a confirmation, see confirm.
func (s *server) askSecondFactor(ctx context.Context, _ none) (out auth.NewFactor, err error) {
	if _, err := s.confirmed(ctx); err != nil {
		return out, err
	}
	session, owner, err := s.session(ctx)
	if err != nil {
		return out, err
	}
	return s.opts.Auth.AskSecondFactor(owner, session)
}

// factorProof is the first code of an app.
type factorProof struct {
	Setup string `json:"setup"`
	Code  string `json:"code"`
}

// recoveryCodes are shown once: Scrinium does not know them afterwards.
type recoveryCodes struct {
	Codes []string `json:"codes"`
}

// addSecondFactor turns it on. It asks for no confirmation: only the login that has got the key can do this, and
// installing an app can take longer than a confirmation lasts.
func (s *server) addSecondFactor(ctx context.Context, in with[factorProof]) (out recoveryCodes, err error) {
	session, owner, err := s.session(ctx)
	if err != nil {
		return out, err
	}
	out.Codes, err = s.opts.Auth.AddSecondFactor(ctx, owner, session, in.Body.Setup, in.Body.Code)
	if err == nil {
		s.loginsChanged(owner)
	}
	return out, err
}

// removeSecondFactor turns it off. Status 403 asks for a confirmation, see confirm.
func (s *server) removeSecondFactor(ctx context.Context, _ none) error {
	owner, err := s.confirmed(ctx)
	if err == nil {
		err = s.opts.Auth.RemoveSecondFactor(ctx, owner)
	}
	if errors.Is(err, auth.ErrNoFactor) {
		err = nil // another window was faster
	}
	if err == nil {
		s.loginsChanged(owner)
	}
	return err
}

// newRecoveryCodes replaces the recovery codes. Status 403 asks for a confirmation, see confirm.
func (s *server) newRecoveryCodes(ctx context.Context, _ none) (out recoveryCodes, err error) {
	owner, err := s.confirmed(ctx)
	if err != nil {
		return out, err
	}
	out.Codes, err = s.opts.Auth.NewRecoveryCodes(ctx, owner)
	if err == nil {
		s.loginsChanged(owner)
	}
	return out, err
}
