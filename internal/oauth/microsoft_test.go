package oauth_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/juggle55/scrinium/internal/oauth"
	"github.com/juggle55/scrinium/internal/oauth/oauthtest"
)

func TestPersonalAccountsAreRecognised(t *testing.T) {
	g := oauthtest.Start(t, "microsoft", alice)
	for _, work := range []bool{false, true} {
		g.Set(oauthtest.Knobs{Work: work})
		token, err := g.Provider.Exchange(context.Background(), redirect, code(t, g, "v"), "v")
		if err != nil || token.Personal == work {
			t.Errorf("work = %v: personal = %v, %v", work, token.Personal, err)
		}
	}
}

func TestMicrosoftAnswers(t *testing.T) {
	var status int
	var answer string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		io.WriteString(w, answer) //nolint:errcheck
	}))
	defer srv.Close()
	p := oauth.Microsoft("common", "id", "client-secret")
	p.TokenURL = srv.URL
	exchange := func() (oauth.Token, error) { return p.Exchange(context.Background(), redirect, "c", "v") }
	renew := func() (oauth.Token, error) { return p.Renew(context.Background(), "r") }

	for _, c := range []struct {
		name    string
		call    func() (oauth.Token, error)
		status  int
		answer  string
		want    string
		revoked bool
	}{
		{"secret expired", renew, 401, `{"error":"invalid_client","error_codes":[7000222]}`, "has expired", false},
		{"secret expired when signing in", exchange, 401, `{"error":"invalid_client","error_codes":[7000222]}`, "has expired", false},
		{"wrong secret", renew, 401, `{"error":"invalid_client","error_codes":[7000215]}`, "client ID or secret", false},
		{"approval required", exchange, 400, `{"error":"invalid_grant","error_codes":[65001],"error_description":"AADSTS65001: x"}`, "approve Scrinium", false},
		{"code expired", exchange, 400, `{"error":"invalid_grant","error_codes":[70008]}`, "start again", false},
		{"another step needed", renew, 400, `{"error":"interaction_required"}`, "Sign in again", true},
		{"permission ended", renew, 400, `{"error":"invalid_grant","error_codes":[50173]}`, "Sign in again", true},
	} {
		status, answer = c.status, c.answer
		_, err := c.call()
		var failed *oauth.Error
		if !errors.As(err, &failed) || failed.Revoked != c.revoked || !strings.Contains(failed.Message.String(), c.want) {
			t.Errorf("%s: %v", c.name, err)
		}
	}

	status = 200
	for scope, ok := range map[string]bool{
		"https://outlook.office.com/imap.accessasuser.all https://outlook.office.com/smtp.send": true,
		"IMAP.AccessAsUser.All SMTP.Send": true,
		"IMAP.AccessAsUser.All":           false,
	} {
		answer = `{"access_token":"a","refresh_token":"r","expires_in":3600,"scope":"` + scope + `","id_token":"broken"}`
		if token, err := exchange(); (err == nil) != ok || token.Personal {
			t.Errorf("scope %q: %v", scope, err)
		}
	}
}
