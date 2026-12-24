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
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/phrase"
)

const calendarTimeout = 20 * time.Second

func (s *server) getDAVAccount(w http.ResponseWriter, r *http.Request) {
	a, err := s.opts.DAV.Account(r.Context(), userID(r.Context()))
	respond(w, http.StatusOK, a, err)
}

type davLoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// saveDAVAccount logs in first and stores nothing if that fails.
func (s *server) saveDAVAccount(w http.ResponseWriter, r *http.Request) {
	var req davLoginRequest
	if err := readJSON(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), calendarTimeout)
	defer cancel()
	if err := s.opts.DAV.Save(ctx, userID(r.Context()), req.Username, req.Password); err != nil {
		fail(w, err)
		return
	}
	s.opts.DAVSync.LoginChanged(userID(r.Context()))
	s.getDAVAccount(w, r)
}

func (s *server) deleteDAVAccount(w http.ResponseWriter, r *http.Request) {
	if err := s.opts.DAV.Delete(r.Context(), userID(r.Context())); err != nil {
		fail(w, err)
		return
	}
	s.opts.DAVSync.LoginRemoved(userID(r.Context()))
	w.WriteHeader(http.StatusNoContent)
}

// calendarsResponse has the calendars as they were loaded last.
type calendarsResponse struct {
	Calendars []calendar.Calendar `json:"calendars"`
	Status    *davstore.Status    `json:"status"` // null without a login
}

// listCalendars returns the calendars as they were loaded last.
func (s *server) listCalendars(w http.ResponseWriter, r *http.Request) {
	list, err := s.opts.Calendar.Calendars(r.Context(), userID(r.Context()))
	respond(w, http.StatusOK, calendarsResponse{list, s.opts.DAVSync.Status(userID(r.Context()), calendar.Kind)}, err)
}

// createCalendar adds a calendar on the server.
func (s *server) createCalendar(w http.ResponseWriter, r *http.Request) {
	var req calendar.NewCalendar
	err := readJSON(w, r, &req)
	if err == nil {
		_, err = s.opts.CalendarEditor.CreateCalendar(r.Context(), userID(r.Context()), req)
	}
	respond(w, http.StatusNoContent, nil, err)
}

// calendarChange leaves out what stays.
type calendarChange struct {
	Hidden *bool   `json:"hidden"`
	Name   *string `json:"name"`
	Color  *string `json:"color"` // #rrggbb
}

// updateCalendar hides a calendar or shows it again, and changes its name or
// colour on the server.
func (s *server) updateCalendar(w http.ResponseWriter, r *http.Request) {
	var req calendarChange
	if err := readJSON(w, r, &req); err != nil || req == (calendarChange{}) {
		fail(w, errBadRequest)
		return
	}
	g, err := s.may(r.Context(), access.Write, access.Calendar, pathID(r))
	if err != nil {
		fail(w, err)
		return
	}
	if req.Hidden != nil {
		if err := s.opts.Calendar.SetHidden(r.Context(), g.Owner, pathID(r), *req.Hidden); err != nil {
			fail(w, err)
			return
		}
		s.opts.Events.Publish(g.Owner, events.Event{Type: events.TypeCalendarStatus}) // other windows
		s.opts.Push.RemindersChanged(g.Owner)
	}
	if req.Name != nil || req.Color != nil {
		if err := s.opts.CalendarEditor.ChangeCalendar(r.Context(), g.Owner, pathID(r), req.Name, req.Color); err != nil {
			fail(w, err)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// calendarRemoval repeats the name, because this cannot be undone.
type calendarRemoval struct {
	Name string `json:"name"`
}

func (s *server) deleteCalendar(w http.ResponseWriter, r *http.Request) {
	var req calendarRemoval
	var g access.Grant
	err := readJSON(w, r, &req)
	if err == nil {
		g, err = s.may(r.Context(), access.Write, access.Calendar, pathID(r))
	}
	if err == nil {
		err = s.opts.CalendarEditor.DeleteCalendar(r.Context(), g.Owner, pathID(r), req.Name)
	}
	respond(w, http.StatusNoContent, nil, err)
}

// refreshCalendars starts a sync and does not wait for it.
func (s *server) refreshCalendars(w http.ResponseWriter, r *http.Request) {
	s.opts.DAVSync.Now(userID(r.Context()), calendar.Kind)
	w.WriteHeader(http.StatusNoContent)
}

// maxPeriod is a year with some days before and after.
const maxPeriod = 400 * 24 * time.Hour

func (s *server) listEvents(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	from, err1 := time.Parse(time.RFC3339, query.Get("from"))
	to, err2 := time.Parse(time.RFC3339, query.Get("to"))
	if err1 != nil || err2 != nil || !from.Before(to) || to.Sub(from) > maxPeriod {
		writeError(w, http.StatusBadRequest, phrase.Untranslated("from and to must be times like 2026-01-31T00:00:00Z, at most 400 days apart"))
		return
	}
	loc, err := timeZone(r.URL.Query().Get("timeZone"))
	if err != nil {
		fail(w, err)
		return
	}
	period, err := s.opts.Calendar.Events(r.Context(), userID(r.Context()), from, to, loc)
	respond(w, http.StatusOK, period, err)
}

// getEvent returns one occurrence of an event, or with following=1 the series
// that would begin with it.
func (s *server) getEvent(w http.ResponseWriter, r *http.Request) {
	loc, err := timeZone(r.URL.Query().Get("timeZone"))
	if err != nil {
		fail(w, err)
		return
	}
	g, err := s.may(r.Context(), access.Read, access.Event, pathID(r))
	if err != nil {
		fail(w, err)
		return
	}
	load := s.opts.Calendar.Event
	if r.URL.Query().Get("following") == "1" {
		load = s.opts.Calendar.Following
	}
	event, err := load(r.Context(), g.Owner, pathID(r), r.URL.Query().Get("key"), loc)
	respond(w, http.StatusOK, event, err)
}

// maxEvent is the size of a request with an event. Its description is the
// largest part.
const maxEvent = 512 << 10

// changeEvent reads a request, runs change for a user somewhere, and explains
// what it refuses.
func changeEvent[Request, Answer any](w http.ResponseWriter, r *http.Request, status int, change func(req Request, loc *time.Location) (Answer, error)) {
	var req Request
	var out Answer
	err := readLargeJSON(w, r, &req, maxEvent)
	if err == nil {
		var loc *time.Location
		if loc, err = timeZone(r.URL.Query().Get("timeZone")); err == nil {
			out, err = change(req, loc)
		}
	}
	var conflict *calendar.Conflict
	var misfit *ics.MisfitError
	var notify *calendar.NotifyRequired
	switch {
	case errors.As(err, &conflict) && conflict.Current != nil:
		writeJSON(w, http.StatusConflict, eventRefusal{Error: phrase.EventConflict.Say(), Reason: refusedChanged, Current: conflict.Current})
	case errors.As(err, &conflict):
		writeJSON(w, http.StatusConflict, eventRefusal{Error: phrase.EventGone.Say(), Reason: refusedDeleted})
	case errors.As(err, &notify):
		writeJSON(w, http.StatusConflict, eventRefusal{Error: phrase.WantsNotices.Say(), Reason: refusedNotify, Notices: notify.Notices})
	case errors.As(err, &misfit):
		writeJSON(w, http.StatusConflict, eventRefusal{Error: phrase.EventMisfits.Say(strconv.Itoa(misfit.Count)), Reason: refusedMisfits})
	default:
		respond(w, status, out, err)
	}
}

// eventRefusal is the answer with status 409 if the user has to decide.
type eventRefusal struct {
	Error  phrase.Text   `json:"error"`
	Reason refusalReason `json:"reason"`
	// Current is what the event looks like now, if it was changed.
	Current *calendar.EventDetails `json:"current"`
	// Notices are the messages that participants would get.
	Notices []ics.Notice `json:"notices,omitempty"`
}

type refusalReason string

const (
	refusedChanged refusalReason = "changed" // somewhere else
	refusedDeleted refusalReason = "deleted" // somewhere else
	refusedMisfits refusalReason = "misfits" // see EventChange.DropMisfits
	refusedNotify  refusalReason = "notify"  // see EventChange.Notify
)

func (s *server) createEvent(w http.ResponseWriter, r *http.Request) {
	changeEvent(w, r, http.StatusCreated, func(req calendar.NewEvent, loc *time.Location) (calendar.Saved, error) {
		g, err := s.may(r.Context(), access.Write, access.Calendar, req.CalendarID)
		if err == nil {
			req.SenderID, err = s.orNone(r.Context(), access.Write, access.Sender, req.SenderID)
		}
		if err != nil {
			return calendar.Saved{}, err
		}
		return s.delivered(r, loc)(s.opts.CalendarEditor.Create(r.Context(), g.Owner, req, loc))
	})
}

// eventToChange asks about the event in the path. One that is not there counts as
// deleted meanwhile, so that the user can create it again.
func (s *server) eventToChange(r *http.Request) (owner int64, err error) {
	g, err := s.may(r.Context(), access.Write, access.Event, pathID(r))
	if errors.Is(err, davstore.ErrNotFound) {
		err = &calendar.Conflict{}
	}
	return g.Owner, err
}

func (s *server) updateEvent(w http.ResponseWriter, r *http.Request) {
	changeEvent(w, r, http.StatusOK, func(req calendar.EventChange, loc *time.Location) (calendar.Saved, error) {
		owner, err := s.eventToChange(r)
		if err == nil && req.CalendarID != 0 {
			_, err = s.may(r.Context(), access.Write, access.Calendar, req.CalendarID)
		}
		if err == nil {
			req.SenderID, err = s.orNone(r.Context(), access.Write, access.Sender, req.SenderID)
		}
		if err != nil {
			return calendar.Saved{}, err
		}
		return s.delivered(r, loc)(s.opts.CalendarEditor.Change(r.Context(), owner, pathID(r), req, loc))
	})
}

// delivered sends the letters of a change that is stored.
func (s *server) delivered(r *http.Request, loc *time.Location) func(calendar.Saved, error) (calendar.Saved, error) {
	return func(saved calendar.Saved, err error) (calendar.Saved, error) {
		if warning := s.sendLetters(r, saved.Letters, loc); warning != nil {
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

func (s *server) deleteEvent(w http.ResponseWriter, r *http.Request) {
	changeEvent(w, r, http.StatusOK, func(req calendar.EventRemoval, loc *time.Location) (removedEvent, error) {
		owner, err := s.eventToChange(r)
		if err != nil {
			return removedEvent{}, err
		}
		undo, letters, err := s.opts.CalendarEditor.Delete(r.Context(), owner, pathID(r), req, loc)
		return removedEvent{undo, s.sendLetters(r, letters, loc)}, err
	})
}

func (s *server) undoDeleteEvent(w http.ResponseWriter, r *http.Request) {
	changeEvent(w, r, http.StatusOK, func(req removedEvent, loc *time.Location) (calendar.Saved, error) {
		return s.opts.CalendarEditor.Undo(r.Context(), userID(r.Context()), req.Undo, loc)
	})
}
