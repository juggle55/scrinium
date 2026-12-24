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

func (s *server) askPasskey(w http.ResponseWriter, r *http.Request) {
	party, err := s.party(r)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.opts.Auth.AskPasskey(party, s.clientIP(r)))
}

// passkeyLogin is the answer to a login with a passkey.
type passkeyLogin struct {
	User auth.User `json:"user"`
	// Copied means that there may be a copy of the passkey.
	Copied bool `json:"copied"`
}

func (s *server) loginPasskey(w http.ResponseWriter, r *http.Request) {
	var req webauthn.Assertion
	if err := readJSON(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	session, copied, err := s.opts.Auth.LoginPasskey(r.Context(), req, s.client(r))
	if err != nil {
		s.loginFailed(w, r, err, phrase.WrongPasskey)
		return
	}
	s.loggedIn(w, r, session)
	writeJSON(w, http.StatusOK, passkeyLogin{session.User, copied})
}

// --- proving again who one is ------------------------------------------------------

func (s *server) askConfirmation(w http.ResponseWriter, r *http.Request) {
	var req auth.PasskeyRequest
	party, err := s.party(r)
	if err == nil {
		req, err = s.opts.Auth.AskConfirmation(r.Context(), userID(r.Context()), party)
	}
	respond(w, http.StatusOK, req, err)
}

// confirmation has one of both.
type confirmation struct {
	Password string              `json:"password,omitempty"`
	Passkey  *webauthn.Assertion `json:"passkey,omitempty"`
}

func (s *server) confirm(w http.ResponseWriter, r *http.Request) {
	var req confirmation
	err := readJSON(w, r, &req)
	var session, owner int64
	if err == nil {
		session, owner, err = s.session(r.Context())
	}
	if err == nil && req.Passkey != nil {
		err = s.opts.Auth.ConfirmPasskey(r.Context(), owner, session, *req.Passkey)
	} else if err == nil {
		err = s.opts.Auth.ConfirmPassword(r.Context(), owner, session, req.Password, s.clientIP(r))
	}
	if err != nil {
		s.failSlowly(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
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

func (s *server) listPasskeys(w http.ResponseWriter, r *http.Request) {
	var out passkeySettings
	// Browsers send no Origin with GET. Whether there is https, the page knows.
	asked := r.Clone(r.Context())
	asked.Header.Set("Origin", "https://"+r.Host)
	party, err := s.party(asked)
	if err != nil {
		_, out.Problem = explain(err)
	}
	out.Passkeys, err = s.opts.Auth.Passkeys(r.Context(), userID(r.Context()), party)
	respond(w, http.StatusOK, out, err)
}

func (s *server) askNewPasskey(w http.ResponseWriter, r *http.Request) {
	var req auth.NewPasskeyRequest
	party, err := s.party(r)
	var owner int64
	if err == nil {
		owner, err = s.confirmed(r.Context())
	}
	if err == nil {
		req, err = s.opts.Auth.AskNewPasskey(r.Context(), owner, party)
	}
	respond(w, http.StatusOK, req, err)
}

// newPasskey is a passkey that the browser has made.
type newPasskey struct {
	Name    string                `json:"name"`
	Passkey webauthn.Registration `json:"passkey"`
}

func (s *server) addPasskey(w http.ResponseWriter, r *http.Request) {
	var req newPasskey
	err := readJSON(w, r, &req)
	var owner int64
	if err == nil {
		owner, err = s.confirmed(r.Context())
	}
	if err == nil {
		err = s.opts.Auth.AddPasskey(r.Context(), owner, req.Name, req.Passkey)
	}
	if err == nil {
		s.loginsChanged(owner)
	}
	respond(w, http.StatusNoContent, nil, err)
}

type passkeyName struct {
	Name string `json:"name"`
}

func (s *server) renamePasskey(w http.ResponseWriter, r *http.Request) {
	var req passkeyName
	err := readJSON(w, r, &req)
	var g access.Grant
	if err == nil {
		g, err = s.may(r.Context(), access.Write, access.Passkey, pathID(r))
	}
	if err == nil {
		err = s.opts.Auth.RenamePasskey(r.Context(), g.Owner, pathID(r), req.Name)
	}
	if err == nil {
		s.loginsChanged(g.Owner)
	}
	respond(w, http.StatusNoContent, nil, err)
}

func (s *server) deletePasskey(w http.ResponseWriter, r *http.Request) {
	g, err := s.may(r.Context(), access.Write, access.Passkey, pathID(r))
	if err == nil {
		_, err = s.confirmed(r.Context())
	}
	if err == nil {
		err = s.opts.Auth.DeletePasskey(r.Context(), g.Owner, pathID(r))
	}
	if err == nil {
		s.loginsChanged(g.Owner)
	}
	respond(w, http.StatusNoContent, nil, err)
}

// --- where a user is logged in -------------------------------------------------------

func (s *server) listLogins(w http.ResponseWriter, r *http.Request) {
	var list []auth.Login
	session, owner, err := s.session(r.Context())
	if err == nil {
		list, err = s.opts.Auth.Logins(r.Context(), owner, session)
	}
	respond(w, http.StatusOK, list, err)
}

func (s *server) endLogin(w http.ResponseWriter, r *http.Request) {
	g, err := s.may(r.Context(), access.Write, access.Session, pathID(r))
	if err == nil {
		err = s.opts.Auth.EndLogin(r.Context(), g.Owner, pathID(r))
	}
	if err == nil {
		s.opts.Events.EndSession(g.Owner, pathID(r))
		s.loginsChanged(g.Owner)
	}
	respond(w, http.StatusNoContent, nil, err)
}

func (s *server) endOtherLogins(w http.ResponseWriter, r *http.Request) {
	session, owner, err := s.session(r.Context())
	var ended []int64
	if err == nil {
		ended, err = s.opts.Auth.EndOthers(r.Context(), owner, session)
	}
	for _, id := range ended {
		s.opts.Events.EndSession(owner, id)
	}
	if err == nil {
		s.loginsChanged(owner)
	}
	respond(w, http.StatusNoContent, nil, err)
}
