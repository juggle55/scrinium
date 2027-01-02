package calendar

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/calendar/queries"
)

// The calendar with the birthdays is calculated from the contacts, whenever someone looks. It
// has no row in dav_collections: its id is 0, and that of its events, too.

// BirthdayReminder is when to remind of a birthday, always at nine o'clock.
type BirthdayReminder string

const (
	NoBirthdayReminder BirthdayReminder = ""
	OnTheDay           BirthdayReminder = "day"
	TheDayBefore       BirthdayReminder = "dayBefore"
)

const remindAt = 9 // o'clock

// birthdayColor is the one that nobody can change.
const birthdayColor = "#a5447a"

// Birthday is what differs in an occurrence that is one. Its title is only the name.
type Birthday struct {
	ContactID int64 `json:"contactId"`
	// Age is 0 if nobody knows it, and on the day of the birth.
	Age int `json:"age"`
}

// BirthdaySettings is whether the user wants to see birthdays.
type BirthdaySettings struct {
	Shown bool `json:"shown"`
	// Hidden is like that of other calendars.
	Hidden bool             `json:"hidden"`
	Remind BirthdayReminder `json:"remind"`
}

// Birthdays returns the settings of a user.
func (s *Store) Birthdays(ctx context.Context, userID int64) (BirthdaySettings, error) {
	row, err := s.q.BirthdaySettings(ctx, userID)
	return BirthdaySettings{row.Shown, row.Hidden, BirthdayReminder(row.Remind)}, err
}

// SetBirthdays stores them.
func (s *Store) SetBirthdays(ctx context.Context, userID int64, b BirthdaySettings) error {
	return s.q.SetBirthdays(ctx, queries.SetBirthdaysParams{Birthdays: b.Shown, BirthdaysHidden: b.Hidden, BirthdaysRemind: string(b.Remind), UserID: userID})
}

// birthdays returns those that are on a day between from and to, for someone in loc.
func (s *Store) birthdays(ctx context.Context, userID int64, from, to time.Time, loc *time.Location) (out []Occurrence, err error) {
	rows, err := s.q.Birthdays(ctx, userID)
	if err != nil {
		return nil, err
	}
	from, to = from.In(loc), to.In(loc)
	twice := map[string]bool{} // the same person in two address books
	for _, row := range rows {
		key := row.Name + "\x00" + row.Birthday
		if twice[key] {
			continue
		}
		twice[key] = true
		for year := from.Year(); year <= to.Year(); year++ {
			day, age, ok := birthdayIn(row.Birthday, year)
			if !ok {
				continue
			}
			start, end := time.Date(year, day.Month(), day.Day(), 0, 0, 0, 0, loc), time.Date(year, day.Month(), day.Day()+1, 0, 0, 0, 0, loc)
			if !start.Before(to) || !end.After(from) {
				continue
			}
			first := day.Format(time.DateOnly)
			out = append(out, Occurrence{Key: fmt.Sprintf("%d:%s", row.ID, first), Start: first, End: day.AddDate(0, 0, 1).Format(time.DateOnly), AllDay: true,
				Title: row.Name, Repeats: true, Birthday: &Birthday{row.ID, age}, start: start, end: end})
		}
	}
	return out, nil
}

// birthdayIn returns the day in a year, and how old someone is then. The 29th of February is on
// the 28th in most years. ok is false before the birth.
func birthdayIn(birthday string, year int) (day time.Time, age int, ok bool) {
	born := 0
	if rest, without := strings.CutPrefix(birthday, "--"); without {
		birthday = "2000-" + rest // which had a 29th of February
	} else if t, err := time.Parse(time.DateOnly, birthday); err == nil {
		born = t.Year()
	}
	t, err := time.Parse(time.DateOnly, birthday)
	if err != nil || born > year {
		return time.Time{}, 0, false
	}
	if born > 0 {
		age = year - born
	}
	day = time.Date(year, t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	if day.Month() != t.Month() {
		day = day.AddDate(0, 0, -1)
	}
	return day, age, true
}

// known are the birthdays that the calendar server shows by itself. RustiCal has a calendar of
// them for each address book. There is no standard property for it, so what counts is what the
// user sees: something on the whole day, every year, with the same name, in a calendar that the
// server lets nobody change.
type known map[string][]string // titles by day

func (k known) add(o Occurrence, data string) {
	if o.AllDay && o.Repeats && strings.Contains(data, "FREQ=YEARLY") {
		k[o.Start] = append(k[o.Start], o.Title)
	}
}

func (k known) has(o Occurrence) bool {
	for _, title := range k[o.Start] {
		if o.Title != "" && strings.Contains(title, o.Title) {
			return true
		}
	}
	return false
}

// birthdayReminders returns what is due after from and not after to.
func (s *Store) birthdayReminders(ctx context.Context, userID int64, from, to time.Time, loc *time.Location) (out []Reminder, err error) {
	settings, err := s.Birthdays(ctx, userID)
	if err != nil || !settings.Shown || settings.Hidden || settings.Remind == NoBirthdayReminder {
		return nil, err
	}
	before := 0
	if settings.Remind == TheDayBefore {
		before = 1
	}
	list, err := s.birthdays(ctx, userID, from.AddDate(0, 0, -1), to.AddDate(0, 0, 2), loc)
	for _, o := range list {
		at := time.Date(o.start.Year(), o.start.Month(), o.start.Day()-before, remindAt, 0, 0, 0, loc)
		if !at.After(from) || at.After(to) {
			continue
		}
		mark := sha256.Sum256(fmt.Appendf(nil, "birthday\x00%s\x00%d", o.Key, before))
		out = append(out, Reminder{Occurrence: o, At: at, Start: o.start, End: o.end, Mark: mark[:]})
	}
	return out, err
}
