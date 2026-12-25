// Package calendar knows what the calendars and events are that package davstore
// keeps a copy of, and changes them.
package calendar

import (
	"context"
	"database/sql"

	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/calendar/queries"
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
		q := queries.New(tx)
		if err := q.AddEvent(ctx, queries.AddEventParams{ObjectID: objectID, CollectionID: collectionID, FirstAt: first.Unix(), LastAt: end}); err != nil {
			return err
		}
		for _, t := range obj.Texts() {
			id, err := q.AddEventText(ctx, queries.AddEventTextParams{ObjectID: objectID, Key: t.Key, Repeats: t.Repeats})
			if err != nil {
				return err
			}
			if err := q.IndexEventText(ctx, queries.IndexEventTextParams{ID: id, Text: t.Text}); err != nil {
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
	// ServerReadOnly means that the server allows nothing else. Without it, the user
	// has chosen that.
	ServerReadOnly bool `json:"serverReadOnly"`
	// Hidden calendars are left out by the browser, not by the API.
	Hidden bool `json:"hidden"`
	// Unreadable counts events that Scrinium cannot read and does not show.
	Unreadable int `json:"unreadable"`
	// Invitations is set for the calendar that the last answer to an invitation was
	// stored in, and where the next one goes. Making it read-only ends that.
	Invitations bool `json:"invitations"`
	// Owner is only set for a calendar that someone else shares. Hidden is then the choice
	// for the share, and ReadOnly is about what the user may do.
	Owner *davstore.Owner `json:"owner,omitempty"`
}

// Store reads calendars and events. Every method is limited to one user.
type Store struct {
	dav *davstore.Store
	db  *sql.DB
	q   *queries.Queries
}

// NewStore returns a Store for the calendars in the copy.
func NewStore(copy *davstore.Store) *Store {
	return &Store{dav: copy, db: copy.DB(), q: queries.New(copy.DB())}
}

// Calendars returns the calendars as they were loaded last, and then those that others share.
func (s *Store) Calendars(ctx context.Context, userID int64) ([]Calendar, error) {
	rows, err := s.q.Calendars(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := []Calendar{}
	for _, c := range rows {
		out = append(out, Calendar{ID: c.ID, Name: c.Name, Color: c.Color, ReadOnly: !c.Writable, ServerReadOnly: c.ReadOnly, Hidden: c.Hidden,
			Unreadable: int(c.Unreadable), Invitations: c.Invitations})
	}
	shared, err := s.q.SharedCalendars(ctx, userID)
	for _, c := range shared {
		out = append(out, Calendar{ID: c.ID, Name: c.Name, Color: c.Color, ReadOnly: !c.Writable, ServerReadOnly: !c.Writable, Hidden: c.Hidden,
			Owner: &davstore.Owner{Name: c.Owner, ShareID: c.ShareID, UserID: c.OwnerID}})
	}
	return out, err
}

// SetHidden stores whether the user wants to see a calendar.
func (s *Store) SetHidden(ctx context.Context, userID, id int64, hidden bool) error {
	return s.dav.SetHidden(ctx, userID, Kind, id, hidden)
}

// SetReadOnly stores whether the user wants to only read a calendar.
func (s *Store) SetReadOnly(ctx context.Context, userID, id int64, readOnly bool) error {
	return s.dav.SetReadOnly(ctx, userID, Kind, id, readOnly)
}
