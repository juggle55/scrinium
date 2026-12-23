package calendar

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/phrase"
)

var (
	// ErrReadOnly means that the user may only read a calendar.
	ErrReadOnly = errors.New("the calendar is read-only")
	// ErrNoVersions means that the server sends no ETag, so that a change could
	// overwrite that of someone else.
	ErrNoVersions = errors.New("the server has no ETag for the event")
	// ErrUnclear means that nobody knows whether a change of an event was
	// stored.
	ErrUnclear = errors.New("no answer to a change of an event")
	// ErrCalendarUnclear means the same for a calendar.
	ErrCalendarUnclear = errors.New("no answer to a change of a calendar")
	// ErrUndoTooLate means that a deleted event cannot be brought back.
	ErrUndoTooLate = errors.New("too late to undo")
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
	sync  *Syncer
	trash trash
}

// NewEditor returns an Editor. It starts a sync after each change.
func NewEditor(store *Store, sync *Syncer) *Editor {
	return &Editor{store: store, sync: sync, trash: trash{deleted: map[string]deleted{}}}
}

const (
	writeTimeout = 20 * time.Second
	lookTimeout  = 10 * time.Second // for looking at the result
	contentType  = "text/calendar; charset=utf-8"
)

// session is the work for one request. A change that has begun goes on even if
// the browser leaves.
type session struct {
	*Editor
	ctx    context.Context
	userID int64
	client *dav.Client
	sealed []byte
}

func (d *Editor) session(ctx context.Context, userID int64) (*session, error) {
	client, sealed, err := d.store.client(ctx, userID)
	return &session{d, context.WithoutCancel(ctx), userID, client, sealed}, err
}

// changed tells the browsers, and looks for what else is new.
func (s *session) changed() {
	s.sync.changed(s.userID)
	s.sync.Now(s.userID)
}

// target is a calendar to write into.
type target struct {
	id       int64
	path     string
	name     string
	readOnly bool
}

func (s *Store) target(ctx context.Context, userID, id int64) (t target, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT id, path, name, read_only FROM dav_collections WHERE id = ? AND user_id = ? AND kind = 'calendar'`,
		id, userID).Scan(&t.id, &t.path, &t.name, &t.readOnly)
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNoCalendar
	}
	if err == nil && t.readOnly {
		return t, ErrReadOnly
	}
	return t, err
}

// --- events ----------------------------------------------------------------------

// Create stores a new event.
func (d *Editor) Create(ctx context.Context, userID int64, e NewEvent, loc *time.Location) (Saved, error) {
	to, err := d.store.target(ctx, userID, e.CalendarID)
	if err != nil {
		return Saved{}, err
	}
	s, err := d.session(ctx, userID)
	if err != nil {
		return Saved{}, err
	}
	text, err := ics.Create(newUID(), e.Change, time.Now())
	if err != nil {
		return Saved{}, err
	}
	path := dav.NewPath(to.path, ".ics")
	if err := s.put(path, text, ""); err != nil {
		return Saved{}, err
	}
	return s.saved(to.id, path, text, "", loc)
}

func newUID() string { return strings.ToLower(rand.Text()) + "@scrinium" }

// Change changes an event, one occurrence of it, or its calendar.
func (d *Editor) Change(ctx context.Context, userID, id int64, c EventChange, loc *time.Location) (Saved, error) {
	s, o, err := d.open(ctx, userID, id, c.ETag, c.Key, c.Only, loc)
	if err != nil {
		return Saved{}, err
	}
	text, err := ics.Edit(o.data, c.Key, c.Only, c.Change, c.DropMisfits, time.Now())
	if err != nil {
		return Saved{}, missing(err)
	}
	if c.CalendarID != 0 && c.CalendarID != o.calendarID {
		if c.Only {
			return Saved{}, invalid.New(phrase.BadRequest.Say())
		}
		return s.move(o, c, text, loc)
	}
	if err := s.put(o.path, text, o.etag); err != nil {
		return Saved{}, s.explain(err, o, c.Key, c.Only, loc)
	}
	return s.saved(o.calendarID, o.path, text, c.Key, loc)
}

func missing(err error) error {
	if errors.Is(err, ics.ErrNoOccurrence) {
		return ErrNotFound
	}
	return err
}

// open loads an event for a change and makes sure that it is the one which
// the user saw.
func (d *Editor) open(ctx context.Context, userID, id int64, etag, key string, only bool, loc *time.Location) (*session, object, error) {
	o, err := d.store.object(ctx, userID, id)
	if errors.Is(err, ErrNotFound) {
		return nil, o, &Conflict{}
	}
	if err != nil {
		return nil, o, err
	}
	if o.readOnly {
		return nil, o, ErrReadOnly
	}
	if o.etag == "" {
		return nil, o, ErrNoVersions
	}
	if !dav.SameETag(etag, o.etag) {
		return nil, o, d.conflict(ctx, userID, id, key, only, loc)
	}
	s, err := d.session(ctx, userID)
	return s, o, err
}

func (d *Editor) conflict(ctx context.Context, userID, id int64, key string, only bool, loc *time.Location) error {
	if !only {
		key = ""
	}
	current, err := d.store.Event(ctx, userID, id, key, loc)
	if errors.Is(err, ErrNotFound) {
		return &Conflict{}
	}
	if err != nil {
		return err
	}
	return &Conflict{&current}
}

// explain turns a refused precondition into a conflict with the version that
// the server has now.
func (s *session) explain(err error, o object, key string, only bool, loc *time.Location) error {
	if !dav.HasStatus(err, http.StatusPreconditionFailed) {
		return err
	}
	if err := s.reload(o); err != nil {
		return err
	}
	return s.conflict(s.ctx, s.userID, o.id, key, only, loc)
}

// reload brings the copy of one event up to date.
func (s *session) reload(o object) error {
	ctx, cancel := context.WithTimeout(s.ctx, lookTimeout)
	defer cancel()
	data, etag, err := s.client.Get(ctx, o.path)
	if err != nil && !gone(err) {
		return err
	}
	wasGone := err != nil
	err = s.store.write(ctx, s.userID, s.sealed, func(tx *sql.Tx) error {
		if wasGone {
			return deleteObject(ctx, tx, o.calendarID, o.path)
		}
		return putObject(ctx, tx, o.calendarID, dav.Item{Path: o.path, ETag: etag, Data: string(data)})
	})
	s.changed()
	return err
}

func gone(err error) bool {
	return dav.HasStatus(err, http.StatusNotFound) || dav.HasStatus(err, http.StatusGone)
}

// move creates the event in another calendar, and then deletes the old one. If
// something breaks in between, it exists twice instead of nowhere.
func (s *session) move(o object, c EventChange, text string, loc *time.Location) (Saved, error) {
	to, err := s.store.target(s.ctx, s.userID, c.CalendarID)
	if err != nil {
		return Saved{}, err
	}
	ctx, cancel := context.WithTimeout(s.ctx, lookTimeout)
	defer cancel()
	if _, etag, err := s.client.Get(ctx, o.path); gone(err) || (err == nil && !dav.SameETag(etag, o.etag)) {
		if err := s.reload(o); err != nil {
			return Saved{}, err
		}
		return Saved{}, s.conflict(s.ctx, s.userID, o.id, "", false, loc)
	} else if err != nil {
		return Saved{}, err
	}
	path := dav.NewPath(to.path, ".ics")
	if err := s.put(path, text, ""); err != nil {
		return Saved{}, err
	}
	removed := s.remove(o.path, o.etag)
	if removed == nil {
		removed = s.forget(o)
	}
	out, err := s.saved(to.id, path, text, c.Key, loc)
	if removed != nil {
		out.Warning = phrase.EventTwice.Say()
	}
	return out, err
}

// Delete removes an event or one occurrence. The result is for Undo.
func (d *Editor) Delete(ctx context.Context, userID, id int64, etag, key string, only bool, loc *time.Location) (undo string, err error) {
	s, o, err := d.open(ctx, userID, id, etag, key, only, loc)
	if err != nil {
		return "", err
	}
	back := deleted{userID: userID, calendarID: o.calendarID, path: o.path, text: o.data}
	text := ""
	if only {
		if text, err = ics.Remove(o.data, key, time.Now()); err != nil {
			return "", missing(err)
		}
	}
	if text == "" {
		if err := s.remove(o.path, o.etag); err != nil {
			return "", s.explain(err, o, key, only, loc)
		}
		err = s.forget(o)
		s.changed()
		return d.trash.add(back), err
	}
	if err := s.put(o.path, text, o.etag); err != nil {
		return "", s.explain(err, o, key, only, loc)
	}
	saved, err := s.saved(o.calendarID, o.path, text, "", loc)
	if err != nil || saved.Event.ETag == "" {
		return "", err // it is deleted, but cannot be brought back safely
	}
	back.etag = saved.Event.ETag
	return d.trash.add(back), nil
}

// forget removes an event from the copy.
func (s *session) forget(o object) error {
	return s.store.write(s.ctx, s.userID, s.sealed, func(tx *sql.Tx) error { return deleteObject(s.ctx, tx, o.calendarID, o.path) })
}

// Undo stores what was deleted again.
func (d *Editor) Undo(ctx context.Context, userID int64, undo string, loc *time.Location) (Saved, error) {
	back, ok := d.trash.get(userID, undo)
	if !ok {
		return Saved{}, ErrUndoTooLate
	}
	s, err := d.session(ctx, userID)
	if err != nil {
		return Saved{}, err
	}
	if err := s.put(back.path, back.text, back.etag); dav.HasStatus(err, http.StatusPreconditionFailed) {
		return Saved{}, ErrUndoTooLate // something else is there by now
	} else if err != nil {
		return Saved{}, err
	}
	d.trash.remove(undo)
	return s.saved(back.calendarID, back.path, back.text, "", loc)
}

// put stores an object. Without an answer, it looks whether the object has
// arrived.
func (s *session) put(path, text, ifMatch string) error {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n") // XML answers lose it
	ctx, cancel := context.WithTimeout(s.ctx, writeTimeout)
	defer cancel()
	_, err := s.client.Put(ctx, path, contentType, []byte(text), ifMatch)
	if !unclear(err) {
		return err
	}
	return s.look(path, err, func(data string) bool { return ics.Stamp(data) == ics.Stamp(text) })
}

// remove deletes an object, and treats a missing one as deleted.
func (s *session) remove(path, ifMatch string) error {
	ctx, cancel := context.WithTimeout(s.ctx, writeTimeout)
	defer cancel()
	err := s.client.Delete(ctx, path, ifMatch)
	switch {
	case gone(err):
		return nil
	case !unclear(err):
		return err
	}
	if err := s.look(path, err, func(string) bool { return false }); !errors.Is(err, errNothingThere) {
		return err
	}
	return nil
}

// errNothingThere is the failure of a request after which an object does not
// exist.
var errNothingThere = errors.New("the object does not exist")

// look finds out what became of a request that failed with err.
func (s *session) look(path string, err error, arrived func(data string) bool) error {
	ctx, cancel := context.WithTimeout(s.ctx, lookTimeout)
	defer cancel()
	data, _, lookErr := s.client.Get(ctx, path)
	switch {
	case gone(lookErr):
		return errors.Join(err, errNothingThere)
	case lookErr != nil:
		return ErrUnclear
	case arrived(string(data)):
		return nil
	}
	return err
}

// unclear reports whether the server may have done what it was asked for,
// although the request failed.
func unclear(err error) bool {
	var failed *dav.Error
	if !errors.As(err, &failed) {
		return false
	}
	var op *net.OpError
	if errors.As(err, &op) && op.Op == "dial" {
		return false // it never heard of it
	}
	return failed.Kind == dav.Unreachable || failed.Kind == dav.TooLarge || failed.Status >= 500
}

// saved loads an event after a change, because servers store it in a different
// form than it was sent.
func (s *session) saved(calendarID int64, path, text, key string, loc *time.Location) (Saved, error) {
	defer s.changed()
	ctx, cancel := context.WithTimeout(s.ctx, lookTimeout)
	defer cancel()
	item := dav.Item{Path: path, Data: text} // without an ETag, the next sync loads it
	if data, etag, err := s.client.Get(ctx, path); err == nil {
		item.Data, item.ETag = string(data), etag
	}
	ctx = s.ctx // what was stored must be known, however long the server took
	if err := s.store.write(ctx, s.userID, s.sealed, func(tx *sql.Tx) error {
		return putObject(ctx, tx, calendarID, item)
	}); err != nil {
		return Saved{}, err
	}
	var id int64
	if err := s.store.db.QueryRowContext(ctx, `SELECT id FROM dav_objects WHERE collection_id = ? AND path = ?`, calendarID, path).Scan(&id); err != nil {
		return Saved{}, err
	}
	event, err := s.store.Event(ctx, s.userID, id, key, loc)
	if errors.Is(err, ErrNotFound) && key != "" { // moved with the series
		event, err = s.store.Event(ctx, s.userID, id, "", loc)
	}
	return Saved{Event: event}, err
}

// --- undo --------------------------------------------------------------------------

const (
	undoTime = 2 * time.Minute
	undoMax  = 5 // for each user
)

// deleted is what Undo needs. It is only kept in memory.
type deleted struct {
	userID, calendarID int64
	path, text         string
	etag               string // of what is left, empty if there must be nothing
	at                 time.Time
}

type trash struct {
	mu      sync.Mutex
	deleted map[string]deleted
}

func (t *trash) add(d deleted) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	d.at = time.Now()
	oldest, n := "", 0
	for key, other := range t.deleted {
		if time.Since(other.at) > undoTime {
			delete(t.deleted, key)
		} else if other.userID == d.userID {
			if n++; oldest == "" || other.at.Before(t.deleted[oldest].at) {
				oldest = key
			}
		}
	}
	if n >= undoMax {
		delete(t.deleted, oldest)
	}
	key := rand.Text()
	t.deleted[key] = d
	return key
}

func (t *trash) get(userID int64, key string) (deleted, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	d, ok := t.deleted[key]
	return d, ok && d.userID == userID && time.Since(d.at) <= undoTime
}

func (t *trash) remove(key string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.deleted, key)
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
	return d.changeCalendars(ctx, userID, func(ctx context.Context, s *session, homes []string) (string, bool, error) {
		path := dav.NewPath(homes[0], "/")
		return path, true, s.client.MakeCalendar(ctx, path, c.Name, c.Color)
	})
}

// ChangeCalendar changes the name or the colour. Nil stays as it is.
func (d *Editor) ChangeCalendar(ctx context.Context, userID, id int64, name, color *string) error {
	if err := checkLook(name, color); err != nil {
		return err
	}
	t, err := d.store.target(ctx, userID, id)
	if err != nil {
		return err
	}
	return d.changeCalendars(ctx, userID, func(ctx context.Context, s *session, _ []string) (string, bool, error) {
		return "", false, s.client.SetLook(ctx, t.path, name, color)
	})
}

// DeleteCalendar removes a calendar with all its events. The name has to be
// right, because this cannot be undone.
func (d *Editor) DeleteCalendar(ctx context.Context, userID, id int64, name string) error {
	t, err := d.store.target(ctx, userID, id)
	if err != nil {
		return err
	}
	if strings.TrimSpace(name) != t.name {
		return invalid.New(phrase.CalendarNameWrong.Say())
	}
	return d.changeCalendars(ctx, userID, func(ctx context.Context, s *session, _ []string) (string, bool, error) {
		err := s.client.DeleteCollection(ctx, t.path)
		if gone(err) {
			err = nil
		}
		return t.path, false, err
	})
}

// changeCalendars runs change and loads the list of calendars again. If the
// result is unclear, change has worked if the calendar at path exists or not, as
// it says. Without a path, there is no way to know.
func (d *Editor) changeCalendars(ctx context.Context, userID int64, change func(context.Context, *session, []string) (path string, exists bool, err error)) error {
	s, err := d.session(ctx, userID)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(s.ctx, writeTimeout)
	defer cancel()
	homes, err := s.client.Homes(ctx)
	if err != nil {
		return err
	}
	path, wanted, failed := change(ctx, s, homes)
	if failed != nil && !unclear(failed) {
		return failed
	}
	defer s.changed()

	ctx, cancel = context.WithTimeout(s.ctx, lookTimeout)
	defer cancel()
	list, err := s.client.Calendars(ctx, homes)
	if err != nil {
		if failed != nil {
			return ErrCalendarUnclear
		}
		return nil // the next sync tries again
	}
	if failed != nil {
		if path == "" {
			return ErrCalendarUnclear
		}
		exists := false
		for _, c := range list {
			exists = exists || strings.TrimSuffix(dav.PathKey(c.Path), "/") == strings.TrimSuffix(dav.PathKey(path), "/")
		}
		if exists != wanted {
			return failed
		}
	}
	return s.store.write(ctx, s.userID, s.sealed, func(tx *sql.Tx) error {
		_, err := replaceCalendars(ctx, tx, s.userID, list)
		return err
	})
}
