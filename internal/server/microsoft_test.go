package server

import (
	"strings"
	"testing"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/oauth/oauthtest"
)

func TestMicrosoftServersForSending(t *testing.T) {
	s := newSignInServer(t, "microsoft")
	for _, work := range []bool{false, true} {
		s.g.Set(oauthtest.Knobs{Work: work})
		want := s.g.Provider.PersonalSMTPHost
		if work {
			want = s.g.Provider.SMTPHost
		}
		r := s.signIn(newAccountAt, gmailAlice)
		if r.Error != nil {
			t.Fatalf("work = %v: %+v", work, r)
		}
		if a := s.account(r.AccountID); a.Mail.SMTPHost != want {
			t.Errorf("work = %v: sends through %s, want %s", work, a.Mail.SMTPHost, want)
		}
	}
}

func TestSendingSwitchedOff(t *testing.T) {
	s := newSignInServer(t, "microsoft")
	s.g.Set(oauthtest.Knobs{Work: true, SMTPError: "Authentication unsuccessful, SmtpClientAuthentication is disabled for the Tenant."})
	r := s.signIn(newAccountAt, gmailAlice)
	for _, want := range []string{"does not let Scrinium send", "is disabled for the Tenant", "Authenticated SMTP"} {
		if !strings.Contains(r.Error.String(), want) {
			t.Errorf("without %q: %s", want, r.Error)
		}
	}
	if list := decode[[]accounts.Account](t, s.call(s.alice, "GET", "/api/v1/accounts", "", 200)); len(list) != 0 {
		t.Errorf("the account was added: %+v", list)
	}
}

func TestApprovalRequired(t *testing.T) {
	s := newSignInServer(t, "microsoft")
	back := "/api/v1/oauth/callback?state=" + stateOf(t, s.start(newAccountAt)) + "&error=access_denied&error_description=AADSTS90094%3A+Administrator+consent+is+required."
	if r := s.comeBack(s.alice, back); !strings.Contains(r.Error.String(), "approve Scrinium") || !strings.Contains(r.Error.String(), "AADSTS90094") {
		t.Errorf("%+v", r)
	}
}

// Outlook.com sometimes refuses valid tokens. The account is stored anyway,
// and never asks to sign in again because of that.
func TestAuthenticatedButNotConnected(t *testing.T) {
	s := newSignInServer(t, "microsoft")
	if err := s.g.Append(gmailAlice, hello); err != nil {
		t.Fatal(err)
	}
	s.g.Set(oauthtest.Knobs{NotConnected: 1000})
	r := s.signIn(newAccountAt, gmailAlice)
	if r.Error != nil || r.AccountID == 0 {
		t.Fatalf("result %+v", r)
	}
	s.eventually("syncing waits to retry", func() bool { return s.state(r.AccountID) == "retrying" })
	if e := s.opts.Sync.Status(r.AccountID).LastError.String(); !strings.Contains(e, "keeps trying") || s.account(r.AccountID).Mail.NeedsSignIn {
		t.Errorf("status: %s", e)
	}
	s.g.Set(oauthtest.Knobs{NotConnected: 1})
	s.opts.Sync.Refresh(r.AccountID)
	s.eventually("mail is synced", func() bool { return len(s.inbox()) == 1 })
	s.g.Set(oauthtest.Knobs{LaterToo: true})
	s.opts.Sync.Refresh(r.AccountID)
	s.eventually("the failure after the login is explained", func() bool {
		st := s.opts.Sync.Status(r.AccountID)
		return st.State == "retrying" && strings.Contains(st.LastError.String(), "keeps trying")
	})
	if s.g.Renewals() != 0 {
		t.Errorf("%d needless renewals", s.g.Renewals())
	}
}
