package accounts

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/pace"
)

func TestRounds(t *testing.T) {
	t.Parallel()
	s, database := newStore(t)
	a, err := s.Create(t.Context(), 1, Settings{Name: "A", Enabled: true, Mail: mailSettings()}, MailPassword("x"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		folders, dav       int // of the user
		ownFolders, ownDAV int // of the account
		floor              int
		want               string // folders, inbox without IDLE, calendars
	}{
		{5, 2, 0, 0, 1, "5m 1m 2m"},
		{1, 60, 0, 0, 1, "1m 1m 60m"},
		{15, 5, 0, 0, 1, "15m 15m 5m"}, // whoever wants to spare the server means the inbox, too
		{15, 5, 2, 30, 1, "2m 1m 30m"},
		{1, 1, 60, 0, 1, "60m 60m 1m"},
		{5, 2, 0, 0, 5, "5m 5m 5m"}, // chosen before the administrator has set it
		{1, 1, 2, 60, 30, "30m 30m 60m"},
	} {
		s.SetMinPace(c.floor)
		_, err := database.Exec(`UPDATE user_settings SET sync_folders_minutes = ?, sync_dav_minutes = ? WHERE user_id = 1`, c.folders, c.dav)
		_, err2 := database.Exec(`UPDATE accounts SET sync_folders_minutes = ?, sync_dav_minutes = ?`, c.ownFolders, c.ownDAV)
		if err := errors.Join(err, err2); err != nil {
			t.Fatal(err)
		}
		r := s.RoundsOf(t.Context(), a.ID)
		if got := fmt.Sprintf("%.0fm %.0fm %.0fm", r.Folders.Minutes(), r.Inbox.Minutes(), r.DAV.Minutes()); got != c.want {
			t.Errorf("%+v: %s", c, got)
		}
	}
	if r := s.RoundsOf(t.Context(), 99); r.Folders != 30*time.Minute {
		t.Errorf("without an account: %+v", r)
	}
}

func TestSetPace(t *testing.T) {
	t.Parallel()
	s, database := newStore(t)
	a, err := s.Create(t.Context(), 1, Settings{Name: "A", Enabled: true, Mail: mailSettings()}, MailPassword("x"))
	if err != nil {
		t.Fatal(err)
	}
	if a.Pace != (Pace{}) {
		t.Errorf("a new account has %+v", a.Pace)
	}
	if err := s.SetPace(t.Context(), 1, a.ID, Pace{1, 60}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPace(t.Context(), 2, a.ID, Pace{}); !errors.Is(err, ErrNotFound) {
		t.Errorf("of someone else: %v", err)
	}
	s.SetMinPace(15)
	var refused *invalid.Error
	for _, bad := range []Pace{{1, 5}, {2, 60}, {3, 60}, {-1, 60}} {
		if err := s.SetPace(t.Context(), 1, a.ID, bad); !errors.As(err, &refused) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	// What was there before can stay, while the other one changes.
	if err := s.SetPace(t.Context(), 1, a.ID, Pace{1, 15}); err != nil {
		t.Error(err)
	}
	// Another change of the account leaves it alone.
	if a, err = s.Update(t.Context(), 1, a.ID, func(in *Settings) error { in.Name = "B"; return nil }, Passwords{}); err != nil || a.Pace != (Pace{1, 15}) {
		t.Errorf("%+v %v", a.Pace, err)
	}
	// The database has the same list.
	for n := range 100 {
		for _, column := range []string{"sync_folders_minutes", "sync_dav_minutes"} {
			_, user := database.Exec(`UPDATE user_settings SET `+column+` = ? WHERE user_id = 1`, n)
			_, account := database.Exec(`UPDATE accounts SET `+column+` = ? WHERE id = 1`, n)
			if pace.Known(n) != (user == nil) || (n == 0 || pace.Known(n)) != (account == nil) {
				t.Errorf("%s = %d: %v, %v", column, n, user, account)
			}
			if user != nil && !strings.Contains(user.Error(), "settings_sync") {
				t.Error(user)
			}
		}
	}
}
