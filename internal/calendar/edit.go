package calendar

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"time"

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
	// SenderID is the address to invite participants from.
	SenderID int64  `json:"senderId"`
	Notify   Notify `json:"notify"`
}

// EventChange is what the user changed in the form.
type EventChange struct {
	// ETag is the one of the event when the form was opened.
	ETag string `json:"etag"`
	Key  string `json:"key"`
	// Only changes the occurrence with this key, not the whole series.
	Only bool `json:"only"`
	// Following changes this occurrence and all after it.
	Following bool `json:"following"`
	// CalendarID moves the event to another calendar, 0 leaves it.
	CalendarID int64 `json:"calendarId"`
	// DropMisfits allows to remove occurrences that were changed on their own
	// and do not fit into the changed series.
	DropMisfits bool `json:"dropMisfits"`
	ics.Change
	// SenderID is the address to invite from. It cannot change any more once
	// someone was invited.
	SenderID int64  `json:"senderId"`
	Notify   Notify `json:"notify"`
}

// EventRemoval says which event or occurrence to delete, see EventChange.
type EventRemoval struct {
	ETag string `json:"etag"`
	Key  string `json:"key"`
	Only bool   `json:"only"`
	// Following deletes this occurrence and all after it.
	Following bool   `json:"following"`
	Notify    Notify `json:"notify"`
}

// Saved is an event after a change.
type Saved struct {
	Event EventDetails `json:"event"`
	// Warning is missing if everything worked.
	Warning phrase.Text `json:"warning,omitempty"`
	// Letters are for the participants, now that the calendar is up to date.
	Letters []Letter `json:"-"`
}

// Editor changes events and calendars: first on the server, then in the copy.
type Editor struct {
	store *Store
	dav   *davstore.Editor
	// SkipReminders is told about an event before it is stored whose reminders
	// until now were shown already. It can be nil.
	SkipReminders func(ctx context.Context, userID int64, text string, until time.Time) error
}

// NewEditor returns an Editor. It starts a sync after each change.
func NewEditor(store *Store, sync *davstore.Syncer) *Editor {
	return &Editor{store: store, dav: davstore.NewEditor(store.dav, sync, Kind)}
}

// By returns an Editor for someone who changes what others share with them, see davstore.
func (d *Editor) By(userID int64) *Editor {
	other := *d
	other.dav = d.dav.By(userID)
	return &other
}

// Deleted is that of davstore.
func (d *Editor) Deleted(userID int64, undo string) (owner, collectionID int64, ok bool) {
	return d.dav.Deleted(userID, undo)
}

// Forget drops what is kept for Undo of a user who was deleted.
func (d *Editor) Forget(userID int64) { d.dav.Forget(userID) }

// --- events ----------------------------------------------------------------------

// Create stores a new event.
func (d *Editor) Create(ctx context.Context, userID int64, e NewEvent, loc *time.Location) (Saved, error) {
	to, err := d.dav.Target(ctx, userID, e.CalendarID)
	if err != nil {
		return Saved{}, err
	}
	s, err := d.dav.Session(ctx, to.AccountID)
	if err != nil {
		return Saved{}, err
	}
	now := time.Now()
	own, err := d.store.own(ctx, userID, 0)
	if err != nil {
		return Saved{}, err
	}
	if err := own.people(&e.Change, e.SenderID); err != nil {
		return Saved{}, err
	}
	text, err := ics.Create(davstore.NewUID(), e.Change, now)
	if err != nil {
		return Saved{}, err
	}
	text, letters, err := own.notices("", text, e.Notify, now, loc)
	if err != nil {
		return Saved{}, err
	}
	id, err := s.Create(to, text)
	if err != nil {
		return Saved{}, err
	}
	out, err := d.saved(s.Ctx, userID, id, "", loc)
	out.Letters = letters
	return out, err
}

// Change changes an event, some occurrences of it, or its calendar.
func (d *Editor) Change(ctx context.Context, userID, id int64, c EventChange, loc *time.Location) (Saved, error) {
	if c.Following {
		if c.Only {
			return Saved{}, invalid.New(phrase.BadRequest.Say())
		}
		return d.changeFollowing(ctx, userID, id, c, loc)
	}
	s, o, err := d.dav.Open(ctx, userID, id, c.ETag)
	if err != nil {
		return Saved{}, d.explain(ctx, err, userID, id, c.Key, c.Only, loc)
	}
	own, err := d.store.own(ctx, userID, 0)
	if err != nil {
		return Saved{}, err
	}
	now := time.Now()
	if by, _ := ics.OrganizerOf(o.Data); by != "" && !own.has(by) && !c.Private() {
		return Saved{}, invalid.New(phrase.NotYourEvent.Say())
	}
	if err := own.people(&c.Change, c.SenderID); err != nil {
		return Saved{}, err
	}
	text, err := ics.Edit(o.Data, c.Key, c.Only, c.Change, c.DropMisfits, now, own.has)
	if err != nil {
		return Saved{}, missing(err)
	}
	text, letters, err := own.notices(o.Data, text, c.Notify, now, loc)
	if err != nil {
		return Saved{}, err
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
		out.Letters = letters
		if twice {
			out.Warning = phrase.EventTwice.Say()
		}
		return out, err
	}
	if err := s.Replace(o, text); err != nil {
		return Saved{}, d.explain(s.Ctx, err, userID, id, c.Key, c.Only, loc)
	}
	out, err := d.saved(s.Ctx, userID, id, c.Key, loc)
	out.Letters = letters
	return out, err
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

// Delete removes an event or some occurrences. undo brings it back, unless
// participants are told that it is cancelled. What is gone already, on the server or by a
// sync that has noticed it, counts as deleted, unless the participants should hear of it.
func (d *Editor) Delete(ctx context.Context, userID, id int64, r EventRemoval, loc *time.Location) (undo string, letters []Letter, err error) {
	undo, letters, err = d.delete(ctx, userID, id, r, loc)
	var conflict *Conflict
	if errors.As(err, &conflict) && conflict.Current == nil && r.Notify != SendNotices {
		return "", nil, nil
	}
	return undo, letters, err
}

func (d *Editor) delete(ctx context.Context, userID, id int64, r EventRemoval, loc *time.Location) (undo string, letters []Letter, err error) {
	s, o, err := d.dav.Open(ctx, userID, id, r.ETag)
	if err != nil {
		return "", nil, d.explain(ctx, err, userID, id, r.Key, r.Only, loc)
	}
	own, err := d.store.own(ctx, userID, 0)
	if err != nil {
		return "", nil, err
	}
	now, text := time.Now(), ""
	if r.Following && !r.Only {
		if text, _, err = own.split(o.Data, r.Key, now); err != nil {
			return "", nil, err
		}
	} else if r.Only {
		if text, err = ics.Remove(o.Data, r.Key, now, own.has); err != nil {
			return "", nil, missing(err)
		}
	}
	if text, letters, err = own.notices(o.Data, text, r.Notify, now, loc); err != nil {
		return "", nil, err
	}
	if text == "" {
		if err := s.Remove(o); err != nil {
			return "", nil, d.explain(s.Ctx, err, userID, id, r.Key, r.Only, loc)
		}
		if len(letters) > 0 {
			return "", letters, nil
		}
		return d.dav.Keep(userID, o, ""), nil, nil
	}
	if err := s.Replace(o, text); err != nil {
		return "", nil, d.explain(s.Ctx, err, userID, id, r.Key, r.Only, loc)
	}
	left, err := d.saved(s.Ctx, userID, id, "", loc)
	if err != nil || left.Event.ETag == "" || len(letters) > 0 {
		return "", letters, err // it is deleted, but cannot be brought back safely
	}
	return d.dav.Keep(userID, o, left.Event.ETag), nil, nil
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
	AccountID int64  `json:"accountId"`
	Name      string `json:"name"`
	Color     string `json:"color"` // #rrggbb
}

var validColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// CheckLook checks a name and a colour, and cleans the name. Nil stays as it is.
func CheckLook(name, color *string) error {
	if name != nil {
		clean, ok := davstore.CleanName(*name)
		if !ok {
			return invalid.New(phrase.CalendarName.Say(strconv.Itoa(davstore.MaxCollectionName)))
		}
		*name = clean
	}
	if color != nil && !validColor.MatchString(*color) {
		return invalid.New(phrase.BadColor.Say())
	}
	return nil
}

// CreateCalendar adds a calendar where the user has theirs.
func (d *Editor) CreateCalendar(ctx context.Context, c NewCalendar) (id int64, err error) {
	if err := CheckLook(&c.Name, &c.Color); err != nil {
		return 0, err
	}
	return d.dav.CreateCollection(ctx, c.AccountID, func(ctx context.Context, client *dav.Client, path string) error {
		return client.MakeCalendar(ctx, path, c.Name, c.Color, "VEVENT")
	})
}

// ChangeCalendar changes the name or the colour. Nil stays as it is.
func (d *Editor) ChangeCalendar(ctx context.Context, userID, id int64, name, color *string) error {
	if err := CheckLook(name, color); err != nil {
		return err
	}
	return d.dav.ChangeCollection(ctx, userID, id, name, color)
}

// DeleteCalendar removes a calendar with all its events. The name has to be
// right, because this cannot be undone.
func (d *Editor) DeleteCalendar(ctx context.Context, userID, id int64, name string) error {
	err := d.dav.DeleteCollection(ctx, userID, id, name)
	if errors.Is(err, davstore.ErrWrongName) {
		err = invalid.New(phrase.CalendarNameWrong.Say())
	}
	return err
}
