package calendar

import (
	"context"
	"crypto/sha256"
	"slices"
	"time"

	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/calendar/queries"
	"github.com/juggle55/scrinium/internal/db"
)

// Reminder is due at a time.
type Reminder struct {
	// Occurrence is the event. Of a task, it only has the title and whether it is due on a day.
	Occurrence
	// TaskID is set for a task. NoDate means that it has no due date, but a reminder of its own.
	TaskID     int64
	NoDate     bool
	At         time.Time
	Start, End time.Time
	// Mark stays the same until the event or the reminder moves, also if the
	// event is loaded again.
	Mark []byte
}

// Reminders returns what is due after from and not after to, by time. Calendars
// that are hidden and events that the user has declined do not remind. Those that others
// share and those from an address remind if the user wants that, but never private events.
func (s *Store) Reminders(ctx context.Context, userID int64, from, to time.Time, loc *time.Location) ([]Reminder, error) {
	own, err := s.own(ctx, userID, 0)
	if err != nil {
		return nil, err
	}
	// The limits are those of package ics. Bounds are exact to a day.
	objects, err := s.q.EventsWithAlarms(ctx, queries.EventsWithAlarmsParams{
		UserID: userID, Before: db.At(to.AddDate(0, 0, 368)), From: int64(db.At(from.AddDate(0, 0, -33))),
	})
	if err != nil {
		return nil, err
	}
	var out []Reminder
	for _, stored := range objects {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		obj, err := ics.Parse(stored.Data)
		if err != nil {
			continue // cannot happen, it was readable before
		}
		if stored.Shared {
			if open, _ := ics.ForOthers(stored.Data); !open {
				continue
			}
		}
		for _, d := range obj.Reminders(from, to, loc, ics.RemindBudget()) {
			if own.declined(d.Occurrence) {
				continue
			}
			out = append(out, Reminder{Occurrence: toOccurrence(stored.ID, stored.CollectionID, d.Occurrence, loc), At: d.At, Start: d.Start, End: d.End, Mark: mark(stored.UID, d)})
		}
	}
	birthdays, err := s.birthdayReminders(ctx, userID, from, to, loc)
	if err != nil {
		return nil, err
	}
	tasks, err := s.taskReminders(ctx, userID, from, to, loc)
	if err != nil {
		return nil, err
	}
	out = append(append(out, birthdays...), tasks...)
	slices.SortStableFunc(out, func(a, b Reminder) int { return a.At.Compare(b.At) })
	return out, nil
}

func mark(uid string, d ics.Due) []byte {
	sum := sha256.Sum256([]byte(uid + "\x00" + d.Name))
	return sum[:]
}

// RemindersOf does the same for a single event that is not stored yet.
func RemindersOf(text string, from, to time.Time, loc *time.Location) (out []Reminder) {
	obj, err := ics.Parse(text)
	if err != nil {
		return nil
	}
	for _, d := range obj.Reminders(from, to, loc, ics.RemindBudget()) {
		out = append(out, Reminder{At: d.At, Start: d.Start, End: d.End, Mark: mark(obj.UID, d)})
	}
	return out
}
