package accounts

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/oauth"
	"github.com/juggle55/scrinium/internal/secrets"
)

// renewBefore is how long an access token must still be valid to be used.
const renewBefore = 2 * time.Minute

// SignInError means that the user has to sign in at the provider again.
type SignInError struct{ Provider string }

func (e *SignInError) Error() string {
	return e.Provider + " no longer allows Scrinium to use this account. Sign in again."
}

// NotConfiguredError means that the settings for the provider were removed.
type NotConfiguredError struct{ ProviderID string }

func (e *NotConfiguredError) Error() string {
	return "Scrinium is no longer set up for signing in with " + e.ProviderID + ". See SCRINIUM_PUBLIC_URL in the README."
}

// Explain returns a text for the user if err means that there is nothing to
// log in with. It is empty for other errors.
func Explain(err error) string {
	var signIn *SignInError
	var missing *NotConfiguredError
	switch {
	case errors.Is(err, ErrPasswordNeeded):
		return "The stored password cannot be read. Edit the account and enter it again."
	case errors.Is(err, secrets.ErrNoKey):
		return "Scrinium has no secret key, so it cannot read the password."
	case errors.As(err, &signIn):
		return signIn.Error()
	case errors.As(err, &missing):
		return missing.Error()
	}
	return ""
}

// Provider returns the configured OAuth provider with this id, or nil.
func (s *Store) Provider(id string) *oauth.Provider { return s.providers[id] }

// mailHost gives servers with several names the same one.
func (s *Store) mailHost(host string) string {
	for _, p := range s.providers {
		if p.Hosts(host) {
			return p.IMAPHost
		}
	}
	return host
}

// PrepareSignIn checks the input for signing in, before the user leaves for
// the provider. For an existing account it fills in the rest.
func (s *Store) PrepareSignIn(ctx context.Context, p *oauth.Pending) error {
	if !s.HasKey() {
		return secrets.ErrNoKey
	}
	if p.AccountID != 0 {
		a, err := s.Get(ctx, p.UserID, p.AccountID)
		if err != nil {
			return err
		}
		if !p.Provider.Hosts(a.IMAPHost) {
			return invalid.New("This account does not belong to " + p.Provider.Name + ".")
		}
		p.Email = a.Email
		if a.AuthMethod == XOAuth2 {
			p.Email = a.Username
		}
	}
	in := Settings{Email: p.Email, DisplayName: p.DisplayName, Color: p.Color}
	in.use(p.Provider, p.Email, false)
	if err := in.normalize(); err != nil {
		return err
	}
	p.Email = in.Email
	return nil
}

// use sets the fixed servers of a provider.
func (in *Settings) use(p *oauth.Provider, address string, personal bool) {
	in.IMAPHost, in.IMAPPort, in.IMAPSecurity = p.IMAPHost, p.IMAPPort, connect.TLS
	in.SMTPHost, in.SMTPPort, in.SMTPSecurity = p.SMTPHost, p.SMTPPort, p.SMTPSecurity
	if personal && p.PersonalSMTPHost != "" {
		in.SMTPHost = p.PersonalSMTPHost
	}
	in.SaveSent = p.SaveSent
	if !strings.EqualFold(in.Username, address) { // otherwise it is the same mailbox
		in.Username = strings.TrimSpace(address)
	}
}

// SignInServers returns how to connect with a new token, to try it before
// anything is stored.
func SignInServers(p oauth.Pending, t oauth.Token) (imap, smtp connect.Server) {
	var in Settings
	in.use(p.Provider, p.Email, t.Personal)
	l := login{token: func(context.Context, string) (string, error) { return t.Access, nil }}
	return in.imapServer(l), in.smtpServer(l)
}

// SignIn stores the refresh token, in a new account or an existing one.
func (s *Store) SignIn(ctx context.Context, p oauth.Pending, t oauth.Token) (a Account, err error) {
	sec := secret{value: t.Refresh, provider: p.Provider.ID}
	var sealed []byte
	if p.AccountID == 0 {
		in := Settings{Email: p.Email, DisplayName: p.DisplayName, Color: p.Color, Enabled: true}
		in.use(p.Provider, p.Email, t.Personal)
		a, sealed, err = s.create(ctx, p.UserID, in, sec)
	} else {
		a, sealed, err = s.update(ctx, p.UserID, p.AccountID, func(in *Settings) error {
			in.use(p.Provider, p.Email, t.Personal)
			return nil
		}, &sec)
	}
	if err != nil {
		return Account{}, err
	}
	at := s.accessToken(a.ID)
	if at.acquire(ctx) == nil {
		at.sealed, at.token = sealed, t
		at.release()
	}
	return a, nil
}

// accessToken is the current access token of an account. It exists only in
// memory. The channel is a lock that can be waited for with a context.
type accessToken struct {
	lock   chan struct{}
	sealed []byte // the refresh token it was made with
	token  oauth.Token
}

func (at *accessToken) acquire(ctx context.Context) error {
	select {
	case at.lock <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (at *accessToken) release() { <-at.lock }

func (s *Store) accessToken(id int64) *accessToken {
	s.tokensMu.Lock()
	defer s.tokensMu.Unlock()
	at := s.tokens[id]
	if at == nil {
		at = &accessToken{lock: make(chan struct{}, 1)}
		s.tokens[id] = at
	}
	return at
}

func (s *Store) tokenLogin(a Account, sealed []byte) (login, error) {
	p := s.providers[a.Provider]
	switch {
	case p == nil:
		return login{}, &NotConfiguredError{a.Provider}
	case len(sealed) == 0:
		return login{}, &SignInError{p.Name}
	case !s.HasKey():
		return login{}, secrets.ErrNoKey
	case !s.box.Matches(sealed):
		return login{}, &SignInError{p.Name}
	}
	return login{token: func(ctx context.Context, refused string) (string, error) {
		return s.token(ctx, a.ID, p, refused)
	}}, nil
}

// token returns a valid access token other than refused. Only one caller at
// a time asks the provider; the others get its token.
func (s *Store) token(ctx context.Context, id int64, p *oauth.Provider, refused string) (string, error) {
	at := s.accessToken(id)
	if err := at.acquire(ctx); err != nil {
		return "", err
	}
	defer at.release()

	for {
		access, again, err := s.renew(ctx, at, id, p, refused)
		if !again {
			return access, err
		}
	}
}

// renew returns the current access token, or gets a new one. The caller holds
// the lock of at. again means that the user signed in during the renewal, so
// its result is worthless.
func (s *Store) renew(ctx context.Context, at *accessToken, id int64, p *oauth.Provider, refused string) (access string, again bool, err error) {
	// Not the refresh token from when the connection was planned: the user may
	// have signed in again since.
	signIn := &connect.Error{Kind: connect.SignIn, Message: (&SignInError{p.Name}).Error()}
	var sealed []byte
	err = s.db.QueryRowContext(ctx, `SELECT secret_enc FROM accounts WHERE id = ? AND auth_method = 'xoauth2' AND oauth_provider = ?`,
		id, p.ID).Scan(&sealed)
	if errors.Is(err, sql.ErrNoRows) || err == nil && len(sealed) == 0 {
		return "", false, signIn
	}
	if err != nil {
		return "", false, err
	}
	if bytes.Equal(at.sealed, sealed) && at.token.Access != refused && time.Until(at.token.Expires) > renewBefore {
		return at.token.Access, false, nil
	}
	sec := secret{provider: p.ID}
	refresh, err := s.box.Open(sealed, sec.context(id))
	if errors.Is(err, secrets.ErrOtherKey) || errors.Is(err, secrets.ErrMalformed) {
		return "", false, signIn
	}
	if err != nil {
		return "", false, err
	}

	t, err := p.Renew(ctx, string(refresh))
	var failed *oauth.Error
	switch {
	case errors.As(err, &failed) && failed.Revoked:
		// Forget it, so that this survives a restart.
		replaced, err := s.replaceSecret(ctx, id, sealed, nil)
		if err != nil {
			return "", false, err
		}
		return "", !replaced, signIn
	case errors.As(err, &failed):
		return "", false, &connect.Error{Kind: connect.Other, Message: failed.Message, Err: err}
	case err != nil:
		return "", false, err
	}
	if t.Refresh != "" && t.Refresh != string(refresh) {
		// Store it before anything uses the access token. If that fails, the old
		// one is still there and Microsoft accepts it for a while.
		next, err := s.box.Seal([]byte(t.Refresh), sec.context(id))
		replaced := false
		if err == nil {
			replaced, err = s.replaceSecret(ctx, id, sealed, next)
		}
		if err != nil {
			slog.Error("cannot store a new refresh token", "account", id, "err", err)
			return "", false, &connect.Error{Kind: connect.Other, Message: "Scrinium could not store the new access from " + p.Name + ". Its log has the details.", Err: err}
		}
		if !replaced {
			return "", true, nil
		}
		sealed = next
	}
	at.sealed, at.token = sealed, t
	return t.Access, false, nil
}

// replaceSecret stores next, unless the secret is no longer old. It ignores
// the end of ctx: what the provider answered must not get lost.
func (s *Store) replaceSecret(ctx context.Context, id int64, old, next []byte) (replaced bool, err error) {
	return db.Changed(s.db.ExecContext(context.WithoutCancel(ctx),
		`UPDATE accounts SET secret_enc = ? WHERE id = ? AND secret_enc = ?`, next, id, old))
}
