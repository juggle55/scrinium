package calendar

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/dav"
)

// collection is a stored calendar as the sync needs it.
type collection struct {
	id                   int64
	path                 string
	syncToken, seenToken string
}

func (s *Store) collections(ctx context.Context, userID int64) ([]collection, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, path, sync_token, seen_token FROM dav_collections WHERE user_id = ? AND kind = 'calendar' ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []collection
	for rows.Next() {
		var c collection
		if err := rows.Scan(&c.id, &c.path, &c.syncToken, &c.seenToken); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

type storedObject struct{ path, etag string }

// objects returns the paths and ETags in a calendar by dav.PathKey.
func (s *Store) objects(ctx context.Context, collectionID int64) (map[string]storedObject, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT path, etag FROM dav_objects WHERE collection_id = ?`, collectionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]storedObject{}
	for rows.Next() {
		var o storedObject
		if err := rows.Scan(&o.path, &o.etag); err != nil {
			return nil, err
		}
		out[dav.PathKey(o.path)] = o
	}
	return out, rows.Err()
}

// putObject stores what the server sent, readable or not. An unreadable object
// is not loaded again until its ETag changes.
func putObject(ctx context.Context, tx *sql.Tx, collectionID int64, item dav.Item) error {
	obj, parseErr := ics.Parse(item.Data)
	uid := ""
	if parseErr == nil {
		uid = obj.UID
	}
	var id int64
	err := tx.QueryRowContext(ctx, `INSERT INTO dav_objects (collection_id, path, etag, uid, data, unreadable) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (collection_id, path) DO UPDATE SET etag = excluded.etag, uid = excluded.uid, data = excluded.data, unreadable = excluded.unreadable
		RETURNING id`, collectionID, item.Path, item.ETag, uid, item.Data, parseErr != nil).Scan(&id)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM events WHERE object_id = ?`, id); err != nil {
		return err
	}
	if parseErr != nil || !obj.HasEvents() {
		return nil
	}
	first, last := obj.Bounds()
	end := sql.NullInt64{Int64: last.Unix(), Valid: !last.IsZero()}
	_, err = tx.ExecContext(ctx, `INSERT INTO events (object_id, collection_id, first_at, last_at) VALUES (?, ?, ?, ?)`, id, collectionID, first.Unix(), end)
	return err
}

// ErrNotFound means that the event does not exist, or belongs to someone else.
var ErrNotFound = errors.New("event not found")

// ErrNoCalendar means the same for a calendar.
var ErrNoCalendar = errors.New("calendar not found")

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
	// Incomplete means that Scrinium does not calculate the other occurrences.
	Incomplete bool `json:"incomplete"`

	start time.Time
}

// Period is the answer to what takes place in a period.
type Period struct {
	Events []Occurrence `json:"events"` // by start
	// Truncated means that there are too many events to return all.
	Truncated bool `json:"truncated"`
}

// Events returns what takes place between from and to, for someone in loc.
func (s *Store) Events(ctx context.Context, userID int64, from, to time.Time, loc *time.Location) (Period, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT o.id, o.collection_id, o.data FROM dav_collections c
		JOIN events e ON e.collection_id = c.id JOIN dav_objects o ON o.id = e.object_id
		WHERE c.user_id = ? AND c.kind = 'calendar' AND e.first_at < ? AND (e.last_at IS NULL OR e.last_at >= ?) ORDER BY o.id`,
		userID, to.Unix(), from.Unix())
	if err != nil {
		return Period{}, err
	}
	defer rows.Close()
	type object struct {
		id, calendarID int64
		data           string
	}
	var objects []object
	for rows.Next() {
		var o object
		if err := rows.Scan(&o.id, &o.calendarID, &o.data); err != nil {
			return Period{}, err
		}
		objects = append(objects, o)
	}
	if err := rows.Err(); err != nil {
		return Period{}, err
	}
	rows.Close() // others need the connection while this calculates

	out, budget := Period{Events: []Occurrence{}}, ics.NewBudget()
	for _, stored := range objects {
		obj, err := ics.Parse(stored.data)
		if err != nil {
			continue // cannot happen, it was readable before
		}
		for _, o := range obj.Expand(from, to, loc, budget) {
			out.Events = append(out.Events, toOccurrence(stored.id, stored.calendarID, o, loc))
		}
	}
	out.Truncated = budget.Exceeded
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

func toOccurrence(eventID, calendarID int64, o ics.Occurrence, loc *time.Location) Occurrence {
	out := Occurrence{EventID: eventID, CalendarID: calendarID, Key: o.Key, AllDay: o.AllDay, Title: o.Event.Summary(), Location: o.Event.Location(),
		Repeats: o.Repeats, Cancelled: o.Event.Cancelled(), Incomplete: o.Incomplete, start: o.Start}
	format := func(t time.Time) string { return t.UTC().Format(time.RFC3339) }
	if o.AllDay {
		// Midnight may not exist on the day the clocks change; noon does.
		format = func(t time.Time) string { return t.In(loc).Add(2 * time.Hour).Format(time.DateOnly) }
	}
	out.Start, out.End = format(o.Start), format(o.End)
	return out
}

// object is a stored event with everything that a change needs.
type object struct {
	id, calendarID   int64
	path, etag, data string
	readOnly         bool
}

func (s *Store) object(ctx context.Context, userID, id int64) (o object, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT o.id, o.collection_id, o.path, o.etag, o.data, c.read_only FROM events e JOIN dav_objects o ON o.id = e.object_id
		JOIN dav_collections c ON c.id = o.collection_id WHERE o.id = ? AND c.user_id = ?`, id, userID).
		Scan(&o.id, &o.calendarID, &o.path, &o.etag, &o.data, &o.readOnly)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return o, err
}

// EventDetails is everything about one occurrence.
type EventDetails struct {
	Occurrence
	ics.Details
	// ETag names the version, see EventChange.
	ETag string `json:"etag"`
}

// Event returns one occurrence by its key. Without a key, it returns the event,
// or the first occurrence of a series.
func (s *Store) Event(ctx context.Context, userID, id int64, key string, loc *time.Location) (EventDetails, error) {
	stored, err := s.object(ctx, userID, id)
	if err != nil {
		return EventDetails{}, err
	}
	obj, err := ics.Parse(stored.data)
	if err != nil {
		return EventDetails{}, ErrNotFound
	}
	o, ok := obj.Find(key, loc)
	if !ok {
		return EventDetails{}, ErrNotFound
	}
	return EventDetails{toOccurrence(id, stored.calendarID, o, loc), obj.Details(o), stored.etag}, nil
}
