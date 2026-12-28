package calendar

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/phrase"
)

// "This and all following": the series ends ahead of an occurrence, and a new
// one begins with it, see ics.Split.

// canFollow reports whether it can be offered for an occurrence.
func (o ownAddresses) canFollow(data string, obj *ics.Object, key string) bool {
	by, _ := ics.OrganizerOf(data)
	return (by == "" || o.has(by)) && obj.CanSplit(key)
}

// split divides a series of the user.
func (o ownAddresses) split(data, key string, now time.Time) (before, after string, err error) {
	if by, _ := ics.OrganizerOf(data); by != "" && !o.has(by) {
		return "", "", invalid.New(phrase.NotYourEvent.Say())
	}
	before, after, err = ics.Split(data, key, davstore.NewUID(), now, o.has)
	if errors.Is(err, ics.ErrNotSplittable) {
		err = invalid.New(phrase.EventNotDivisible.Say())
	}
	return before, after, missing(err)
}

// Following returns the series that would begin with an occurrence, for the form
// that changes it. Nothing is stored.
func (s *Store) Following(ctx context.Context, userID, id int64, key string, loc *time.Location) (EventDetails, error) {
	stored, err := s.dav.Object(ctx, userID, Kind, id)
	if err != nil {
		return EventDetails{}, err
	}
	own, err := s.own(ctx, userID, 0)
	if err != nil {
		return EventDetails{}, err
	}
	_, after, err := own.split(stored.Data, key, time.Now())
	if err != nil {
		return EventDetails{}, err
	}
	obj, err := ics.Parse(after)
	if err != nil {
		return EventDetails{}, err
	}
	o, ok := obj.Series(loc)
	if !ok {
		return EventDetails{}, davstore.ErrNotFound
	}
	e := EventDetails{Occurrence: toOccurrence(id, stored.CollectionID, o, loc), Details: obj.Details(o), ETag: stored.ETag, SenderID: own.organizes(after).senderID}
	e.Key, e.Repeats = key, true
	return e, nil
}

// changeFollowing changes an occurrence and all that come after it.
func (d *Editor) changeFollowing(ctx context.Context, userID, id int64, c EventChange, loc *time.Location) (Saved, error) {
	s, o, err := d.dav.Open(ctx, userID, id, c.ETag)
	if err != nil {
		return Saved{}, d.explainFollowing(ctx, err, userID, id, c.Key, loc)
	}
	own, err := d.store.own(ctx, userID, 0)
	if err != nil {
		return Saved{}, err
	}
	now := time.Now()
	left, added, err := own.split(o.Data, c.Key, now)
	if err != nil {
		return Saved{}, err
	}
	if err := own.people(&c.Change, c.SenderID); err != nil {
		return Saved{}, err
	}
	if added, err = ics.Edit(added, "", false, c.Change, c.DropMisfits, now, own.has); err != nil {
		return Saved{}, missing(err)
	}
	to := davstore.Collection{ID: o.CollectionID, AccountID: o.AccountID, Path: collectionPath(o.Path)}
	if c.CalendarID != 0 && c.CalendarID != o.CollectionID {
		if to, err = d.dav.Target(ctx, userID, c.CalendarID); err != nil {
			return Saved{}, err
		}
	}

	// Everyone gets the end of the old series and the new one, or neither.
	all := &NotifyRequired{}
	left, letters, err1 := own.notices(o.Data, left, c.Notify, now, loc)
	added, more, err2 := own.notices("", added, c.Notify, now, loc)
	for _, err := range []error{err1, err2} {
		var ask *NotifyRequired
		if errors.As(err, &ask) {
			all.Notices, all.OnlySilent = append(all.Notices, ask.Notices...), ask.OnlySilent
		} else if err != nil {
			return Saved{}, err
		}
	}
	if len(all.Notices) > 0 {
		return Saved{}, all
	}

	d.skipReminders(s.Ctx, userID, added, now)
	newID, twice, err := s.Split(o, to, added, left)
	if err != nil {
		return Saved{}, d.explainFollowing(s.Ctx, err, userID, id, c.Key, loc)
	}
	out, err := d.saved(s.Ctx, userID, newID, "", loc)
	if twice {
		// Nobody is told about a series whose end is not certain.
		out.Warning = phrase.EventSplitTwice.Say()
		return out, err
	}
	out.Letters = append(letters, more...)
	return out, err
}

func collectionPath(object string) string {
	for i := len(object) - 1; i >= 0; i-- {
		if object[i] == '/' {
			return object[:i+1]
		}
	}
	return object
}

// explainFollowing does the same as explain, with the series as the form shows
// it.
func (d *Editor) explainFollowing(ctx context.Context, err error, userID, id int64, key string, loc *time.Location) error {
	if !errors.Is(err, davstore.ErrStale) {
		return err
	}
	current, err := d.store.Following(ctx, userID, id, key, loc)
	if err != nil {
		// The occurrence is gone, or the series is another one by now.
		return d.explain(ctx, davstore.ErrStale, userID, id, "", false, loc)
	}
	return &Conflict{&current}
}

// skipReminders keeps those from coming again that were due for the old series.
func (d *Editor) skipReminders(ctx context.Context, userID int64, text string, now time.Time) {
	if d.SkipReminders == nil {
		return
	}
	if err := d.SkipReminders(ctx, userID, text, now); err != nil {
		slog.Warn("cannot skip reminders of a divided series", "err", err)
	}
}
