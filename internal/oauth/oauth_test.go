package oauth_test

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/juggle55/scrinium/internal/oauth"
	"github.com/juggle55/scrinium/internal/oauth/oauthtest"
)

func TestMain(m *testing.M) { oauthtest.Main(m) }

const alice, redirect = "alice@gmail.test", "https://scrinium.test/callback"

// code goes through the sign-in page.
func code(t *testing.T, g *oauthtest.Sim, verifier string) string {
	t.Helper()
	back, err := g.Agree(g.Provider.SignInURL(redirect, "state", verifier, alice), alice)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(back)
	if u.Query().Get("state") != "state" {
		t.Errorf("came back to %s", back)
	}
	return u.Query().Get("code")
}

func TestExchangeAndRenew(t *testing.T) { oauthtest.Each(t, testExchangeAndRenew) }

func testExchangeAndRenew(t *testing.T, id string) {
	g, ctx := oauthtest.Start(t, id, alice), context.Background()
	c := code(t, g, "verifier")
	token, err := g.Provider.Exchange(ctx, redirect, c, "verifier")
	if err != nil || token.Access == "" || token.Refresh == "" || token.Expires.IsZero() {
		t.Fatalf("%+v, %v", token, err)
	}
	var failed *oauth.Error
	if _, err := g.Provider.Exchange(ctx, redirect, c, "verifier"); !errors.As(err, &failed) || failed.Revoked || !strings.Contains(failed.Message.String(), "start again") {
		t.Errorf("code used twice: %v", err)
	}
	if _, err := g.Provider.Exchange(ctx, redirect, code(t, g, "verifier"), "other"); err == nil {
		t.Error("wrong PKCE verifier accepted")
	}

	again, err := g.Provider.Renew(ctx, token.Refresh)
	if err != nil || again.Access == "" || again.Access == token.Access {
		t.Errorf("renewed: %v", err)
	}
	g.Revoke()
	if _, err = g.Provider.Renew(ctx, token.Refresh); !errors.As(err, &failed) || !failed.Revoked {
		t.Errorf("after the permission ended: %v", err)
	}
}

func TestIncompletePermission(t *testing.T) { oauthtest.Each(t, testIncompletePermission) }

func testIncompletePermission(t *testing.T, id string) {
	g := oauthtest.Start(t, id, alice)
	for name, k := range map[string]oauthtest.Knobs{
		"tick the permission": {Scope: "openid email"},
		"short time":          {NoRefresh: true},
	} {
		g.Set(k)
		if _, err := g.Provider.Exchange(context.Background(), redirect, code(t, g, "v"), "v"); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Only invalid_grant may cost the user the stored permission.
func TestPassingFailures(t *testing.T) { oauthtest.Each(t, testPassingFailures) }

func testPassingFailures(t *testing.T, id string) {
	g := oauthtest.Start(t, id, alice)
	refresh := g.Grant(alice)
	for _, k := range []oauthtest.Knobs{
		{Status: 500, Answer: `{"error":"invalid_grant"}`},
		{Status: 503, Answer: "<html>"},
		{Status: 429, Answer: `{"error":"rate_limited"}`},
		{Status: 401, Answer: `{"error":"invalid_client"}`},
		{Status: 400, Answer: `{"error":"x","error_description":"got ` + refresh + `"}`},
		{Status: 302, Answer: ``},
		{Status: 200, Answer: `{"access_token":""}`},
		{Status: 200, Answer: `{"access_token":"` + refresh + ``},
	} {
		g.Set(k)
		_, err := g.Provider.Renew(context.Background(), refresh)
		var failed *oauth.Error
		if !errors.As(err, &failed) || failed.Revoked || strings.Contains(err.Error(), oauthtest.Mark) || strings.Contains(err.Error(), oauthtest.ClientSecret) {
			t.Errorf("%d %s: %v", k.Status, k.Answer, err)
		}
	}
	g.Close()
	var failed *oauth.Error
	if _, err := g.Provider.Renew(context.Background(), refresh); !errors.As(err, &failed) || failed.Revoked {
		t.Errorf("unreachable: %v", err)
	}
}

func TestRefusalIsSafeToShow(t *testing.T) {
	got := oauth.Google("", "").Refusal("server_error", "a\x00b\n"+strings.Repeat("x", 1000)).String()
	if !strings.Contains(got, "server_error: ab x") || len([]rune(got)) > 400 {
		t.Errorf("%q", got)
	}
}
