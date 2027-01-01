package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/oauth"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/secrets"
)

// Users register this address at the provider, so it must not change.
const oauthCallback = "/api/v1/oauth/callback"

// oauthProviders are those that this installation is registered with.
func (s *server) oauthProviders(context.Context, none) ([]oauth.Provider, error) {
	list := []oauth.Provider{} // not nil: it becomes [] in JSON
	for _, p := range s.opts.Providers {
		list = append(list, *p)
	}
	return list, nil
}

// signInRequest is for a new account, or for one that signs in again.
type signInRequest struct {
	Email string        `json:"email,omitempty"`
	Name  string        `json:"name,omitempty"`
	Color string        `json:"color,omitempty"`
	Icon  accounts.Icon `json:"icon,omitempty"`
	accounts.PictureChange
	ReadOnly  bool  `json:"readOnly,omitempty"` // only for a new one
	AccountID int64 `json:"accountId,omitempty"`
}

// signInResponse has one of them.
type signInResponse struct {
	URL  string      `json:"url,omitempty"`  // where the browser has to go
	Code *oauth.Code `json:"code,omitempty"` // or what the user has to enter, see signInByCode
}

type signInAt struct {
	Provider string `path:"provider"`
	Body     signInRequest
}

// startSignIn returns the page of the provider where the user agrees. The browser has
// to go there. Or it returns a code that the user has to enter there.
func (s *server) startSignIn(ctx context.Context, in signInAt) (out signInResponse, err error) {
	req := in.Body
	provider := s.opts.Accounts.Provider(in.Provider)
	if provider == nil {
		return out, refuse(http.StatusNotFound, phrase.NoProvider.Say())
	}
	// The browser comes back to the public address. Elsewhere it has another
	// session, or none.
	if u, err := url.Parse(s.opts.PublicURL); !provider.ByCode() && (err != nil || !sameHost(u, requestOf(ctx).Host)) {
		return out, refuse(http.StatusConflict, phrase.SignInElsewhere.Say(s.opts.PublicURL))
	}
	if req.AccountID != 0 {
		if _, err := s.may(ctx, access.Write, access.Account, req.AccountID); err != nil {
			return out, err
		}
	}
	picture, err := req.PNG()
	if err != nil {
		return out, err
	}
	pending := oauth.Pending{Provider: provider, UserID: userID(ctx),
		AccountID: req.AccountID, Email: req.Email, Name: req.Name, Color: req.Color, Icon: string(req.Icon), Picture: picture, ReadOnly: req.ReadOnly}
	if err := s.opts.Accounts.PrepareSignIn(ctx, &pending); err != nil {
		return out, err
	}
	if provider.ByCode() {
		code, err := provider.NewCode(ctx)
		var failed *oauth.Error
		if errors.As(err, &failed) {
			return out, refuse(http.StatusBadGateway, failed.Message)
		} else if err != nil {
			return out, err
		}
		s.signIns.StartCode(s.sessionToken(ctx), pending, code)
		return signInResponse{Code: &code}, nil
	}
	state, verifier := s.signIns.Start(s.sessionToken(ctx), pending)
	out.URL = provider.SignInURL(s.opts.PublicURL+oauthCallback, state, verifier, pending.Email)
	return out, nil
}

// accountSettings is where the browser shows the mail accounts, and how the sign-in ended if
// "?signin" follows. See web/src/settings/areas.ts.
const accountSettings = "/settings/accounts"

// providerAnswer is what the provider adds to the address.
type providerAnswer struct {
	State       string `query:"state,omitempty"`
	Code        string `query:"code,omitempty"`
	Error       string `query:"error,omitempty"`
	Description string `query:"error_description,omitempty"`
}

// finishSignIn is where the provider sends the browser. It always redirects,
// so that the code does not stay in the address bar and the history.
func (s *server) finishSignIn(w http.ResponseWriter, r *http.Request, in providerAnswer) {
	user, err := s.authenticate(r.Context())
	if err != nil {
		if !errors.Is(err, auth.ErrNoSession) {
			slog.Error("cannot check the session", "err", err)
		}
		redirect(w, accountSettings) // shows the login
		return
	}
	session := s.sessionToken(r.Context())
	pending, ok := s.signIns.Take(session, in.State)
	if !ok || pending.UserID != user.ID {
		s.signIns.Finish(session, oauth.Result{Error: phrase.SignInUsed.Say()})
		redirect(w, accountSettings+"?signin")
		return
	}
	result := oauth.Result{AccountID: pending.AccountID}
	if id, err := s.signIn(r.Context(), pending, in); err != nil {
		result.Error = signInError(err)
	} else {
		result.AccountID = id
	}
	s.signIns.Finish(session, result)
	redirect(w, accountSettings+"?signin")
}

// finishTime is enough for trying both servers.
const finishTime = 2 * time.Minute

// signInByCode tells whether the user has entered the code, and adds the account then. The page that
// shows the code asks this again and again.
func (s *server) signInByCode(ctx context.Context, _ none) (oauth.Result, error) {
	session := s.sessionToken(ctx)
	waiting, ok := s.signIns.Waiting(session)
	if !ok {
		// Perhaps the browser has gone while it was finished.
		if result, ok := s.signIns.Result(session); ok {
			return result, nil
		}
		return oauth.Result{Error: phrase.SignInExpired.Say()}, nil
	}
	if !waiting.Begin() {
		return oauth.Result{Waiting: true}, nil
	}
	defer waiting.End()
	// The provider hands out the tokens only once, so this goes on if the browser gives up.
	going, cancel := context.WithTimeout(context.WithoutCancel(ctx), finishTime)
	defer cancel()
	token, wait, err := waiting.Ask(going)
	if wait {
		return oauth.Result{Waiting: true}, nil
	}
	result := oauth.Result{AccountID: waiting.AccountID}
	if err == nil {
		result.AccountID, err = s.tryAndStore(going, waiting.Pending, token)
	}
	if err != nil {
		result = oauth.Result{AccountID: waiting.AccountID, Error: signInError(err)}
	}
	s.signIns.Done(session, waiting)
	if ctx.Err() != nil {
		s.signIns.Finish(session, result)
	}
	return result, nil
}

func redirect(w http.ResponseWriter, path string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Location", path)
	w.WriteHeader(http.StatusSeeOther)
}

// signInFailure has a message for the user.
type signInFailure phrase.Text

func (f signInFailure) Error() string { return phrase.Text(f).String() }

// signIn fetches the tokens for what the provider has added to the address.
func (s *server) signIn(ctx context.Context, p oauth.Pending, in providerAnswer) (accountID int64, err error) {
	if code := in.Error; code == "access_denied" && p.Provider.ConsentHint == nil {
		return 0, signInFailure(phrase.YouDidNotAllow.Say(p.Provider.Name))
	} else if code == "access_denied" {
		return 0, signInFailure(phrase.Join(phrase.NotAllowed.Say(p.Provider.Name), p.Provider.Denied(code, in.Description)))
	} else if code != "" {
		return 0, signInFailure(p.Provider.Denied(code, in.Description))
	}
	token, err := p.Provider.Exchange(ctx, s.opts.PublicURL+oauthCallback, in.Code, p.Verifier)
	if err != nil {
		return 0, err
	}
	return s.tryAndStore(ctx, p, token)
}

// tryAndStore logs in with the tokens, and only then stores the account.
func (s *server) tryAndStore(ctx context.Context, p oauth.Pending, token oauth.Token) (accountID int64, err error) {
	defer func() {
		if err == nil {
			s.opts.Events.Publish(p.UserID, events.Event{Type: events.TypeAccountsChanged, Data: struct{}{}})
		}
	}()
	imapServer, smtpServer := accounts.SignInServers(p, token)
	imapErr, smtpErr := tryLogins(ctx, imapServer, smtpServer)
	var refused *connect.Error
	switch {
	case errors.As(imapErr, &refused) && refused.Kind == connect.Login:
		return 0, signInFailure(phrase.Join(phrase.NotIntoMailbox.Say(p.Provider.Name, p.Email), p.Provider.IMAPHint))
	case errors.Is(imapErr, connect.ErrNotConnected) && !p.ReadOnly:
		// Waiting longer here would not help. Syncing goes on trying and shows
		// the problem. The login for sending has to work, though: that catches a
		// wrong address. A read-only account has only this one.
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

// signInResult tells how the last sign-in of this session ended, once. Then it is null.
func (s *server) signInResult(ctx context.Context, _ none) (*oauth.Result, error) {
	if result, ok := s.signIns.Result(s.sessionToken(ctx)); ok {
		return &result, nil
	}
	return nil, nil
}

// sameHost compares hosts, where the usual port may be left out.
func sameHost(u *url.URL, host string) bool {
	port := ":80"
	if u.Scheme == "https" {
		port = ":443"
	}
	return strings.EqualFold(strings.TrimSuffix(u.Host, port), strings.TrimSuffix(host, port))
}
