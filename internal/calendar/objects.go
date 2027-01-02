package calendar

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/calendar/queries"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/db"
)

// Occurrence is one time an event takes place, as lists show it.
type Occurrence struct {
	EventID    int64 `json:"eventId"`
	CalendarID int64 `json:"calendarId"`
	// Key names the occurrence of a series: its original start.
	Key string `json:"key"`
	// Start and end are RFC 3339 times in UTC, or days like 2026-01-31 if
	// AllDay is set. The end is not included.
	Start     string `json:"start"`
	End       string `json:"end"`
	AllDay    bool   `json:"allDay"`
	Title     string `json:"title"`
	Location  string `json:"location"`
	Repeats   bool   `json:"repeats"`
	Cancelled bool   `json:"cancelled"`
	// Declined means that the user does not come.
	Declined bool `json:"declined"`
	// Incomplete means that Scrinium does not calculate the other occurrences.
	Incomplete bool `json:"incomplete"`
	// Busy is a private event of someone else. Only its time is there, and it cannot be opened.
	Busy bool `json:"busy,omitempty"`
	// Fixed means that the user cannot move it, although they may write in the calendar: someone
	// else has organized it, or it is shared and has participants. Only lists say so.
	Fixed bool `json:"fixed,omitempty"`
	// Birthday is set for those that are made of the contacts. They cannot be opened, but the
	// contact can.
	Birthday *Birthday `json:"birthday,omitempty"`

	start, end time.Time
}

// Period is the answer to what takes place in a period.
type Period struct {
	Events []Occurrence `json:"events"` // by start
	// Truncated means that there are too many events to return all.
	Truncated bool `json:"truncated"`
}

// Events returns what takes place between from and to, for someone in loc, also in the
// calendars that others share.
func (s *Store) Events(ctx context.Context, userID int64, from, to time.Time, loc *time.Location) (Period, error) {
	own, err := s.own(ctx, userID, 0)
	if err != nil {
		return Period{}, err
	}
	objects, err := s.q.EventsBetween(ctx, queries.EventsBetweenParams{UserID: userID, Before: db.At(to), From: int64(db.At(from))})
	if err != nil {
		return Period{}, err
	}

	out, budget := Period{Events: []Occurrence{}}, ics.NewBudget()
	byServer := known{}
	for _, stored := range objects {
		obj, err := ics.Parse(stored.Data)
		if err != nil {
			continue // cannot happen, it was readable before
		}
		by := obj.Organizer()
		open, fixed := true, by != "" && !own.has(by)
		if stored.Shared {
			var alone bool
			open, alone = ics.ForOthers(stored.Data)
			fixed = !alone
		}
		for _, o := range obj.Expand(from, to, loc, budget) {
			event := toOccurrence(stored.ID, stored.CollectionID, o, loc)
			if !open {
				if !event.Cancelled {
					out.Events = append(out.Events, event.busy())
				}
				continue
			}
			event.Declined, event.Fixed = !stored.Subscribed && own.declined(o), fixed
			if stored.MadeByServer {
				byServer.add(event, stored.Data)
			}
			out.Events = append(out.Events, event)
		}
	}
	out.Truncated = budget.Exceeded
	settings, err := s.Birthdays(ctx, userID)
	if err != nil {
		return Period{}, err
	}
	if settings.Shown {
		list, err := s.birthdays(ctx, userID, from, to, loc)
		if err != nil {
			return Period{}, err
		}
		out.Events = append(out.Events, slices.DeleteFunc(list, byServer.has)...)
	}
	slices.SortStableFunc(out.Events, func(a, b Occurrence) int {
		if c := a.start.Compare(b.start); c != 0 {
			return c
		}
		if a.AllDay != b.AllDay {
			if a.AllDay {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Title, b.Title)
	})
	return out, nil
}

// busy leaves only the time. The key is made of it, because the original start of one that was
// moved says more.
func (o Occurrence) busy() Occurrence {
	return Occurrence{EventID: o.EventID, CalendarID: o.CalendarID, Key: o.Start, Start: o.Start, End: o.End, AllDay: o.AllDay, Busy: true, start: o.start, end: o.end}
}

func toOccurrence(eventID, calendarID int64, o ics.Occurrence, loc *time.Location) Occurrence {
	out := Occurrence{EventID: eventID, CalendarID: calendarID, Key: o.Key, AllDay: o.AllDay, Title: o.Event.Summary(), Location: o.Event.Location(),
		Repeats: o.Repeats, Cancelled: o.Event.Cancelled(), Incomplete: o.Incomplete, start: o.Start, end: o.End}
	format := func(t time.Time) string { return t.UTC().Format(time.RFC3339) }
	if o.AllDay {
		// Midnight may not exist on the day the clocks change; noon does.
		format = func(t time.Time) string { return t.In(loc).Add(2 * time.Hour).Format(time.DateOnly) }
	}
	out.Start, out.End = format(o.Start), format(o.End)
	return out
}

// EventDetails is everything about one occurrence.
type EventDetails struct {
	Occurrence
	ics.Details
	// ETag names the version, see EventChange.
	ETag string `json:"etag"`
	// Mine is the answer of the user, or null if there is nobody to answer to.
	Mine *MyAnswer `json:"mine"`
	// SenderID is the address of the user as the organizer, 0 if they are not.
	SenderID int64 `json:"senderId"`
	// CanFollow means that "this and all following" can be changed.
	CanFollow bool `json:"canFollow"`
	// Unsent counts participants who do not know the event as it is.
	Unsent int `json:"unsent"`
}

// Moments returns start and end for someone in loc. For whole days, the end is
// the last one.
func (e EventDetails) Moments(loc *time.Location) (start, end time.Time, err error) {
	layout := time.RFC3339
	if e.AllDay {
		layout = time.DateOnly
	}
	if start, err = time.Parse(layout, e.Start); err == nil {
		end, err = time.Parse(layout, e.End)
	}
	if e.AllDay {
		return start, end.AddDate(0, 0, -1), err
	}
	return start.In(loc), end.In(loc), err
}

// Event returns one occurrence by its key. Without a key, it returns the event,
// or the first occurrence of a series.
func (s *Store) Event(ctx context.Context, userID, id int64, key string, loc *time.Location) (EventDetails, error) {
	stored, err := s.dav.Object(ctx, userID, Kind, id)
	if err != nil {
		return EventDetails{}, err
	}
	obj, err := ics.Parse(stored.Data)
	if err != nil {
		return EventDetails{}, davstore.ErrNotFound
	}
	o, ok := obj.Find(key, loc)
	if !ok {
		return EventDetails{}, davstore.ErrNotFound
	}
	own, err := s.own(ctx, userID, 0)
	if err != nil {
		return EventDetails{}, err
	}
	e := EventDetails{Occurrence: toOccurrence(id, stored.CollectionID, o, loc), Details: obj.Details(o), ETag: stored.ETag}
	if stored.Subscribed {
		return e, nil // whatever the file says, nobody has invited the user
	}
	e.Declined, e.Mine, e.CanFollow = own.declined(o), own.answer(e.Details), stored.Writable && own.canFollow(stored.Data, obj, o.Key)
	if e.SenderID = own.organizes(stored.Data).senderID; e.SenderID != 0 {
		e.Unsent = ics.Unsent(stored.Data, time.Now())
	}
	return e, nil
}
