package contacts

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/contacts/vcard"
)

// TestBirthdaysFollowTheContact also has RustiCal, which shows the birthdays in a calendar of its
// own: nobody is there twice.
func TestBirthdaysFollowTheContact(t *testing.T) {
	eachEditor(t, func(b *editBench) {
		t, ctx := b.T, context.Background()
		calendars := calendar.NewStore(b.Store)
		if err := calendars.SetBirthdays(ctx, 1, calendar.BirthdaySettings{Shown: true}); err != nil {
			t.Fatal(err)
		}
		// RustiCal keeps the birthdays of address books that were deleted, such as those of the last run.
		name, birthday := fmt.Sprint("Zebulon", time.Now().UnixNano()), "1980-07-13"
		on := func(month time.Month, day int) (n int) {
			t.Helper()
			p, err := calendars.Events(ctx, 1, time.Date(2026, month, day, 0, 0, 0, 0, time.UTC), time.Date(2026, month, day+1, 0, 0, 0, 0, time.UTC), time.UTC)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range p.Events {
				if e.AllDay && strings.Contains(e.Title, name) {
					n++
				}
			}
			return n
		}
		c := b.create(vcard.Change{FirstName: &name, Birthday: &birthday})
		if n := on(7, 13); n != 1 {
			t.Errorf("%d birthdays", n)
		}
		both := func() {
			t.Helper()
			b.Now(1)
			b.Settle()
			b.Sync.Now(1, calendar.Kind)
			b.Wait("the calendars", func() bool { return b.Sync.Resting(1, calendar.Kind) })
		}
		changed := func(c Details) Details {
			t.Helper()
			saved, err := b.change(c, ContactChange{Change: vcard.Change{Birthday: &birthday}})
			if err != nil {
				t.Fatal(err)
			}
			return saved.Contact
		}
		both()
		t.Logf("the server has %d events of its own", b.Count(`SELECT COUNT(*) FROM events`))
		if n := on(7, 13); n != 1 {
			t.Errorf("%d birthdays after the sync", n)
		}
		birthday = "--07-14"
		c = changed(c)
		both()
		if a, b := on(7, 13), on(7, 14); a != 0 || b != 1 {
			t.Errorf("after a change: %d and %d", a, b)
		}
		birthday = ""
		changed(c)
		both()
		// RustiCal 0.20.3 does not say that its own event is gone. Comparing everything finds it,
		// which Scrinium does once a day.
		b.Restart()
		b.editor = NewEditor(b.store, b.Sync)
		both()
		if n := on(7, 14); n != 0 {
			t.Errorf("%d birthdays without one", n)
		}
	})
}

// TestBirthdaysOfOldContacts reads those that were stored before the column was there.
func TestBirthdaysOfOldContacts(t *testing.T) {
	eachEditor(t, func(b *editBench) {
		name, birthday := "Zebulon", "1980-07-13"
		b.create(vcard.Change{FirstName: &name, Birthday: &birthday})
		b.Settle()
		b.Exec(`UPDATE contacts SET birthday = NULL`)
		b.Restart()
		b.Wait("the birthday", func() bool {
			return b.Count(`SELECT COUNT(*) FROM contacts WHERE birthday = '1980-07-13'`) == 1
		})
		b.Settle()
		b.CheckIndex("afterwards")
	})
}
