package accounts

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/oauth"
	"github.com/juggle55/scrinium/internal/oauth/oauthtest"
	"github.com/juggle55/scrinium/internal/secrets"
)

func TestMain(m *testing.M) { oauthtest.Main(m) }

const alice = "alice@gmail.test"

var ctx = context.Background()

func setup(t *testing.T) (g *oauthtest.Google, database *sql.DB, box *secrets.Box) {
	t.Helper()
	g = oauthtest.Start(t, alice)
	database, err := db.Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	if _, err := database.Exec(`INSERT INTO users (id, name, password_hash) VALUES (1, 'alice', 'x')`); err != nil {
		t.Fatal(err)
	}
	if box, err = secrets.New(make([]byte, 32)); err != nil {
		t.Fatal(err)
	}
	return g, database, box
}

// signedIn stores an account that has no access token yet.
func signedIn(t *testing.T, s *Store, g *oauthtest.Google) Account {
	t.Helper()
	a, err := s.SignIn(ctx, oauth.Pending{Provider: g.Provider, UserID: 1, Email: alice}, oauth.Token{Refresh: g.Grant(alice)})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func connectIMAP(s *Store, id int64) error {
	a, err := s.ForSync(ctx, id)
	if err != nil {
		return err
	}
	c, err := connect.IMAP(ctx, a.IMAP, nil)
	if err == nil {
		c.Close()
	}
	return err
}

func TestOneRenewalForManyConnections(t *testing.T) {
	g, database, box := setup(t)
	s := NewStore(database, box, g.Provider)
	a := signedIn(t, s, g)
	g.Set(oauthtest.Knobs{Delay: 50 * time.Millisecond})
	all := func() {
		t.Helper()
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() {
				if err := connectIMAP(s, a.ID); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
	}
	all()
	if n := g.Renewals(); n != 1 {
		t.Errorf("%d renewals, want 1", n)
	}
	// The server may refuse a token that should still be valid.
	g.EndAccess()
	all()
	if n := g.Renewals(); n != 2 {
		t.Errorf("%d renewals after the token ended early, want 2", n)
	}
}

func TestTokensAreRenewedBeforeTheyExpire(t *testing.T) {
	g, database, box := setup(t)
	s := NewStore(database, box, g.Provider)
	a := signedIn(t, s, g)
	g.Set(oauthtest.Knobs{Lifetime: renewBefore})
	for range 2 {
		if err := connectIMAP(s, a.ID); err != nil {
			t.Fatal(err)
		}
	}
	if n := g.Renewals(); n != 2 {
		t.Errorf("%d renewals, want 2", n)
	}
}

func TestRefusedTokensDoNotLoop(t *testing.T) {
	g, database, box := setup(t)
	s := NewStore(database, box, g.Provider)
	a := signedIn(t, s, g)
	g.Set(oauthtest.Knobs{RefuseAll: true})
	var refused *connect.Error
	if err := connectIMAP(s, a.ID); !errors.As(err, &refused) || refused.Kind != connect.Login {
		t.Errorf("got %v, want a refused login", err)
	}
	if g.Renewals() != 2 || g.Logins() != 2 {
		t.Errorf("%d renewals and %d logins, want 2 of each", g.Renewals(), g.Logins())
	}
}

func TestEndedPermission(t *testing.T) {
	g, database, box := setup(t)
	s := NewStore(database, box, g.Provider)
	a := signedIn(t, s, g)

	// A passing failure keeps the refresh token.
	g.Set(oauthtest.Knobs{Status: 500})
	var failed *connect.Error
	if err := connectIMAP(s, a.ID); !errors.As(err, &failed) || failed.Kind != connect.Other {
		t.Errorf("status 500: %v", err)
	}
	g.Set(oauthtest.Knobs{})
	if err := connectIMAP(s, a.ID); err != nil {
		t.Errorf("after status 500: %v", err)
	}

	g.Revoke()
	if err := connectIMAP(s, a.ID); !errors.As(err, &failed) || failed.Kind != connect.SignIn {
		t.Errorf("revoked: %v", err)
	}
	renewals := g.Renewals()
	s = NewStore(database, box, g.Provider) // like after a restart
	var signIn *SignInError
	if err := connectIMAP(s, a.ID); !errors.As(err, &signIn) || g.Renewals() != renewals {
		t.Errorf("after a restart: %v, %d more renewals", err, g.Renewals()-renewals)
	}
	if got, _ := s.Get(ctx, 1, a.ID); !got.NeedsSignIn || got.HasPassword || got.Provider != "google" {
		t.Errorf("got %+v", got)
	}

	if _, err := s.SignIn(ctx, oauth.Pending{Provider: g.Provider, UserID: 1, AccountID: a.ID, Email: alice}, oauth.Token{Refresh: g.Grant(alice)}); err != nil {
		t.Fatal(err)
	}
	if err := connectIMAP(s, a.ID); err != nil {
		t.Errorf("after signing in again: %v", err)
	}
}

// An answer for an old refresh token must not delete the new one.
func TestSigningInWhileTheOldPermissionEnds(t *testing.T) {
	g, database, box := setup(t)
	s := NewStore(database, box, g.Provider)
	a := signedIn(t, s, g)
	g.Revoke()
	g.Set(oauthtest.Knobs{Delay: 200 * time.Millisecond})
	done := make(chan error)
	go func() { done <- connectIMAP(s, a.ID) }()
	time.Sleep(50 * time.Millisecond)
	if _, err := s.SignIn(ctx, oauth.Pending{Provider: g.Provider, UserID: 1, AccountID: a.ID, Email: alice}, oauth.Token{Refresh: g.Grant(alice)}); err != nil {
		t.Fatal(err)
	}
	<-done
	if err := connectIMAP(s, a.ID); err != nil {
		t.Errorf("the new permission is gone: %v", err)
	}
}

func TestPasswordsAndTokensAreNotMixedUp(t *testing.T) {
	g, database, box := setup(t)
	s := NewStore(database, box, g.Provider)
	a := signedIn(t, s, g)
	if _, err := database.Exec(`UPDATE accounts SET auth_method = 'password', oauth_provider = NULL`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ForSync(ctx, a.ID); !errors.Is(err, ErrPasswordNeeded) {
		t.Errorf("a token was used as password: %v", err)
	}
	password := oauthtest.AppPassword
	if _, err := s.Update(ctx, 1, a.ID, func(*Settings) error { return nil }, &password); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`UPDATE accounts SET auth_method = 'xoauth2', oauth_provider = 'google'`); err != nil {
		t.Fatal(err)
	}
	if err := connectIMAP(s, a.ID); err == nil || g.Renewals() != 0 {
		t.Errorf("a password was sent as token: %v", err)
	}
}

func TestWithoutConfigurationOrEncryption(t *testing.T) {
	g, database, box := setup(t)
	s := NewStore(database, box, g.Provider)
	a := signedIn(t, s, g)
	var missing *NotConfiguredError
	if err := connectIMAP(NewStore(database, box), a.ID); !errors.As(err, &missing) || Explain(err) == "" {
		t.Errorf("without configuration: %v", err)
	}
	if err := connectIMAP(s, a.ID); err != nil {
		t.Errorf("configured again: %v", err)
	}
	if err := connectIMAP(NewStore(database, nil, g.Provider), a.ID); !errors.Is(err, secrets.ErrNoKey) {
		t.Errorf("without key: %v", err)
	}
	sync, err := s.ForSync(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	sync.IMAP.Security = connect.None
	logins := g.Logins()
	if _, err := connect.IMAP(ctx, sync.IMAP, nil); err == nil || !strings.Contains(err.Error(), "encrypted") || g.Logins() != logins {
		t.Errorf("without encryption: %v", err)
	}
}

// Switching must not load all mail again, unless it is another mailbox.
func TestSwitchingKeepsTheCacheOfTheSameMailbox(t *testing.T) {
	g, database, box := setup(t)
	g.Provider.OldIMAPHosts = []string{"imap.googlemail.com"}
	s := NewStore(database, box, g.Provider)
	for _, c := range []struct {
		username, host string
		kept           int
	}{
		{alice, "imap.googlemail.com", 1},
		{"Alice@Gmail.test", g.Provider.IMAPHost, 1},
		{"alice", g.Provider.IMAPHost, 0},
	} {
		a, err := s.Create(ctx, 1, Settings{Email: alice, Username: c.username,
			IMAPHost: c.host, IMAPPort: g.Provider.IMAPPort, IMAPSecurity: connect.TLS,
			SMTPHost: "smtp.googlemail.com", SMTPPort: 465, SMTPSecurity: connect.TLS}, "x")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := database.Exec(`INSERT INTO mailboxes (account_id, name) VALUES (?, 'INBOX')`, a.ID); err != nil {
			t.Fatal(err)
		}
		p := oauth.Pending{Provider: g.Provider, UserID: 1, AccountID: a.ID}
		if err := s.PrepareSignIn(ctx, &p); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SignIn(ctx, p, oauth.Token{Refresh: g.Grant(alice)}); err != nil {
			t.Fatal(err)
		}
		var kept int
		if err := database.QueryRow(`SELECT count(*) FROM mailboxes WHERE account_id = ?`, a.ID).Scan(&kept); err != nil || kept != c.kept {
			t.Errorf("%s at %s: %d folders kept, want %d, %v", c.username, c.host, kept, c.kept, err)
		}
		if err := connectIMAP(s, a.ID); (err == nil) != (c.username != "Alice@Gmail.test") {
			t.Errorf("%s: %v", c.username, err) // the simulated server cares about case
		}
	}
}
