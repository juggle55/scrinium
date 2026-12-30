package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/phrase"
)

// Signing in with a code (RFC 8628): the user enters it on a page of the provider, in any browser.
// It needs neither an address that the provider can send the browser to, nor a secret.

// Code is what the user has to enter, and where.
type Code struct {
	Code    string    `json:"code"`
	Page    string    `json:"page"`
	Expires time.Time `json:"expires"`

	device string        // stands for the code when Scrinium asks. Never log it.
	pause  time.Duration // between two questions
}

const (
	usualPause   = 5 * time.Second // of RFC 8628, if the provider names none
	longestCode  = 30 * time.Minute
	maxCodeRunes = 32
)

// ByCode reports whether users sign in with a code, because there is no secret.
func (p *Provider) ByCode() bool { return p.ClientSecret == "" }

// NewCode asks the provider for a code.
func (p *Provider) NewCode(ctx context.Context) (Code, error) {
	asked := time.Now()
	res, body, err := p.post(ctx, p.CodeURL, url.Values{"client_id": {p.ClientID}, "scope": {strings.Join(p.Scopes, " ")}})
	if err != nil {
		return Code{}, err
	}
	var answer struct {
		failure
		Device  string `json:"device_code"`
		User    string `json:"user_code"`
		Page    string `json:"verification_uri"`
		Expires int64  `json:"expires_in"`
		Pause   int64  `json:"interval"`
	}
	valid := json.Unmarshal(body, &answer) == nil
	if res != http.StatusOK || !valid || answer.Device == "" || answer.User == "" {
		return Code{}, p.failed(res, valid, answer.failure, "")
	}
	// The user goes there and enters a password.
	page, err := url.Parse(answer.Page)
	if err != nil || page.Scheme != "https" || page.Host == "" || len([]rune(answer.User)) > maxCodeRunes || answer.Expires <= 0 {
		return Code{}, &Error{Message: phrase.ProviderRefused.Say(p.Name), Err: errors.New("unusable answer to the question for a code")}
	}
	c := Code{Code: answer.User, Page: answer.Page, device: answer.Device, pause: usualPause,
		Expires: asked.Add(min(time.Duration(answer.Expires)*time.Second, longestCode))}
	if answer.Pause > 0 {
		c.pause = min(time.Duration(answer.Pause)*time.Second, time.Minute)
	}
	return c, nil
}

// errWaiting means that the user has not entered the code yet.
var errWaiting = errors.New("the code was not entered yet")

// redeem turns a code into tokens once the user has entered it. slower means that the provider
// wants to be asked less often.
func (p *Provider) redeem(ctx context.Context, c Code) (t Token, slower bool, err error) {
	t, scope, err := p.request(ctx, url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}, "device_code": {c.device}})
	if err == nil {
		t, err = p.complete(t, scope)
		return t, false, err
	}
	var failed *Error
	if !errors.As(err, &failed) {
		return Token{}, false, err
	}
	switch failed.code {
	case "authorization_pending":
		return Token{}, false, errWaiting
	case "slow_down":
		return Token{}, true, errWaiting
	case "authorization_declined", "access_denied":
		return Token{}, false, &Error{Message: phrase.YouDidNotAllow.Say(p.Name)}
	case "expired_token", "bad_verification_code":
		return Token{}, false, &Error{Message: phrase.SignInExpired.Say()}
	case "":
		// Nothing was said about the code: the provider cannot be reached, or is in trouble.
		return Token{}, true, errWaiting
	}
	if failed.expired {
		return Token{}, false, &Error{Message: phrase.SignInExpired.Say()}
	}
	return Token{}, false, err
}
