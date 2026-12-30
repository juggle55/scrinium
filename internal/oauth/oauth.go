// Package oauth asks mail providers for permission to use an account: the
// authorization code flow of OAuth 2.0 (RFC 6749) with PKCE (RFC 7636), or signing in with a code
// that the user enters there, see code.go.
package oauth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/quote"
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
	CodeURL  string `json:"-"` // the same, for a code; only without a secret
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
	// PersonalSMTPHost replaces SMTPHost for personal accounts, if set.
	PersonalSMTPHost string `json:"-"`

	// What else the user can check if a server refuses the login, or the
	// provider the permission.
	IMAPHint, SMTPHint, ConsentHint phrase.Text `json:"-"`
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
		IMAPHint: phrase.WorkIMAPOff.Say(),
	}
}

// personalTenant is the directory of all personal Microsoft accounts.
// https://learn.microsoft.com/en-us/entra/identity-platform/id-token-claims-reference
const personalTenant = "9188040d-6c67-4c5b-b112-36a304b66dad"

// Microsoft is Outlook.com and Microsoft 365. tenant limits who can sign in. Without a secret, users
// sign in with a code.
func Microsoft(tenant, clientID, clientSecret string) *Provider {
	base := "https://login.microsoftonline.com/" + tenant + "/oauth2/v2.0/"
	return &Provider{
		ID: "microsoft", Name: "Microsoft",
		AuthURL:  base + "authorize",
		TokenURL: base + "token",
		CodeURL:  base + "devicecode",
		// openid tells personal accounts from others, as they use another SMTP
		// server. offline_access asks for a refresh token.
		Scopes: []string{"https://outlook.office.com/IMAP.AccessAsUser.All", "https://outlook.office.com/SMTP.Send", "offline_access", "openid"},
		// Otherwise it silently takes the account the browser is signed in with.
		AuthParams: url.Values{"prompt": {"select_account"}},
		ClientID:   clientID, ClientSecret: clientSecret,
		IMAPHost: "outlook.office365.com", IMAPPort: 993,
		SMTPHost: "smtp.office365.com", SMTPPort: 587, SMTPSecurity: connect.StartTLS,
		PersonalSMTPHost: "smtp-mail.outlook.com",
		IMAPHint:         phrase.Join(phrase.OutlookIMAPOff.Say(), phrase.WorkIMAPOff.Say()),
		SMTPHint:         phrase.WorkSMTPOff.Say(),
		ConsentHint:      phrase.WorkConsent.Say(),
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
	// Personal is true for a personal Microsoft account.
	Personal bool
}

// Error is a failure with a message meant for the user. It contains no
// tokens, codes or secrets.
type Error struct {
	Message phrase.Text
	// Revoked means that the permission is gone, so trying again is useless.
	Revoked bool
	Err     error
	expired bool   // the code from the sign-in page cannot be used any more
	code    string // of the provider, such as invalid_grant
}

func (e *Error) Error() string { return e.Message.String() }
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
		if e := (*Error)(nil); errors.As(err, &e) && e.expired {
			return Token{}, &Error{Message: phrase.SignInExpired.Say()}
		}
		return Token{}, err
	}
	return p.complete(t, scope)
}

// complete checks that a sign-in has given everything that Scrinium needs.
func (p *Provider) complete(t Token, scope string) (Token, error) {
	// If all scopes are granted, the provider may leave them out.
	if scope != "" {
		for _, s := range p.Scopes {
			if strings.HasPrefix(s, "https://") && !granted(scope, s) {
				return Token{}, &Error{Message: phrase.MailNotTicked.Say()}
			}
		}
	}
	if t.Refresh == "" {
		return Token{}, &Error{Message: phrase.ShortAccess.Say(p.Name)}
	}
	return t, nil
}

// granted looks for a scope in the answer. Microsoft does not document whether
// the answer names the server in front of it.
func granted(answer, scope string) bool {
	short := scope[strings.LastIndex(scope, "/")+1:]
	return slices.ContainsFunc(strings.Fields(answer), func(s string) bool {
		return strings.EqualFold(s, scope) || short != "" && strings.EqualFold(s, short)
	})
}

// Renew gets a new access token. If the answer has a new refresh token, it
// replaces the old one.
func (p *Provider) Renew(ctx context.Context, refresh string) (Token, error) {
	t, _, err := p.request(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}})
	return t, err
}

var client = &http.Client{
	Timeout: requestTimeout,
	// A redirect could take the secrets elsewhere.
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// post sends a form. The error of a connection is one for the user.
func (p *Provider) post(ctx context.Context, address string, form url.Values) (status int, body []byte, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, strings.NewReader(form.Encode()))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return 0, nil, &Error{Message: phrase.RenewalUnreachable.Say(p.Name), Err: err}
	}
	defer res.Body.Close()
	body, err = io.ReadAll(io.LimitReader(res.Body, maxAnswer))
	if err != nil {
		return 0, nil, &Error{Message: phrase.RenewalUnreachable.Say(p.Name), Err: err}
	}
	return res.StatusCode, body, nil
}

// failure is what providers answer instead of a token or a code.
type failure struct {
	Codes       []int  `json:"error_codes"` // only Microsoft
	Error       string `json:"error"`
	Description string `json:"error_description"`
}

func (p *Provider) request(ctx context.Context, form url.Values) (t Token, scope string, err error) {
	secrets := []string{p.ClientSecret, form.Get("code"), form.Get("code_verifier"), form.Get("refresh_token"), form.Get("device_code")}
	form.Set("client_id", p.ClientID)
	if !p.ByCode() {
		form.Set("client_secret", p.ClientSecret)
	}
	asked := time.Now()
	status, body, err := p.post(ctx, p.TokenURL, form)
	if err != nil {
		return t, "", err
	}

	var answer struct {
		failure
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int64  `json:"expires_in"`
		Scope        string `json:"scope"`
		IDToken      string `json:"id_token"`
	}
	// Errors of the decoder could quote the answer, so they are not passed on.
	valid := json.Unmarshal(body, &answer) == nil
	if status == http.StatusOK && valid && answer.AccessToken != "" && answer.ExpiresIn > 0 {
		return Token{
			Access: answer.AccessToken, Refresh: answer.RefreshToken,
			Expires:  asked.Add(time.Duration(min(answer.ExpiresIn, 24*3600)) * time.Second),
			Personal: tenantOf(answer.IDToken) == personalTenant,
		}, answer.Scope, nil
	}
	return t, "", p.failed(status, valid, answer.failure, form.Get("grant_type"), secrets...)
}

// failed says what an answer without a token or a code means.
func (p *Provider) failed(status int, valid bool, f failure, grant string, secrets ...string) *Error {
	refused := status >= 400 && status < 500 && valid && f.Error != ""
	has := func(codes ...int) bool {
		return slices.ContainsFunc(f.Codes, func(c int) bool { return slices.Contains(codes, c) })
	}
	switch {
	case !refused:
		return &Error{Message: phrase.RenewalFailed.Say(p.Name, strconv.Itoa(status))}
	case status == http.StatusBadRequest && slices.Contains(needSignIn, f.Error):
		if grant == "refresh_token" {
			return &Error{code: f.Error, Message: phrase.PermissionEnded.Say(p.Name), Revoked: true}
		}
		return &Error{
			code: f.Error, Message: p.Denied(f.Error, f.Description, secrets...),
			expired: f.Error == "invalid_grant" && !slices.ContainsFunc(f.Codes, isConsent),
		}
	case p.ByCode() && has(secretMissing, notPublic):
		return &Error{code: f.Error, Message: phrase.CodesNotAllowed.Say(p.Name)}
	case f.Error == "invalid_client" && has(secretExpired):
		return &Error{code: f.Error, Message: phrase.ClientSecretExpired.Say(p.Name)}
	case p.ByCode() && (f.Error == "invalid_client" || has(unknownClient)):
		return &Error{code: f.Error, Message: phrase.ClientUnknown.Say(p.Name)}
	case f.Error == "invalid_client":
		return &Error{code: f.Error, Message: phrase.ClientRefused.Say(p.Name)}
	}
	return &Error{code: f.Error, Message: p.Refusal(f.Error, f.Description, secrets...)}
}

// needSignIn are the errors that only the user can solve, by signing in again.
var needSignIn = []string{"invalid_grant", "interaction_required", "consent_required", "login_required"}

// Codes of Microsoft, without AADSTS in front of them.
// https://learn.microsoft.com/en-us/entra/identity-platform/reference-error-codes
const (
	secretExpired = 7000222
	secretMissing = 7000218 // the application does not allow public client flows
	notPublic     = 70002   // the same, for personal accounts
	unknownClient = 700016
)

func isConsent(code int) bool { return code == 65001 || code == 90094 }

// tenantOf reads the directory from an ID token. The token came directly from
// the provider over TLS, so its signature needs no check (OpenID Connect Core,
// 3.1.3.7). It only decides between two servers of the same provider.
func tenantOf(idToken string) string {
	parts := strings.Split(idToken, ".")
	if len(parts) != 3 {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	var claims struct {
		Tenant string `json:"tid"`
	}
	if err != nil || json.Unmarshal(payload, &claims) != nil {
		return ""
	}
	return claims.Tenant
}

// Denied describes why the provider did not let the user finish signing in.
func (p *Provider) Denied(code, description string, secrets ...string) phrase.Text {
	text := p.Refusal(code, description, secrets...)
	if p.ConsentHint == nil || code == "server_error" || code == "temporarily_unavailable" {
		return text
	}
	return phrase.Join(p.ConsentHint, text)
}

// Refusal describes an error of the provider. Its texts are shortened, and
// left out if they repeat one of the secrets.
func (p *Provider) Refusal(code, description string, secrets ...string) phrase.Text {
	text := code
	if description != "" {
		text += ": " + description
	}
	if text = quote.Line(text, secrets...); text == "" {
		return phrase.ProviderRefused.Say(p.Name)
	}
	return phrase.Join(phrase.ProviderRefused.Say(p.Name), phrase.ItSays.Say(text))
}
