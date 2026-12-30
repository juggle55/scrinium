package oauth_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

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

func TestCodes(t *testing.T) {
	t.Parallel()
	g := oauthtest.Start(t, oauthtest.ByCode, alice)
	signIns := oauth.NewSignIns()
	start := func() (oauth.Code, *oauth.Waiting) {
		c, err := g.Provider.NewCode(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		signIns.StartCode("s", oauth.Pending{Provider: g.Provider, UserID: 1}, c)
		w, ok := signIns.Waiting("s")
		if !ok || !w.Begin() || w.Begin() {
			t.Fatal("not only one looks after it")
		}
		return c, w
	}
	until := func(w *oauth.Waiting) (oauth.Token, error) {
		for {
			if token, waiting, err := w.Ask(t.Context()); !waiting {
				return token, err
			}
			time.Sleep(20 * time.Millisecond)
		}
	}

	c, w := start()
	if left := time.Until(c.Expires); left < 14*time.Minute || left > 15*time.Minute {
		t.Errorf("it counts for %v", left)
	}
	time.AfterFunc(1100*time.Millisecond, func() { g.Enter(c.Code, alice) }) //nolint:errcheck
	if token, err := until(w); err != nil || token.Refresh == "" || !token.Personal {
		t.Errorf("%v", err)
	}
	if _, err := until(w); err == nil || !strings.Contains(err.Error(), "expired") {
		t.Errorf("a second time: %v", err)
	}
	// Renewing works without a secret, too.
	if token, err := g.Provider.Renew(t.Context(), g.Grant(alice)); err != nil || token.Access == "" {
		t.Errorf("renewing: %v", err)
	}

	c, w = start()
	if err := g.Enter(c.Code, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := until(w); err == nil || !strings.Contains(err.Error(), "did not allow") {
		t.Errorf("refused: %v", err)
	}
}

// A provider that is in trouble, or wants to be asked less often, does not end a sign-in.
func TestCodeInTrouble(t *testing.T) {
	t.Parallel()
	var asked atomic.Int32
	var status int
	var answer string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/code" {
			io.WriteString(w, answer) //nolint:errcheck
			return
		}
		asked.Add(1)
		w.WriteHeader(status)
		io.WriteString(w, answer) //nolint:errcheck
	}))
	defer srv.Close()
	p := oauth.Microsoft("common", "id", "")
	p.TokenURL, p.CodeURL = srv.URL, srv.URL+"/code"

	for _, bad := range []string{
		`{}`, `nonsense`, `{"device_code":"d","user_code":"u","verification_uri":"http://microsoft.test","expires_in":900}`,
		`{"device_code":"d","user_code":"u","verification_uri":"javascript:alert(1)","expires_in":900}`,
		`{"device_code":"d","user_code":"u","verification_uri":"https://microsoft.test"}`,
	} {
		answer = bad
		if c, err := p.NewCode(t.Context()); err == nil {
			t.Errorf("%s: %+v", bad, c)
		}
	}
	for name, trouble := range map[string]struct {
		status int
		answer string
	}{"broken": {503, "x"}, "too often": {400, `{"error":"slow_down"}`}} {
		answer = `{"device_code":"d","user_code":"u","verification_uri":"https://microsoft.test","expires_in":900,"interval":1}`
		c, err := p.NewCode(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		signIns := oauth.NewSignIns()
		signIns.StartCode("s", oauth.Pending{Provider: p}, c)
		w, _ := signIns.Waiting("s")
		status, answer = trouble.status, trouble.answer
		asked.Store(0)
		for start := time.Now(); time.Since(start) < 2500*time.Millisecond; time.Sleep(10 * time.Millisecond) {
			if _, waiting, err := w.Ask(t.Context()); !waiting {
				t.Fatalf("%s: %v", name, err)
			}
		}
		if n := asked.Load(); n != 1 {
			t.Errorf("%s: asked %d times in 2.5 seconds, want 1", name, n)
		}
	}
}
