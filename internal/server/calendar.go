package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/contacts"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/shares"
)

const calendarTimeout = 20 * time.Second

func (s *server) getDAVAccount(ctx context.Context, _ none) (davstore.Account, error) {
	return s.opts.DAV.Account(ctx, userID(ctx))
}

type davLoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// saveDAVAccount logs in first and stores nothing if that fails.
func (s *server) saveDAVAccount(ctx context.Context, in with[davLoginRequest]) (davstore.Account, error) {
	trying, cancel := context.WithTimeout(ctx, calendarTimeout)
	defer cancel()
	if err := s.opts.DAV.Save(trying, userID(ctx), in.Body.Username, in.Body.Password); err != nil {
		return davstore.Account{}, err
	}
	s.opts.DAVSync.LoginChanged(userID(ctx))
	return s.opts.DAV.Account(ctx, userID(ctx))
}

func (s *server) deleteDAVAccount(ctx context.Context, _ none) error {
	err := s.opts.DAV.Delete(ctx, userID(ctx))
	if err == nil {
		s.opts.DAVSync.LoginRemoved(userID(ctx))
	}
	return err
}

// calendarsResponse has the calendars as they were loaded last.
type calendarsResponse struct {
	Calendars []calendar.Calendar `json:"calendars"`
	Status    *davstore.Status    `json:"status"` // null without a login
	// Birthdays are the settings for that calendar, which is only in the list if it is shown.
	Birthdays calendar.BirthdaySettings `json:"birthdays"`
}

// listCalendars returns the calendars as they were loaded last, with those that others share.
// Someone without a login can have some of these.
func (s *server) listCalendars(ctx context.Context, _ none) (calendarsResponse, error) {
	list, err := s.opts.Calendar.Calendars(ctx, userID(ctx))
	for _, c := range list {
		s.ownerState(c.Owner, calendar.Kind)
	}
	if err != nil {
		return calendarsResponse{}, err
	}
	birthdays, err := s.opts.Calendar.Birthdays(ctx, userID(ctx))
	return calendarsResponse{list, s.opts.DAVSync.Status(userID(ctx), calendar.Kind), birthdays}, err
}

func (s *server) createCalendar(ctx context.Context, in with[calendar.NewCalendar]) error {
	_, err := s.opts.CalendarEditor.CreateCalendar(ctx, userID(ctx), in.Body)
	return err
}

// calendarChange leaves out what stays.
type calendarChange struct {
	Hidden   *bool   `json:"hidden"`
	ReadOnly *bool   `json:"readOnly"`
	Name     *string `json:"name"`
	Color    *string `json:"color"` // #rrggbb
}

// updateCalendar hides a calendar or shows it again and makes it read-only or not,
// which only concerns Scrinium, and changes its name or colour on the server.
func (s *server) updateCalendar(ctx context.Context, in byIDWith[partial[calendarChange]]) error {
	req := in.Body.Given
	if req == (calendarChange{}) {
		return errBadRequest
	}
	var look func(owner int64) error
	if req.Name != nil || req.Color != nil {
		look = func(owner int64) error {
			return s.opts.CalendarEditor.ChangeCalendar(ctx, owner, in.ID, req.Name, req.Color)
		}
	}
	return s.changeCollection(ctx, access.Calendar, calendar.Kind, in.ID, req.Hidden, req.ReadOnly, look)
}

// changeCollection changes a calendar or an address book. look does that on the server, and
// is nil if nothing of it changes there.
func (s *server) changeCollection(ctx context.Context, what access.Kind, kind *davstore.Kind, id int64, hidden, readOnly *bool, look func(owner int64) error) error {
	g, err := s.collectionToChange(ctx, what, id, look != nil, readOnly)
	if err != nil {
		return err
	}
	// The server only takes something while the collection is not read-only: after that
	// ends, and before it begins.
	if readOnly != nil && !*readOnly {
		err = s.opts.DAV.SetReadOnly(ctx, g.Owner, kind, id, false)
	}
	if err == nil && look != nil {
		err = look(g.Owner)
	}
	if err == nil && readOnly != nil && *readOnly {
		err = s.opts.DAV.SetReadOnly(ctx, g.Owner, kind, id, true)
	}
	if err == nil && hidden != nil {
		err = s.opts.DAV.SetHidden(ctx, g.Owner, kind, id, *hidden)
		s.opts.Push.RemindersChanged(g.Owner) // of events or birthdays
	}
	if hidden != nil || readOnly != nil {
		status := events.TypeCalendarStatus
		if kind == contacts.Kind {
			status = events.TypeContactsStatus
		}
		s.opts.Events.Publish(g.Owner, events.Event{Type: status}) // other windows
	}
	return err
}

// collectionToChange asks about a calendar or an address book. Its settings in Scrinium
// can always change, but how it looks on the server only if it is not read-only, or
// stops to be with the same request.
func (s *server) collectionToChange(ctx context.Context, kind access.Kind, id int64, look bool, readOnly *bool) (access.Grant, error) {
	need := access.Read
	if look && (readOnly == nil || *readOnly) {
		need = access.Write
	}
	if _, err := s.may(ctx, need, kind, id); err != nil {
		return access.Grant{}, err
	}
	return s.may(ctx, access.Write, access.CollectionSettings, id)
}

// calendarRemoval repeats the name, because this cannot be undone.
type calendarRemoval struct {
	Name string `json:"name"`
}

func (s *server) deleteCalendar(ctx context.Context, in byIDWith[calendarRemoval]) error {
	g, err := s.may(ctx, access.Write, access.Calendar, in.ID)
	if err != nil {
		return err
	}
	return s.opts.CalendarEditor.DeleteCalendar(ctx, g.Owner, in.ID, in.Body.Name)
}

// refreshCalendars starts a sync and does not wait for it.
func (s *server) refreshCalendars(ctx context.Context, _ none) error {
	s.opts.DAVSync.Now(userID(ctx), calendar.Kind)
	return nil
}

// maxPeriod is a year with some days before and after.
const maxPeriod = 400 * 24 * time.Hour

// zoned is where the user is, like Europe/Berlin. Whole days and local times depend on
// it.
type zoned struct {
	TimeZone string `query:"timeZone"`
}

type eventsBetween struct {
	From string `query:"from"` // RFC 3339
	To   string `query:"to"`   // RFC 3339
	zoned
}

func (s *server) listEvents(ctx context.Context, in eventsBetween) (period calendar.Period, err error) {
	from, err1 := time.Parse(time.RFC3339, in.From)
	to, err2 := time.Parse(time.RFC3339, in.To)
	if err1 != nil || err2 != nil || !from.Before(to) || to.Sub(from) > maxPeriod {
		return period, invalid.New(phrase.Untranslated("from and to must be times like 2026-01-31T00:00:00Z, at most 400 days apart"))
	}
	loc, err := timeZone(in.TimeZone)
	if err != nil {
		return period, err
	}
	return s.opts.Calendar.Events(ctx, userID(ctx), from, to, loc)
}

type occurrence struct {
	byID
	Key string `query:"key,omitempty"` // of one in a series
	zoned
	Following bool `query:"following,omitempty"`
}

// getEvent returns one occurrence of an event, or with following the series that
// would begin with it.
func (s *server) getEvent(ctx context.Context, in occurrence) (event calendar.EventDetails, err error) {
	loc, err := timeZone(in.TimeZone)
	if err != nil {
		return event, err
	}
	g, err := s.mayShared(ctx, access.Read, access.Event, in.ID)
	if err != nil {
		return event, err
	}
	alone := true
	if g.Shared {
		if _, alone, err = s.sharedEvent(ctx, g.Owner, in.ID); err != nil {
			return event, err
		}
	}
	load := s.opts.Calendar.Event
	if in.Following {
		load = s.opts.Calendar.Following
	}
	event, err = load(ctx, g.Owner, in.ID, in.Key, loc)
	if g.Shared {
		event = forOthers(event, alone)
	}
	return event, err
}

// maxEvent is the size of a request with an event. Its description is the
// largest part.
const maxEvent = 512 << 10

// writtenIn is the language of mail to the participants.
type writtenIn struct {
	Language string `query:"language,omitempty"` // English by default
}

type newEventIn struct {
	Body partial[calendar.NewEvent]
	zoned
	writtenIn
}

// changeOf is a change of the event with an id.
type changeOf[T any] struct {
	byID
	Body T
	zoned
	writtenIn
}

// changeEvent runs change for a user somewhere, and explains what it refuses.
func changeEvent[Answer any](where zoned, change func(loc *time.Location) (Answer, error)) (out Answer, err error) {
	loc, err := timeZone(where.TimeZone)
	if err == nil {
		out, err = change(loc)
	}
	var conflict *calendar.Conflict
	var misfit *ics.MisfitError
	var notify *calendar.NotifyRequired
	switch {
	case errors.As(err, &conflict) && conflict.Current != nil:
		err = &refusal{http.StatusConflict, eventRefusal{Error: phrase.EventConflict.Say(), Reason: refusedChanged, Current: conflict.Current}}
	case errors.As(err, &conflict):
		err = &refusal{http.StatusConflict, eventRefusal{Error: phrase.EventGone.Say(), Reason: refusedDeleted}}
	case errors.As(err, &notify):
		err = &refusal{http.StatusConflict, eventRefusal{Error: phrase.WantsNotices.Say(), Reason: refusedNotify, Notices: notify.Notices, OnlySilent: notify.OnlySilent}}
	case errors.As(err, &misfit):
		err = &refusal{http.StatusConflict, eventRefusal{Error: phrase.EventMisfits.Say(strconv.Itoa(misfit.Count)), Reason: refusedMisfits}}
	}
	return out, err
}

// eventRefusal is the answer with status 409 if the user has to decide.
type eventRefusal struct {
	Error  phrase.Text   `json:"error"`
	Reason refusalReason `json:"reason"`
	// Current is what the event looks like now, if it was changed.
	Current *calendar.EventDetails `json:"current"`
	// Notices are the messages that participants would get.
	Notices []ics.Notice `json:"notices,omitempty"`
	// OnlySilent means that nothing can be sent to them, because the account of the
	// organizer's address is read-only.
	OnlySilent bool `json:"onlySilent,omitempty"`
}

type refusalReason string

const (
	refusedChanged refusalReason = "changed" // somewhere else
	refusedDeleted refusalReason = "deleted" // somewhere else
	refusedMisfits refusalReason = "misfits" // see EventChange.DropMisfits
	refusedNotify  refusalReason = "notify"  // see EventChange.Notify
)

// createEvent stores an event. Status 409 can ask whether to tell the participants.
func (s *server) createEvent(ctx context.Context, in newEventIn) (calendar.Saved, error) {
	return changeEvent(in.zoned, func(loc *time.Location) (calendar.Saved, error) {
		req := in.Body.Given
		g, err := s.mayShared(ctx, access.Write, access.Calendar, req.CalendarID)
		if err == nil && g.Shared && req.Attendees != nil && len(*req.Attendees) > 0 {
			err = errOthersTakePart
		}
		if err == nil && g.Shared {
			req.SenderID = 0
		} else if err == nil {
			req.SenderID, err = s.orNone(ctx, access.Write, access.Sender, req.SenderID)
		}
		if err != nil {
			return calendar.Saved{}, err
		}
		saved, err := s.delivered(ctx, loc, in.Language)(s.opts.CalendarEditor.Create(ctx, g.Owner, req, loc))
		err = forDAVReader(g, err)
		if err == nil && g.Shared {
			saved.Event = forOthers(saved.Event, true)
			s.recordEvent(ctx, g, req.CalendarID, shares.Create)
		}
		return saved, err
	})
}

// updateEvent changes the fields that are given. Status 409 asks the user to decide,
// see EventRefusal.
func (s *server) updateEvent(ctx context.Context, in changeOf[partial[calendar.EventChange]]) (calendar.Saved, error) {
	return changeEvent(in.zoned, func(loc *time.Location) (calendar.Saved, error) {
		req := in.Body.Given
		current := func(e eventAccess) func() (calendar.EventDetails, error) {
			return func() (calendar.EventDetails, error) {
				key := ""
				if req.Only {
					key = req.Key
				}
				return s.opts.Calendar.Event(ctx, e.Owner, in.ID, key, loc)
			}
		}
		e, err := s.eventToChange(ctx, s.mayShared, in.ID, req.ETag)
		if err == nil && req.CalendarID != 0 {
			err = s.moveTo(ctx, e.Grant, access.Calendar, req.CalendarID)
		}
		if err == nil && e.Shared && req.Attendees != nil && len(*req.Attendees) > 0 {
			err = errOthersTakePart
		}
		if err == nil && e.Shared {
			req.SenderID = 0
		} else if err == nil {
			req.SenderID, err = s.orNone(ctx, access.Write, access.Sender, req.SenderID)
		}
		if err != nil {
			return calendar.Saved{}, s.checked(ctx, e, in.ID, current(e), err)
		}
		saved, err := s.delivered(ctx, loc, in.Language)(s.opts.CalendarEditor.Change(ctx, e.Owner, in.ID, req, loc))
		if err == nil && e.Shared {
			saved.Event = forOthers(saved.Event, true)
			s.recordEvent(ctx, e.Grant, e.collection, shares.Change)
		}
		return saved, s.checked(ctx, e, in.ID, current(e), forDAVReader(e.Grant, err))
	})
}

// delivered sends the letters of a change that is stored.
func (s *server) delivered(ctx context.Context, loc *time.Location, language string) func(calendar.Saved, error) (calendar.Saved, error) {
	return func(saved calendar.Saved, err error) (calendar.Saved, error) {
		if warning := s.sendLetters(ctx, saved.Letters, loc, language); warning != nil {
			saved.Warning = phrase.Join(saved.Warning, warning)
		}
		return saved, err
	}
}

type removedEvent struct {
	// Undo brings the event back for a short time. It is empty if that is not
	// possible.
	Undo string `json:"undo"`
	// Warning is there if participants could not be told.
	Warning phrase.Text `json:"warning,omitempty"`
}

func (s *server) deleteEvent(ctx context.Context, in changeOf[calendar.EventRemoval]) (removedEvent, error) {
	return changeEvent(in.zoned, func(loc *time.Location) (removedEvent, error) {
		e, err := s.eventToChange(ctx, s.mayShared, in.ID, in.Body.ETag)
		current := func() (calendar.EventDetails, error) {
			return s.opts.Calendar.Event(ctx, e.Owner, in.ID, "", loc)
		}
		if err != nil {
			return removedEvent{}, s.checked(ctx, e, in.ID, current, err)
		}
		undo, letters, err := s.opts.CalendarEditor.By(userID(ctx)).Delete(ctx, e.Owner, in.ID, in.Body, loc)
		if e.Shared {
			if err != nil {
				return removedEvent{}, s.checked(ctx, e, in.ID, current, forDAVReader(e.Grant, err))
			}
			s.recordEvent(ctx, e.Grant, e.collection, shares.Delete)
		}
		return removedEvent{undo, s.sendLetters(ctx, letters, loc, in.Language)}, err
	})
}

type undoIn struct {
	Body removedEvent
	zoned
}

func (s *server) undoDeleteEvent(ctx context.Context, in undoIn) (calendar.Saved, error) {
	return changeEvent(in.zoned, func(loc *time.Location) (calendar.Saved, error) {
		editor := s.opts.CalendarEditor.By(userID(ctx))
		g, collection, err := s.ownerOfDeleted(ctx, editor, access.Calendar, in.Body.Undo)
		if err != nil {
			return calendar.Saved{}, err
		}
		saved, err := editor.Undo(ctx, g.Owner, in.Body.Undo, loc)
		if g.Shared && err == nil {
			saved.Event = forOthers(saved.Event, true)
			s.recordEvent(ctx, g, collection, shares.Restore)
		}
		return saved, forDAVReader(g, err)
	})
}
