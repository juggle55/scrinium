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
	if _, err := store.db.Exec(`INSERT INTO accounts (id, user_id, display_name, email, imap_host, smtp_host, username) VALUES (3, 1, 'a', 'me@x.test', 'x', 'x', 'a');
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
