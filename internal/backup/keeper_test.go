package backup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newKeeper(t *testing.T) (k *Keeper, names func() string) {
	b := newBench(t)
	b.exec(alice)
	k = NewKeeper(b.path, t.TempDir(), 3)
	return k, func() string {
		entries, err := os.ReadDir(k.dir)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, e := range entries {
			out = append(out, strings.TrimSuffix(strings.TrimPrefix(e.Name(), "scrinium-2026-"), ".db"))
		}
		return strings.Join(out, " ")
	}
}

func TestKeeperMakesOneEachNight(t *testing.T) {
	k, names := newKeeper(t)
	if s := k.State(); !s.Enabled || s.LastAt != "" || s.Error != nil {
		t.Errorf("before the first one: %+v", s)
	}
	for _, step := range []struct{ at, want string }{
		{"2026-12-20 14:00", "12-20"}, // the first one at once
		{"2026-12-20 23:50", "12-20"},
		{"2026-12-21 02:59", "12-20"},
		{"2026-12-21 03:00", "12-20 12-21"},
		{"2026-12-21 03:10", "12-20 12-21"},
		{"2026-12-22 03:05", "12-20 12-21 12-22"},
		{"2026-12-24 01:00", "12-21 12-22 12-24"}, // makes up for the 23rd
		{"2026-12-24 03:00", "12-21 12-22 12-24"},
		{"2026-12-25 03:00", "12-22 12-24 12-25"},
	} {
		k.now = func() time.Time { at, _ := time.Parse("2006-01-02 15:04", step.at); return at }
		k.look(t.Context())
		if got := names(); got != step.want {
			t.Errorf("%s: %s, want %s", step.at, got, step.want)
		}
	}
	if s := k.State(); s.LastAt == "" || s.Size == 0 || s.Error != nil {
		t.Errorf("%+v", s)
	}
}

func TestKeeperTouchesNothingElse(t *testing.T) {
	k, names := newKeeper(t)
	k.keep = 1
	k.now = func() time.Time { return now }
	others := []string{"scrinium-2026-01-01.db.bak", "scrinium-2026-01-01 (1).db", "scrinium-2026-13-01.db", "scrinium-2026-1-1.db", "my-scrinium-2026-01-01.db", "scrinium.db", "notes.partial", "scrinium-2026-01-01.DB"}
	for _, name := range append(others, "scrinium-2026-01-02.db", "scrinium-2026-01-03.db.partial") {
		if err := os.WriteFile(filepath.Join(k.dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(k.dir, "scrinium-2026-01-04.db"), 0o700); err != nil {
		t.Fatal(err)
	}
	k.look(t.Context())
	for _, name := range append(others, "scrinium-2026-01-04.db", "scrinium-2026-12-26.db") {
		if _, err := os.Stat(filepath.Join(k.dir, name)); err != nil {
			t.Error(err)
		}
	}
	if n := len(strings.Fields(names())); n != len(others)+2+1 { // one has a space
		t.Errorf("left: %s", names())
	}
}

func TestKeeperSaysWhatWentWrong(t *testing.T) {
	k, names := newKeeper(t)
	at := now
	k.now = func() time.Time { return at }
	dir := k.dir
	k.dir = filepath.Join(dir, "gone")
	k.look(t.Context())
	if s := k.State(); s.Error == nil || s.Error[0].Code != "backupNotWritable" {
		t.Errorf("%+v", s)
	}
	k.dir = dir
	at = at.Add(retry / 2)
	k.look(t.Context())
	if names() != "" {
		t.Error("did not wait")
	}
	at = at.Add(retry)
	k.look(t.Context())
	if s := k.State(); names() != "12-26" || s.Error != nil {
		t.Errorf("%s, %+v", names(), s)
	}

	// The old ones stay when there is no new one.
	k.keep = 1
	if err := os.WriteFile(k.database, []byte(strings.Repeat("junk", 5000)), 0o600); err != nil {
		t.Fatal(err)
	}
	at = at.AddDate(0, 0, 1)
	k.look(t.Context())
	if s := k.State(); names() != "12-26" || s.Error == nil || s.LastAt == "" {
		t.Errorf("%s, %+v", names(), s)
	}
	if s := (*Keeper)(nil).State(); s.Enabled {
		t.Errorf("without a directory: %+v", s)
	}
}

// The clock was wrong once. That must not end the backups until this day comes.
func TestKeeperAfterAWrongClock(t *testing.T) {
	k, names := newKeeper(t)
	for _, step := range []struct{ at, want string }{
		{"2026-12-30 04:00", "12-30"},
		{"2026-12-20 04:00", "12-20 12-30"},
		{"2026-12-20 05:00", "12-20 12-30"},
		{"2026-12-21 04:00", "12-20 12-21 12-30"},
		{"2026-12-22 04:00", "12-20 12-21 12-22 12-30"},
		{"2026-12-23 04:00", "12-21 12-22 12-23 12-30"},
	} {
		k.now = func() time.Time { at, _ := time.Parse("2006-01-02 15:04", step.at); return at }
		k.look(t.Context())
		if got := names(); got != step.want {
			t.Errorf("%s: %s, want %s", step.at, got, step.want)
		}
	}
}
