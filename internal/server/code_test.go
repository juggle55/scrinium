package server

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/oauth/oauthtest"
)

func TestCodeBelongsToTheSession(t *testing.T) {
	s := newSignInServer(t, oauthtest.ByCode)
	old, code := s.startCode(newAccountAt), s.startCode(newAccountAt)
	if code.Page != "https://microsoft.test/link" || code.Code == "" || code.Code == old.Code || code.Expires.IsZero() {
		t.Errorf("code %+v", code)
	}
	if r := s.askForCode(s.alice); !r.Waiting || r.AccountID != 0 || r.Error != nil {
		t.Errorf("before it is entered: %+v", r)
	}
	if r := s.askForCode(s.bob); r.Waiting || !strings.Contains(r.Error.String(), "expired") {
		t.Errorf("another user: %+v", r)
	}
	// The one before does not count any more.
	if err := s.g.Enter(old.Code, gmailAlice); err != nil {
		t.Fatal(err)
	}
	if r := s.askForCode(s.alice); !r.Waiting {
		t.Errorf("the old code: %+v", r)
	}
	if err := s.g.Enter(code.Code, gmailAlice); err != nil {
		t.Fatal(err)
	}
	if r := s.untilEntered(); r.Error != nil || r.AccountID == 0 {
		t.Errorf("result %+v", r)
	}
	if r := s.askForCode(s.alice); !strings.Contains(r.Error.String(), "expired") {
		t.Errorf("a second time: %+v", r)
	}
	if list := decode[[]accounts.Account](t, s.call(s.alice, "GET", "/api/v1/accounts", "", 200)); len(list) != 1 {
		t.Errorf("%d accounts, want 1", len(list))
	}
}

// The provider hands out the tokens only once. If the browser is gone at that moment, they must not be lost.
func TestBrowserGoesWhileTheCodeCounts(t *testing.T) {
	s := newSignInServer(t, oauthtest.ByCode)
	if err := s.g.Enter(s.startCode(newAccountAt).Code, gmailAlice); err != nil {
		t.Fatal(err)
	}
	s.g.Set(oauthtest.Knobs{Delay: 300 * time.Millisecond})
	s.eventually("it is finished", func() bool {
		ctx, leave := context.WithTimeout(t.Context(), 150*time.Millisecond)
		defer leave()
		r := httptest.NewRequestWithContext(ctx, "POST", "/api/v1/oauth/code", nil)
		r.Header.Set("Origin", "https://"+r.Host)
		r.AddCookie(s.alice)
		s.h.ServeHTTP(httptest.NewRecorder(), r)
		return ctx.Err() != nil
	})
	if n := 0; s.db.QueryRow(`SELECT COUNT(*) FROM accounts`).Scan(&n) != nil || n != 1 {
		t.Errorf("%d accounts, want 1", n)
	}
	if r := s.askForCode(s.alice); r.Error != nil || r.AccountID == 0 {
		t.Errorf("afterwards: %+v", r)
	}
}

func TestCodesNotAllowed(t *testing.T) {
	s := newSignInServer(t, oauthtest.ByCode)
	s.g.Set(oauthtest.Knobs{Private: true})
	if r := s.signIn(newAccountAt, gmailAlice); !strings.Contains(r.Error.String(), "public client flows") {
		t.Errorf("%+v", r)
	}
	s.g.Provider.ClientID = "other"
	if body := s.call(s.alice, "POST", "/api/v1/oauth/microsoft/start", newAccountAt, 502).Body.String(); !strings.Contains(body, "clientUnknown") {
		t.Errorf("unknown client: %s", body)
	}
}
