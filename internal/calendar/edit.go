package calendar

import (
	"context"
	"crypto/rand"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/phrase"
)

// Conflict means that the event is no longer as the user saw it.
type Conflict struct {
	// Current is what it looks like now, or nil if it was deleted.
	Current *EventDetails
}

func (*Conflict) Error() string { return "the event was changed elsewhere" }

// NewEvent is an event to create.
type NewEvent struct {
	CalendarID int64 `json:"calendarId"`
	ics.Change
}

// EventChange is what the user changed in the form.
type EventChange struct {
	// ETag is the one of the event when the form was opened.
	ETag string `json:"etag"`
	Key  string `json:"key"`
	// Only changes the occurrence with this key, not the whole series.
	Only bool `json:"only"`
	// CalendarID moves the event to another calendar, 0 leaves it.
	CalendarID int64 `json:"calendarId"`
	// DropMisfits allows to remove occurrences that were changed on their own
	// and do not fit into the changed series.
	DropMisfits bool `json:"dropMisfits"`
	ics.Change
}

// Saved is an event after a change.
type Saved struct {
	Event EventDetails `json:"event"`
	// Warning is missing if everything worked.
	Warning phrase.Text `json:"warning,omitempty"`
}

// Editor changes events and calendars: first on the server, then in the copy.
type Editor struct {
	store *Store
	dav   *davstore.Editor
}

// NewEditor returns an Editor. It starts a sync after each change.
func NewEditor(store *Store, sync *davstore.Syncer) *Editor {
	return &Editor{store, davstore.NewEditor(store.dav, sync, Kind)}
}

// --- events ----------------------------------------------------------------------

// Create stores a new event.
func (d *Editor) Create(ctx context.Context, userID int64, e NewEvent, loc *time.Location) (Saved, error) {
	to, err := d.dav.Target(ctx, userID, e.CalendarID)
	if err != nil {
		return Saved{}, err
	}
	s, err := d.dav.Session(ctx, userID)
	if err != nil {
		return Saved{}, err
	}
	text, err := ics.Create(newUID(), e.Change, time.Now())
	if err != nil {
		return Saved{}, err
	}
	id, err := s.Create(to, text)
	if err != nil {
		return Saved{}, err
	}
	return d.saved(s.Ctx, userID, id, "", loc)
}

func newUID() string { return strings.ToLower(rand.Text()) + "@scrinium" }

// Change changes an event, one occurrence of it, or its calendar.
func (d *Editor) Change(ctx context.Context, userID, id int64, c EventChange, loc *time.Location) (Saved, error) {
	s, o, err := d.dav.Open(ctx, userID, id, c.ETag)
	if err != nil {
		return Saved{}, d.explain(ctx, err, userID, id, c.Key, c.Only, loc)
	}
	text, err := ics.Edit(o.Data, c.Key, c.Only, c.Change, c.DropMisfits, time.Now())
	if err != nil {
		return Saved{}, missing(err)
	}
	if c.CalendarID != 0 && c.CalendarID != o.CollectionID {
		if c.Only {
			return Saved{}, invalid.New(phrase.BadRequest.Say())
		}
		to, err := d.dav.Target(ctx, userID, c.CalendarID)
		if err != nil {
			return Saved{}, err
		}
		moved, twice, err := s.Move(o, to, text)
		if err != nil {
			return Saved{}, d.explain(s.Ctx, err, userID, id, "", false, loc)
		}
		out, err := d.saved(s.Ctx, userID, moved, c.Key, loc)
		if twice {
			out.Warning = phrase.EventTwice.Say()
		}
		return out, err
	}
	if err := s.Replace(o, text); err != nil {
		return Saved{}, d.explain(s.Ctx, err, userID, id, c.Key, c.Only, loc)
	}
	return d.saved(s.Ctx, userID, id, c.Key, loc)
}

func missing(err error) error {
	if errors.Is(err, ics.ErrNoOccurrence) {
		return davstore.ErrNotFound
	}
	return err
}

// explain turns ErrStale into a conflict with the version that the server has
// now.
func (d *Editor) explain(ctx context.Context, err error, userID, id int64, key string, only bool, loc *time.Location) error {
	if !errors.Is(err, davstore.ErrStale) {
		return err
	}
	if !only {
		key = ""
	}
	current, err := d.store.Event(ctx, userID, id, key, loc)
	if errors.Is(err, davstore.ErrNotFound) {
		return &Conflict{}
	}
	if err != nil {
		return err
	}
	return &Conflict{&current}
}

// Delete removes an event or one occurrence. The result is for Undo.
func (d *Editor) Delete(ctx context.Context, userID, id int64, etag, key string, only bool, loc *time.Location) (undo string, err error) {
	s, o, err := d.dav.Open(ctx, userID, id, etag)
	if err != nil {
		return "", d.explain(ctx, err, userID, id, key, only, loc)
	}
	text := ""
	if only {
		if text, err = ics.Remove(o.Data, key, time.Now()); err != nil {
			return "", missing(err)
		}
	}
	if text == "" {
		if err := s.Remove(o); err != nil {
			return "", d.explain(s.Ctx, err, userID, id, key, only, loc)
		}
		return d.dav.Keep(userID, o, ""), nil
	}
	if err := s.Replace(o, text); err != nil {
		return "", d.explain(s.Ctx, err, userID, id, key, only, loc)
	}
	left, err := d.saved(s.Ctx, userID, id, "", loc)
	if err != nil || left.Event.ETag == "" {
		return "", err // it is deleted, but cannot be brought back safely
	}
	return d.dav.Keep(userID, o, left.Event.ETag), nil
}

// Undo stores what was deleted again.
func (d *Editor) Undo(ctx context.Context, userID int64, undo string, loc *time.Location) (Saved, error) {
	id, err := d.dav.Undo(ctx, userID, undo)
	if err != nil {
		return Saved{}, err
	}
	return d.saved(context.WithoutCancel(ctx), userID, id, "", loc)
}

// saved returns an event after a change.
func (d *Editor) saved(ctx context.Context, userID, id int64, key string, loc *time.Location) (Saved, error) {
	event, err := d.store.Event(ctx, userID, id, key, loc)
	if errors.Is(err, davstore.ErrNotFound) && key != "" { // moved with the series
		event, err = d.store.Event(ctx, userID, id, "", loc)
	}
	return Saved{Event: event}, err
}

// --- calendars -----------------------------------------------------------------------

// NewCalendar is a calendar to create.
type NewCalendar struct {
	Name  string `json:"name"`
	Color string `json:"color"` // #rrggbb
}

const maxCalendarName = 100

var validColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func checkLook(name, color *string) error {
	if name != nil {
		*name = strings.TrimSpace(*name)
		if *name == "" || utf8.RuneCountInString(*name) > maxCalendarName || !utf8.ValidString(*name) || strings.ContainsFunc(*name, unicode.IsControl) {
			return invalid.New(phrase.CalendarName.Say(strconv.Itoa(maxCalendarName)))
		}
	}
	if color != nil && !validColor.MatchString(*color) {
		return invalid.New(phrase.BadColor.Say())
	}
	return nil
}

// CreateCalendar adds a calendar where the user has theirs.
func (d *Editor) CreateCalendar(ctx context.Context, userID int64, c NewCalendar) error {
	if err := checkLook(&c.Name, &c.Color); err != nil {
		return err
	}
	return d.dav.ChangeCollections(ctx, userID, func(ctx context.Context, s *davstore.Session, homes []string) (string, bool, error) {
		path := dav.NewPath(homes[0], "/")
		return path, true, s.Client.MakeCalendar(ctx, path, c.Name, c.Color)
	})
}

// ChangeCalendar changes the name or the colour. Nil stays as it is.
func (d *Editor) ChangeCalendar(ctx context.Context, userID, id int64, name, color *string) error {
	if err := checkLook(name, color); err != nil {
		return err
	}
	t, err := d.dav.Target(ctx, userID, id)
	if err != nil {
		return err
	}
	return d.dav.ChangeCollections(ctx, userID, func(ctx context.Context, s *davstore.Session, _ []string) (string, bool, error) {
		return "", false, s.Client.SetLook(ctx, t.Path, name, color)
	})
}

// DeleteCalendar removes a calendar with all its events. The name has to be
// right, because this cannot be undone.
func (d *Editor) DeleteCalendar(ctx context.Context, userID, id int64, name string) error {
	t, err := d.dav.Target(ctx, userID, id)
	if err != nil {
		return err
	}
	if strings.TrimSpace(name) != t.Name {
		return invalid.New(phrase.CalendarNameWrong.Say())
	}
	return d.dav.ChangeCollections(ctx, userID, func(ctx context.Context, s *davstore.Session, _ []string) (string, bool, error) {
		err := s.Client.DeleteCollection(ctx, t.Path)
		if dav.IsGone(err) {
			err = nil
		}
		return t.Path, false, err
	})
}
