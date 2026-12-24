package calendar

import (
	"context"
	"crypto/sha256"
	"slices"
	"time"

	"github.com/juggle55/scrinium/internal/calendar/ics"
)

// Reminder is due at a time.
type Reminder struct {
	Occurrence
	At         time.Time
	Start, End time.Time
	// Mark stays the same until the event or the reminder moves, also if the
	// event is loaded again.
	Mark []byte
}

// Reminders returns what is due after from and not after to, by time. Calendars
// that are hidden and events that the user has declined do not remind.
func (s *Store) Reminders(ctx context.Context, userID int64, from, to time.Time, loc *time.Location) ([]Reminder, error) {
	own, err := s.own(ctx, userID, 0)
	if err != nil {
		return nil, err
	}
	// The limits are those of package ics. Bounds are exact to a day.
	rows, err := s.db.QueryContext(ctx, `SELECT o.id, o.collection_id, o.uid, o.data FROM dav_collections c
		JOIN events e ON e.collection_id = c.id JOIN dav_objects o ON o.id = e.object_id
		WHERE c.user_id = ? AND c.kind = 'calendar' AND NOT c.hidden AND e.first_at < ? AND (e.last_at IS NULL OR e.last_at >= ?)
			AND instr(o.data, 'BEGIN:VALARM') > 0`,
		userID, to.AddDate(0, 0, 368).Unix(), from.AddDate(0, 0, -33).Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type object struct {
		id, calendarID int64
		uid, data      string
	}
	var objects []object
	for rows.Next() {
		var o object
		if err := rows.Scan(&o.id, &o.calendarID, &o.uid, &o.data); err != nil {
			return nil, err
		}
		objects = append(objects, o)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close() // others need the connection while this calculates

	var out []Reminder
	for _, stored := range objects {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		obj, err := ics.Parse(stored.data)
		if err != nil {
			continue // cannot happen, it was readable before
		}
		for _, d := range obj.Reminders(from, to, loc, ics.RemindBudget()) {
			if own.declined(d.Occurrence) {
				continue
			}
			out = append(out, Reminder{Occurrence: toOccurrence(stored.id, stored.calendarID, d.Occurrence, loc), At: d.At, Start: d.Start, End: d.End, Mark: mark(stored.uid, d)})
		}
	}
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
