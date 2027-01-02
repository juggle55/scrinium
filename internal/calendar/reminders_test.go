package calendar

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore/storetest"
)

func withAlarm(event, trigger string) string {
	return strings.Replace(event, "END:VEVENT", "BEGIN:VALARM\r\nACTION:DISPLAY\r\nDESCRIPTION:x\r\nTRIGGER:"+trigger+"\r\nEND:VALARM\r\nEND:VEVENT", 1)
}

func TestRemindersOfManyEvents(t *testing.T) {
	// Everything has a reminder, a tenth repeats every day.
	store := NewStore(storetest.Filled(t, Kind, 10_000, func(i int) string {
		at := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC).Add(time.Duration(i) * time.Hour)
		text := withAlarm(davtest.Event(fmt.Sprint("e", i), at.Format("20060102T150405Z"), "Title"), "-PT15M")
		if i%10 == 0 {
			text = strings.Replace(text, "END:VEVENT", "RRULE:FREQ=DAILY\r\nEND:VEVENT", 1)
		}
		return text
	}))
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	start := time.Now()
	list, err := store.Reminders(t.Context(), 1, now, now.Add(time.Hour), time.UTC)
	took := time.Since(start)
	t.Logf("%d reminders in %v", len(list), took)
	if err != nil || len(list) == 0 {
		t.Fatal(len(list), err)
	}
	if took > 2*time.Second { // about half a second; CI is slower
		t.Errorf("took %v", took)
	}
}

func TestRemindersOfHiddenAndDeclined(t *testing.T) {
	store := NewStore(storetest.Filled(t, Kind, 2, func(i int) string {
		text := withAlarm(davtest.Event(fmt.Sprint("e", i), "20260601T090000Z", fmt.Sprint("Title", i)), "-PT15M")
		if i == 1 {
			text = strings.Replace(text, "BEGIN:VALARM", "ORGANIZER:mailto:bob@x.test\r\nATTENDEE;PARTSTAT=DECLINED:mailto:me@x.test\r\nBEGIN:VALARM", 1)
		}
		return text
	}))
	if _, err := store.db.Exec(`INSERT INTO accounts (id, user_id, name, color) VALUES (3, 1, 'a', ''); INSERT INTO logins (id, account_id, username) VALUES (3, 3, 'a'); INSERT INTO mail_settings (account_id, login_id, email, imap_host, smtp_host) VALUES (3, 3, 'me@x.test', 'x', 'x');
		INSERT OR IGNORE INTO senders (account_id, address, main, is_default) VALUES (3, 'me@x.test', 1, 1)`); err != nil {
		t.Fatal(err)
	}
	titles := func() string {
		t.Helper()
		list, err := store.Reminders(t.Context(), 1, time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC), time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range list {
			out = append(out, r.Title+" "+r.At.UTC().Format("15:04"))
		}
		return strings.Join(out, ",")
	}
	if got := titles(); got != "Title0 08:45" {
		t.Errorf("got %q", got)
	}
	if err := store.SetHidden(t.Context(), 1, 1, true); err != nil {
		t.Fatal(err)
	}
	if got := titles(); got != "" {
		t.Errorf("hidden, but %q", got)
	}
}

// Another program creates an event with a reminder, moves it and deletes it.
func TestRemindersOnRealServers(t *testing.T) {
	davtest.Each(t, "bob", func(t *testing.T, s davtest.Server) {
		path := s.MakeCalendar(t, "Remind", "#aa3300", "VEVENT")
		b := newBench(t, s.URL.String())
		b.Only = "Remind"
		put := func(start string) {
			t.Helper()
			if status := s.Do(t, "PUT", path+"r.ics", withAlarm(davtest.Event("r", start, "Reminded"), "-PT15M")); status != 201 && status != 204 {
				t.Fatalf("PUT: status %d", status)
			}
		}
		due := func() string {
			list, err := b.store.Reminders(t.Context(), 1, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), time.UTC)
			if err != nil {
				t.Fatal(err)
			}
			out := ""
			for _, r := range list {
				if r.Title == "Reminded" {
					out += r.At.UTC().Format("02 15:04 ")
				}
			}
			return strings.TrimSpace(out)
		}
		put("20260110T090000Z")
		b.Login(1, s.Username, s.Password)
		b.waitFor("Reminded")
		if got := due(); got != "10 08:45" {
			t.Errorf("got %q", got)
		}
		put("20260112T100000Z")
		b.Now(1)
		b.Wait("moved", func() bool { return due() == "12 09:45" })
		s.Do(t, "DELETE", path+"r.ics", "")
		b.waitFor("")
		if got := due(); got != "" {
			t.Errorf("deleted, but %q", got)
		}
	})
}

// TestRemindersOfOthers is about calendars that someone else shares.
func TestRemindersOfOthers(t *testing.T) {
	alarm := "BEGIN:VALARM\r\nACTION:DISPLAY\r\nTRIGGER:-PT15M\r\nEND:VALARM"
	events := []string{
		davtest.Event("open", "20260302T090000Z", "Open", "DTEND:20260302T100000Z", alarm),
		davtest.Event("private", "20260302T110000Z", "Secret", "DTEND:20260302T120000Z", "CLASS:PRIVATE", alarm),
	}
	copy := storetest.Filled(t, Kind, len(events), func(i int) string { return events[i] })
	s, database := NewStore(copy), copy.DB()
	exec := func(query string) {
		t.Helper()
		if _, err := database.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	var owner int64
	if err := database.QueryRow(`SELECT user_id FROM dav_collections LIMIT 1`).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	exec(`INSERT INTO users (id, name, password_hash) VALUES (77, 'grantee', '')`)
	exec(`INSERT INTO shares (owner_id, grantee_id, kind, collection_id, permission, created_at) SELECT user_id, 77, 'calendar', id, 'read', 1767225600000 FROM dav_collections LIMIT 1`)
	day := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	of := func(user int64) string {
		t.Helper()
		list, err := s.Reminders(t.Context(), user, day, day.AddDate(0, 0, 1), time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		var titles []string
		for _, r := range list {
			titles = append(titles, r.Title)
		}
		return strings.Join(titles, ",")
	}
	for _, c := range []struct{ change, want string }{
		{`SELECT 1`, ""}, // nobody has asked for it
		{`UPDATE shares SET remind = 1`, "Open"},
		{`UPDATE dav_collections SET hidden = 1`, "Open"}, // that is for the owner
		{`UPDATE shares SET hidden = 1`, ""},
		{`UPDATE shares SET hidden = 0`, "Open"},
		{`UPDATE users SET locked = 1 WHERE id = 77`, ""},
		{`UPDATE users SET locked = 0 WHERE id = 77`, "Open"},
		{`DELETE FROM shares`, ""},
	} {
		exec(c.change)
		if got := of(77); got != c.want {
			t.Errorf("%s: %q, want %q", c.change, got, c.want)
		}
	}
	exec(`UPDATE dav_collections SET hidden = 0`)
	if got := of(owner); got != "Open,Secret" {
		t.Errorf("the owner gets %q", got)
	}
}
