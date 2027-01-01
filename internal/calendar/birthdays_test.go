package calendar

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore/storetest"
)

func TestBirthdayIn(t *testing.T) {
	for _, tt := range []struct {
		birthday string
		year     int
		want     string
	}{
		{"1990-12-10", 2026, "2026-12-10 36"},
		{"1990-12-10", 1990, "1990-12-10 0"},
		{"1990-12-10", 1989, ""},
		{"--12-10", 2026, "2026-12-10 0"},
		{"1988-02-29", 2024, "2024-02-29 36"},
		{"1988-02-29", 2026, "2026-02-28 38"},
		{"--02-29", 2027, "2027-02-28 0"},
		{"--02-29", 2028, "2028-02-29 0"},
		{"--01-01", 2027, "2027-01-01 0"},
		{"nonsense", 2026, ""},
		{"", 2026, ""},
	} {
		got := ""
		if day, age, ok := birthdayIn(tt.birthday, tt.year); ok {
			got = fmt.Sprint(day.Format(time.DateOnly), " ", age)
		}
		if got != tt.want {
			t.Errorf("%s in %d: %q, want %q", tt.birthday, tt.year, got, tt.want)
		}
	}
}

// birthdayStore has a calendar of the server with one birthday, an address book of the user, one
// that is hidden, and two that someone else shares.
func birthdayStore(t *testing.T) *Store {
	t.Helper()
	store := NewStore(storetest.Filled(t, Kind, 1, func(int) string {
		return davtest.Event("known", "20200310", "🎂 Known Knut", "RRULE:FREQ=YEARLY", "DTEND:20200311")
	}))
	_, err := store.db.Exec(`UPDATE dav_objects SET data = replace(data, 'DTSTART:', 'DTSTART;VALUE=DATE:');
		UPDATE dav_objects SET data = replace(data, 'DTEND:', 'DTEND;VALUE=DATE:');
		UPDATE dav_collections SET read_only = 1;
		INSERT INTO users (id, name, password_hash) VALUES (2, 'b', 'x');
		INSERT INTO accounts (id, user_id, name, color) VALUES (7002, 2, 'Scrinium', ''); INSERT INTO logins (id, account_id, username) VALUES (7002, 7002, 'b'); INSERT INTO dav_settings (account_id, login_id, builtin) VALUES (7002, 7002, 1);
		INSERT INTO dav_collections (id, user_id, account_id, kind, path, name, color, read_only, hidden) VALUES (10, 1, 1, 'addressbook', '/1/', '1', '', 0, 0), (11, 1, 1, 'addressbook', '/2/', '2', '', 0, 1), (12, 2, 7002, 'addressbook', '/3/', '3', '', 0, 1), (13, 2, 7002, 'addressbook', '/4/', '4', '', 0, 0), (14, 2, 7002, 'addressbook', '/5/', '5', '', 0, 0);
		INSERT INTO shares (owner_id, grantee_id, kind, collection_id, permission, hidden, created_at) VALUES
			(2, 1, 'addressbook', 12, 'read', 0, 1767225600000), (2, 1, 'addressbook', 13, 'read', 1, 1767225600000)`)
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range []struct {
		book           int
		name, birthday string
	}{
		{10, "Known Knut", "1980-03-10"},
		{10, "Anna", "1990-03-01"},
		{10, "Leap", "2000-02-29"},
		{10, "Without", ""},
		{11, "In a hidden one", "1990-03-01"},
		{12, "Shared", "--03-02"},
		{12, "Anna", "1990-03-01"}, // there, too
		{13, "Hidden share", "1990-03-01"},
		{14, "Not shared", "1990-03-01"},
	} {
		if _, err := store.db.Exec(`INSERT INTO dav_objects (id, collection_id, path, etag, uid, data) VALUES (?1, ?2, ?1, '', '', '');
			INSERT INTO contacts (object_id, collection_id, name, first_name, last_name, nickname, organization, phones, has_photo, birthday) VALUES (?1, ?2, ?3, '', '', '', '', '[]', 0, ?4)`,
			100+i, c.book, c.name, c.birthday); err != nil {
			t.Fatal(err)
		}
	}
	return store
}

func TestBirthdays(t *testing.T) {
	store := birthdayStore(t)
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	list := func(from, to time.Time) string {
		t.Helper()
		p, err := store.Events(t.Context(), 1, from, to, berlin)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, e := range p.Events {
			if e.Birthday == nil {
				out = append(out, e.Start[5:]+" "+e.Title)
				continue
			}
			if e.CalendarID != 0 || e.EventID != 0 || !e.AllDay {
				t.Errorf("%+v", e)
			}
			out = append(out, fmt.Sprintf("%s-%s %s %d", e.Start[5:], e.End[8:], e.Title, e.Birthday.Age))
		}
		return strings.Join(out, ", ")
	}
	day := func(m time.Month, d int) time.Time { return time.Date(2026, m, d, 0, 0, 0, 0, berlin) }
	if got := list(day(2, 1), day(4, 1)); got != "03-10 🎂 Known Knut" {
		t.Errorf("turned off: %s", got)
	}
	if err := store.SetBirthdays(t.Context(), 1, BirthdaySettings{Shown: true}); err != nil {
		t.Fatal(err)
	}
	if got, want := list(day(2, 1), day(4, 1)), "02-28-01 Leap 26, 03-01-02 Anna 36, 03-02-03 Shared 0, 03-10 🎂 Known Knut"; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	// The edges of a period, which is one day in Berlin.
	if got := list(day(3, 1), day(3, 2)); got != "03-01-02 Anna 36" {
		t.Errorf("one day: %s", got)
	}
	for years, want := range map[int]string{-37: "", -36: "03-01-02 Anna 0", -35: "03-01-02 Anna 1"} {
		if got := list(day(3, 1).AddDate(years, 0, 0), day(3, 2).AddDate(years, 0, 0)); got != want {
			t.Errorf("around the birth, %d: %s", years, got)
		}
	}
	calendars, err := store.Calendars(t.Context(), 1)
	if err != nil || len(calendars) != 2 || !calendars[1].Birthdays || !calendars[1].ReadOnly || calendars[1].ID != 0 {
		t.Errorf("%v %+v", err, calendars)
	}
	// Who hides the calendar of the server sees ours.
	if err := store.SetHidden(t.Context(), 1, 1, true); err != nil {
		t.Fatal(err)
	}
	if got := list(day(3, 10), day(3, 11)); !strings.Contains(got, "Known Knut 46") {
		t.Errorf("with a hidden one: %s", got)
	}
}

func TestBirthdayReminders(t *testing.T) {
	store := birthdayStore(t)
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	marks := map[string]bool{}
	due := func(b BirthdaySettings) string {
		t.Helper()
		if err := store.SetBirthdays(t.Context(), 1, b); err != nil {
			t.Fatal(err)
		}
		var out []string
		// In steps, as the service does it: none is missing, and none is there twice.
		for from := time.Date(2026, 2, 27, 1, 0, 0, 0, time.UTC); from.Before(time.Date(2026, 3, 3, 0, 0, 0, 0, time.UTC)); from = from.Add(6 * time.Hour) {
			list, err := store.Reminders(t.Context(), 1, from, from.Add(6*time.Hour), berlin)
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range list {
				out = append(out, r.At.In(berlin).Format("02.15:04 ")+r.Title)
				marks[string(r.Mark)] = true
			}
		}
		return strings.Join(out, ", ")
	}
	for _, tt := range []struct {
		b    BirthdaySettings
		want string
	}{
		{BirthdaySettings{Shown: true, Remind: OnTheDay}, "28.09:00 Leap, 01.09:00 Anna, 02.09:00 Shared"},
		{BirthdaySettings{Shown: true, Remind: TheDayBefore}, "27.09:00 Leap, 28.09:00 Anna, 01.09:00 Shared"},
		{BirthdaySettings{Shown: true}, ""},
		{BirthdaySettings{Shown: true, Hidden: true, Remind: OnTheDay}, ""},
		{BirthdaySettings{Remind: OnTheDay}, ""},
	} {
		if got := due(tt.b); got != tt.want {
			t.Errorf("%+v: %s, want %s", tt.b, got, tt.want)
		}
	}
	if len(marks) != 6 {
		t.Errorf("%d marks", len(marks))
	}
}

func TestManyBirthdays(t *testing.T) {
	store := birthdayStore(t)
	if _, err := store.db.Exec(`WITH RECURSIVE n (i) AS (SELECT 1000 UNION ALL SELECT i + 1 FROM n WHERE i < 5999)
		INSERT INTO dav_objects (id, collection_id, path, etag, uid, data) SELECT i, 10, i, '', '', '' FROM n;
		INSERT INTO contacts (object_id, collection_id, name, first_name, last_name, nickname, organization, phones, has_photo, birthday)
			SELECT id, 10, 'Person ' || id, '', '', '', '', '[]', 0, date('1950-01-01', (id * 5) || ' days') FROM dav_objects WHERE id >= 1000`); err != nil {
		t.Fatal(err)
	}
	if err := store.SetBirthdays(t.Context(), 1, BirthdaySettings{Shown: true}); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	p, err := store.Events(t.Context(), 1, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 2, 12, 0, 0, 0, 0, time.UTC), time.UTC)
	took := time.Since(start)
	t.Logf("%d birthdays in %v", len(p.Events), took)
	if err != nil || len(p.Events) < 400 || took > time.Second {
		t.Errorf("%d in %v, %v", len(p.Events), took, err)
	}
}
