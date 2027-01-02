// Package calendar knows what the calendars and events are that package davstore
// keeps a copy of, and changes them.
package calendar

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/calendar/queries"
	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/phrase"
)

// Kind describes calendars and events for the sync.
var Kind = &davstore.Kind{
	Name:          "calendar",
	Content:       dav.Calendars,
	Read:          read,
	Table:         "events",
	Others:        []string{"tasks"},
	Fits:          func(c davstore.Collection) bool { return c.Events },
	Indexed:       `SELECT 1 FROM event_texts WHERE object_id = i.object_id`,
	Unread:        `SELECT object_id FROM tasks_to_read`,
	Stamp:         ics.Stamp,
	ContentType:   "text/calendar; charset=utf-8",
	Ending:        ".ics",
	BatchSize:     100,
	Changed:       events.TypeCalendarChanged,
	StatusChanged: events.TypeCalendarStatus,
	NotLoaded:     phrase.CalendarsNotLoaded.Say(),
}

// TaskKind describes the tasks in the same calendars.
var TaskKind = func() *davstore.Kind {
	k := *Kind
	k.Table, k.Others, k.Of = "tasks", nil, Kind
	k.Fits = func(c davstore.Collection) bool { return c.Tasks }
	return &k
}()

// read finds out when an event takes place, and what there is to do. Journals and the like are only
// kept.
func read(data string) (uid string, index davstore.Index, err error) {
	obj, err := ics.Parse(data)
	if err != nil {
		return "", nil, err
	}
	if !obj.HasEvents() {
		return readTask(data, obj.UID)
	}
	first, last := obj.Bounds()
	return obj.UID, func(ctx context.Context, tx *sql.Tx, collectionID, objectID int64) error {
		q := queries.New(tx)
		if err := q.AddEvent(ctx, queries.AddEventParams{ObjectID: objectID, CollectionID: collectionID, FirstAt: db.At(first), LastAt: db.Maybe(last)}); err != nil {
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
	ID int64 `json:"id"`
	// AccountID is null for a calendar that is from an address, for birthdays, and for what others share.
	AccountID *int64 `json:"accountId"`
	Name      string `json:"name"`
	Color     string `json:"color"` // #rrggbb or #rrggbbaa, empty if the server has none
	ReadOnly  bool   `json:"readOnly"`
	// ServerReadOnly means that the server allows nothing else. Without it, the user
	// has chosen that, for this calendar or for its whole account, or has paused the account.
	ServerReadOnly bool `json:"serverReadOnly"`
	// Hidden calendars are left out by the browser, not by the API.
	Hidden bool `json:"hidden"`
	// Unreadable counts events that Scrinium cannot read and does not show.
	Unreadable int `json:"unreadable"`
	// Invitations is set for the calendar that the last answer to an invitation was
	// stored in, and where the next one goes. Making it read-only ends that.
	Invitations bool `json:"invitations"`
	// Birthdays is set for the calendar that is made of the contacts. It has no name, and 0 as
	// its id.
	Birthdays bool `json:"birthdays,omitempty"`
	// Subscription is set for a calendar that is loaded from an address.
	Subscription *Subscription `json:"subscription,omitempty"`
	// Owner is only set for a calendar that someone else shares. Hidden is then the choice
	// for the share, and ReadOnly is about what the user may do.
	Owner *davstore.Owner `json:"owner,omitempty"`
}

// Subscription is where a calendar comes from, and whether that works.
type Subscription struct {
	Host string `json:"host"`
	// Remind is whether its events remind. That is up to the user, and not to the file.
	Remind      bool   `json:"remind"`
	LastSuccess string `json:"lastSuccess"` // RFC 3339, empty if never
	// LastError is missing while everything works.
	LastError phrase.Text `json:"lastError,omitempty"`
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

// Calendars returns the calendars as they were loaded last, then the one with birthdays if the
// user wants it, and then those that others share.
func (s *Store) Calendars(ctx context.Context, userID int64) ([]Calendar, error) {
	rows, err := s.q.Calendars(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := []Calendar{}
	for _, c := range rows {
		calendar := Calendar{ID: c.ID, AccountID: davstore.Of(c.AccountID), Name: c.Name, Color: c.Color, ReadOnly: !c.Writable, ServerReadOnly: c.ReadOnly, Hidden: c.Hidden,
			Unreadable: int(c.Unreadable), Invitations: c.Invitations}
		if c.Subscribed {
			calendar.Subscription = &Subscription{Host: c.Host, Remind: c.Remind, LastSuccess: c.LastSuccess.Seconds()}
			calendar.Unreadable += int(c.LeftOut)
			if c.ErrorText != "" {
				if err := json.Unmarshal([]byte(c.ErrorText), &calendar.Subscription.LastError); err != nil {
					return nil, err
				}
			}
		}
		out = append(out, calendar)
	}
	birthdays, err := s.Birthdays(ctx, userID)
	if err != nil {
		return nil, err
	}
	if birthdays.Shown {
		out = append(out, Calendar{Color: birthdayColor, ReadOnly: true, ServerReadOnly: true, Hidden: birthdays.Hidden, Birthdays: true})
	}
	shared, err := s.q.SharedCalendars(ctx, userID)
	for _, c := range shared {
		out = append(out, Calendar{ID: c.ID, Name: c.Name, Color: c.Color, ReadOnly: !c.Writable, ServerReadOnly: !c.Writable, Hidden: c.Hidden,
			Owner: &davstore.Owner{Name: c.Owner, ShareID: c.ShareID, UserID: c.OwnerID, AccountID: c.AccountID}})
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
