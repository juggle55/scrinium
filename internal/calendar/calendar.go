// Package calendar knows what the calendars and events are that package davstore
// keeps a copy of, and changes them.
package calendar

import (
	"context"
	"database/sql"

	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/phrase"
)

// Kind describes calendars and events for the sync.
var Kind = &davstore.Kind{
	Name:          "calendar",
	Content:       dav.Calendars,
	Read:          read,
	Table:         "events",
	Indexed:       `SELECT 1 FROM event_texts WHERE object_id = i.object_id`,
	Stamp:         ics.Stamp,
	ContentType:   "text/calendar; charset=utf-8",
	Ending:        ".ics",
	BatchSize:     100,
	Changed:       events.TypeCalendarChanged,
	StatusChanged: events.TypeCalendarStatus,
	NotLoaded:     phrase.CalendarsNotLoaded.Say(),
}

// read finds out when an event takes place. Tasks and the like are only kept.
func read(data string) (uid string, index davstore.Index, err error) {
	obj, err := ics.Parse(data)
	if err != nil {
		return "", nil, err
	}
	if !obj.HasEvents() {
		return obj.UID, nil, nil
	}
	first, last := obj.Bounds()
	end := sql.NullInt64{Int64: last.Unix(), Valid: !last.IsZero()}
	return obj.UID, func(ctx context.Context, tx *sql.Tx, collectionID, objectID int64) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO events (object_id, collection_id, first_at, last_at) VALUES (?, ?, ?, ?)`, objectID, collectionID, first.Unix(), end); err != nil {
			return err
		}
		for _, t := range obj.Texts() {
			var id int64
			if err := tx.QueryRowContext(ctx, `INSERT INTO event_texts (object_id, key, repeats) VALUES (?, ?, ?) RETURNING id`, objectID, t.Key, t.Repeats).Scan(&id); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO event_search (rowid, text) VALUES (?, ?)`, id, t.Text); err != nil {
				return err
			}
		}
		return nil
	}, nil
}

// Calendar is a calendar on the server.
type Calendar struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Color    string `json:"color"` // #rrggbb or #rrggbbaa, empty if the server has none
	ReadOnly bool   `json:"readOnly"`
	// Hidden calendars are left out by the browser, not by the API.
	Hidden bool `json:"hidden"`
	// Unreadable counts events that Scrinium cannot read and does not show.
	Unreadable int `json:"unreadable"`
}

// Store reads calendars and events. Every method is limited to one user.
type Store struct {
	dav *davstore.Store
	db  *sql.DB
}

// NewStore returns a Store for the calendars in the copy.
func NewStore(copy *davstore.Store) *Store { return &Store{copy, copy.DB()} }

// Calendars returns the calendars as they were loaded last.
func (s *Store) Calendars(ctx context.Context, userID int64) ([]Calendar, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, color, read_only, hidden,
		(SELECT COUNT(*) FROM dav_objects o WHERE o.collection_id = dav_collections.id AND o.unreadable) FROM dav_collections
		WHERE user_id = ? AND kind = 'calendar' ORDER BY name COLLATE NOCASE, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Calendar{}
	for rows.Next() {
		var c Calendar
		if err := rows.Scan(&c.ID, &c.Name, &c.Color, &c.ReadOnly, &c.Hidden, &c.Unreadable); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SetHidden stores whether the user wants to see a calendar.
func (s *Store) SetHidden(ctx context.Context, userID, id int64, hidden bool) error {
	return s.dav.SetHidden(ctx, userID, Kind, id, hidden)
}
