// Package oauth asks mail providers for permission to use an account: the
// authorization code flow of OAuth 2.0 (RFC 6749) with PKCE (RFC 7636).
package oauth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/juggle55/scrinium/internal/mail/connect"
)

const (
	requestTimeout = 15 * time.Second
	maxAnswer      = 64 << 10
)

// Provider is everything that is special about a mail provider.
type Provider struct {
	ID   string `json:"id"`
	Name string `json:"name"`

	AuthURL  string `json:"-"` // where the browser goes
	TokenURL string `json:"-"` // asked by Scrinium itself
	// Scopes must all be granted.
	Scopes       []string   `json:"-"`
	AuthParams   url.Values `json:"-"` // extra ones for AuthURL
	ClientID     string     `json:"-"`
	ClientSecret string     `json:"-"`

	// Tokens are only ever sent to these servers.
	IMAPHost string `json:"-"`
	IMAPPort int    `json:"-"`
	SMTPHost string `json:"-"`
	SMTPPort int    `json:"-"`
	// SMTPSecurity is TLS or StartTLS; IMAP always uses TLS.
	SMTPSecurity connect.Security `json:"-"`
	// OldIMAPHosts are other names of IMAPHost.
	OldIMAPHosts []string `json:"-"`
	SaveSent     bool     `json:"-"` // whether Scrinium has to store sent mail
}

// Google is Gmail and Google Workspace.
func Google(clientID, clientSecret string) *Provider {
	return &Provider{
		ID: "google", Name: "Google",
		AuthURL:  "https://accounts.google.com/o/oauth2/v2/auth",
		TokenURL: "https://oauth2.googleapis.com/token",
		Scopes:   []string{"https://mail.google.com/"},
		// Without these, Google returns no refresh token when it was asked before.
		AuthParams: url.Values{"access_type": {"offline"}, "prompt": {"consent"}},
		ClientID:   clientID, ClientSecret: clientSecret,
		IMAPHost: "imap.gmail.com", IMAPPort: 993, OldIMAPHosts: []string{"imap.googlemail.com"},
		SMTPHost: "smtp.gmail.com", SMTPPort: 465, SMTPSecurity: connect.TLS,
	}
}

// Hosts reports whether the IMAP server belongs to the provider.
func (p *Provider) Hosts(imapHost string) bool {
	return imapHost == p.IMAPHost || slices.Contains(p.OldIMAPHosts, imapHost)
}

// Token is what the provider hands out. Never log it.
type Token struct {
	Access  string
	Expires time.Time
	Refresh string // empty when renewing, unless it changes
}

// Error is a failure with a message meant for the user. It contains no
// tokens, codes or secrets.
type Error struct {
	Message string
	// Revoked means that the permission is gone, so trying again is useless.
	Revoked bool
	Err     error
}

func (e *Error) Error() string { return e.Message }
func (e *Error) Unwrap() error { return e.Err }

// SignInURL is the page where the user agrees.
func (p *Provider) SignInURL(redirect, state, verifier, email string) string {
	challenge := sha256.Sum256([]byte(verifier))
	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {p.ClientID},
		"redirect_uri":          {redirect},
		"scope":                 {strings.Join(p.Scopes, " ")},
		"state":                 {state},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
		"login_hint":            {email},
	}
	for k, v := range p.AuthParams {
		q[k] = v
	}
	return p.AuthURL + "?" + q.Encode()
}

// Exchange turns the code from the sign-in page into tokens.
func (p *Provider) Exchange(ctx context.Context, redirect, code, verifier string) (Token, error) {
	t, scope, err := p.request(ctx, url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirect}, "code_verifier": {verifier},
	})
	if err != nil {
		if e := (*Error)(nil); errors.As(err, &e) && e.Revoked {
			return Token{}, &Error{Message: "The sign-in has expired. Please start again."}
		}
		return Token{}, err
	}
	// If all scopes are granted, the provider may leave them out.
	if granted := strings.Fields(strings.ToLower(scope)); scope != "" {
		for _, s := range p.Scopes {
			if s != "offline_access" && !slices.Contains(granted, strings.ToLower(s)) {
				return Token{}, &Error{Message: "Scrinium was not allowed to use your mail. Sign in again and tick the permission for mail."}
			}
		}
	}
	if t.Refresh == "" {
		return Token{}, &Error{Message: p.Name + " only gave access for a short time. Remove Scrinium from the connected apps in your " + p.Name + " account, then sign in again."}
	}
	return t, nil
}

// Renew gets a new access token.
func (p *Provider) Renew(ctx context.Context, refresh string) (Token, error) {
	t, _, err := p.request(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}})
	return t, err
}

var client = &http.Client{
	Timeout: requestTimeout,
	// A redirect could take the secrets elsewhere.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (p *Provider) request(ctx context.Context, form url.Values) (t Token, scope string, err error) {
	secrets := []string{p.ClientSecret, form.Get("code"), form.Get("code_verifier"), form.Get("refresh_token")}
	form.Set("client_id", p.ClientID)
	form.Set("client_secret", p.ClientSecret)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return t, "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	asked := time.Now()
	res, err := client.Do(req)
	if err != nil {
		return t, "", &Error{Message: p.Name + " cannot be reached to renew the access.", Err: err}
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	if err != nil {
		return t, "", &Error{Message: p.Name + " cannot be reached to renew the access.", Err: err}
	}

	var answer struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
		Scope        string `json:"scope"`
		Error        string `json:"error"`
		Description  string `json:"error_description"`
	}
	// Errors of the decoder could quote the answer, so they are not passed on.
	valid := json.Unmarshal(body, &answer) == nil
	switch {
	case res.StatusCode == http.StatusOK && valid && answer.AccessToken != "" && answer.ExpiresIn > 0:
		return Token{
			Access: answer.AccessToken, Refresh: answer.RefreshToken,
			Expires: asked.Add(time.Duration(min(answer.ExpiresIn, 24*3600)) * time.Second),
		}, answer.Scope, nil
	case res.StatusCode == http.StatusBadRequest && valid && answer.Error == "invalid_grant":
		return t, "", &Error{Message: p.Name + " no longer allows Scrinium to use this account. Sign in again.", Revoked: true}
	case res.StatusCode >= 400 && res.StatusCode < 500 && valid && answer.Error != "":
		return t, "", &Error{Message: p.Refusal(answer.Error, answer.Description, secrets...)}
	default:
		return t, "", &Error{Message: fmt.Sprintf("%s cannot renew the access right now (status %d).", p.Name, res.StatusCode)}
	}
}

// Refusal describes an error of the provider. Its texts are shortened, and
// left out if they repeat one of the secrets.
func (p *Provider) Refusal(code, description string, secrets ...string) string {
	text := code
	if description != "" {
		text += ": " + description
	}
	for _, s := range secrets {
		if s != "" && strings.Contains(text, s) {
			return p.Name + " refused the request."
		}
	}
	text = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(text, ""))
	if r := []rune(text); len(r) > 300 {
		text = string(r[:300]) + "…"
	}
	return p.Name + " refused the request. It says: " + text
}
