package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/oauth"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/secrets"
)

// Users register this address at the provider, so it must not change.
const oauthCallback = "/api/v1/oauth/callback"

func (s *server) oauthProviders(w http.ResponseWriter, r *http.Request) {
	list := s.opts.Providers
	if list == nil {
		list = []*oauth.Provider{} // not nil: it becomes [] in JSON
	}
	writeJSON(w, http.StatusOK, list)
}

// signInRequest is for a new account, or for one that signs in again.
type signInRequest struct {
	Email       string `json:"email,omitempty"`
	DisplayName string `json:"displayName,omitempty"`
	Color       string `json:"color,omitempty"`
	AccountID   int64  `json:"accountId,omitempty"`
}

type signInResponse struct {
	URL string `json:"url"` // where the browser has to go
}

// startSignIn returns the page of the provider where the user agrees.
func (s *server) startSignIn(w http.ResponseWriter, r *http.Request) {
	var req signInRequest
	if err := readJSON(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	provider := s.opts.Accounts.Provider(r.PathValue("provider"))
	if provider == nil {
		writeError(w, http.StatusNotFound, phrase.NoProvider.Say())
		return
	}
	// The browser comes back to the public address. Elsewhere it has another
	// session, or none.
	if u, err := url.Parse(s.opts.PublicURL); err != nil || !sameHost(u, r.Host) {
		writeError(w, http.StatusConflict, phrase.SignInElsewhere.Say(s.opts.PublicURL))
		return
	}
	if req.AccountID != 0 {
		if _, err := s.may(r.Context(), access.Write, access.Account, req.AccountID); err != nil {
			fail(w, err)
			return
		}
	}
	pending := oauth.Pending{Provider: provider, UserID: userID(r.Context()),
		AccountID: req.AccountID, Email: req.Email, DisplayName: req.DisplayName, Color: req.Color}
	if err := s.opts.Accounts.PrepareSignIn(r.Context(), &pending); err != nil {
		fail(w, err)
		return
	}
	state, verifier := s.signIns.Start(s.sessionToken(r.Context()), pending)
	writeJSON(w, http.StatusOK, signInResponse{
		URL: provider.SignInURL(s.opts.PublicURL+oauthCallback, state, verifier, pending.Email),
	})
}

// finishSignIn is where the provider sends the browser. It always redirects,
// so that the code does not stay in the address bar and the history.
func (s *server) finishSignIn(w http.ResponseWriter, r *http.Request) {
	user, err := s.authenticate(r.Context())
	if err != nil {
		if !errors.Is(err, auth.ErrNoSession) {
			slog.Error("cannot check the session", "err", err)
		}
		redirect(w, "/settings") // shows the login
		return
	}
	session, q := s.sessionToken(r.Context()), r.URL.Query()
	pending, ok := s.signIns.Take(session, q.Get("state"))
	if !ok || pending.UserID != user.ID {
		s.signIns.Finish(session, oauth.Result{Error: phrase.SignInUsed.Say()})
		redirect(w, "/settings?signin")
		return
	}
	result := oauth.Result{AccountID: pending.AccountID}
	if id, err := s.signIn(r.Context(), pending, q); err != nil {
		result.Error = signInError(err)
	} else {
		result.AccountID = id
	}
	s.signIns.Finish(session, result)
	redirect(w, "/settings?signin")
}

func redirect(w http.ResponseWriter, path string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Location", path)
	w.WriteHeader(http.StatusSeeOther)
}

// signInFailure has a message for the user.
type signInFailure phrase.Text

func (f signInFailure) Error() string { return phrase.Text(f).String() }

// signIn fetches the tokens, tries them, and only then stores the account.
func (s *server) signIn(ctx context.Context, p oauth.Pending, q url.Values) (accountID int64, err error) {
	if code := q.Get("error"); code == "access_denied" && p.Provider.ConsentHint == nil {
		return 0, signInFailure(phrase.YouDidNotAllow.Say(p.Provider.Name))
	} else if code == "access_denied" {
		return 0, signInFailure(phrase.Join(phrase.NotAllowed.Say(p.Provider.Name), p.Provider.Denied(code, q.Get("error_description"))))
	} else if code != "" {
		return 0, signInFailure(p.Provider.Denied(code, q.Get("error_description")))
	}
	token, err := p.Provider.Exchange(ctx, s.opts.PublicURL+oauthCallback, q.Get("code"), p.Verifier)
	if err != nil {
		return 0, err
	}
	imapServer, smtpServer := accounts.SignInServers(p, token)
	imapErr, smtpErr := tryLogins(ctx, imapServer, smtpServer)
	var refused *connect.Error
	switch {
	case errors.As(imapErr, &refused) && refused.Kind == connect.Login:
		return 0, signInFailure(phrase.Join(phrase.NotIntoMailbox.Say(p.Provider.Name, p.Email), p.Provider.IMAPHint))
	case errors.Is(imapErr, connect.ErrNotConnected):
		// Waiting longer here would not help. Syncing goes on trying and shows
		// the problem. The login for sending has to work, though: that catches a
		// wrong address.
	case imapErr != nil:
		return 0, imapErr
	}
	if errors.As(smtpErr, &refused) && refused.Kind == connect.Login {
		return 0, signInFailure(phrase.Join(phrase.NoSending.Say(p.Provider.Name, p.Email), refused.Message, p.Provider.SMTPHint))
	} else if smtpErr != nil {
		return 0, smtpErr
	}

	if p.AccountID == 0 {
		a, err := s.opts.Accounts.SignIn(ctx, p, token)
		if err == nil {
			s.opts.Sync.Refresh(a.ID)
		}
		return a.ID, err
	}
	// The account may have been deleted in the meantime.
	if _, err := s.mayUser(ctx, p.UserID, access.Write, access.Account, p.AccountID); err != nil {
		return 0, err
	}
	err = s.opts.Sync.Change(p.AccountID, func() error {
		_, err := s.opts.Accounts.SignIn(ctx, p, token)
		return err
	})
	s.opts.Send.AccountChanged(p.UserID, p.AccountID)
	return p.AccountID, err
}

func signInError(err error) phrase.Text {
	var failure signInFailure
	var refused *oauth.Error
	var connErr *connect.Error
	var wrong *invalid.Error
	switch {
	case errors.As(err, &failure):
		return phrase.Text(failure)
	case errors.As(err, &refused):
		return refused.Message
	case errors.As(err, &connErr):
		return connErr.Message
	case errors.As(err, &wrong):
		return wrong.Reason
	case errors.Is(err, accounts.ErrNotFound):
		return phrase.NoAccount.Say()
	case errors.Is(err, secrets.ErrNoKey):
		return accounts.Explain(err)
	}
	slog.Error("cannot finish a sign-in", "err", err)
	return phrase.InternalError.Say()
}

// signInResult tells how the last sign-in of this session ended, once.
func (s *server) signInResult(w http.ResponseWriter, r *http.Request) {
	result, ok := s.signIns.Result(s.sessionToken(r.Context()))
	if !ok {
		writeJSON(w, http.StatusOK, nil)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// sameHost compares hosts, where the usual port may be left out.
func sameHost(u *url.URL, host string) bool {
	port := ":80"
	if u.Scheme == "https" {
		port = ":443"
	}
	return strings.EqualFold(strings.TrimSuffix(u.Host, port), strings.TrimSuffix(host, port))
}
