package server

import (
	"context"
	"net/http"
	"time"

	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/phrase"
)

const calendarTimeout = 20 * time.Second

func (s *server) getDAVAccount(w http.ResponseWriter, r *http.Request) {
	a, err := s.opts.Calendar.Account(r.Context(), userID(r))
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
	if err := s.opts.Calendar.Save(ctx, userID(r), req.Username, req.Password); err != nil {
		fail(w, err)
		return
	}
	s.opts.CalendarSync.LoginChanged(userID(r))
	s.getDAVAccount(w, r)
}

func (s *server) deleteDAVAccount(w http.ResponseWriter, r *http.Request) {
	if err := s.opts.Calendar.Delete(r.Context(), userID(r)); err != nil {
		fail(w, err)
		return
	}
	s.opts.CalendarSync.LoginRemoved(userID(r))
	w.WriteHeader(http.StatusNoContent)
}

// calendarsResponse has the calendars as they were loaded last.
type calendarsResponse struct {
	Calendars []calendar.Calendar `json:"calendars"`
	Status    *calendar.Status    `json:"status"` // null without a login
}

// listCalendars returns the calendars as they were loaded last.
func (s *server) listCalendars(w http.ResponseWriter, r *http.Request) {
	list, err := s.opts.Calendar.Calendars(r.Context(), userID(r))
	respond(w, http.StatusOK, calendarsResponse{list, s.opts.CalendarSync.Status(userID(r))}, err)
}

type calendarChange struct {
	Hidden *bool `json:"hidden"`
}

// updateCalendar hides a calendar or shows it again.
func (s *server) updateCalendar(w http.ResponseWriter, r *http.Request) {
	var req calendarChange
	if err := readJSON(w, r, &req); err != nil || req.Hidden == nil {
		fail(w, errBadRequest)
		return
	}
	if err := s.opts.Calendar.SetHidden(r.Context(), userID(r), pathID(r), *req.Hidden); err != nil {
		fail(w, err)
		return
	}
	s.opts.Events.Publish(userID(r), events.Event{Type: events.TypeCalendarStatus}) // other windows
	w.WriteHeader(http.StatusNoContent)
}

// refreshCalendars starts a sync and does not wait for it.
func (s *server) refreshCalendars(w http.ResponseWriter, r *http.Request) {
	s.opts.CalendarSync.Now(userID(r))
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
	period, err := s.opts.Calendar.Events(r.Context(), userID(r), from, to, loc)
	respond(w, http.StatusOK, period, err)
}

// getEvent returns one occurrence of an event, see calendar.Store.Event.
func (s *server) getEvent(w http.ResponseWriter, r *http.Request) {
	loc, err := timeZone(r.URL.Query().Get("timeZone"))
	if err != nil {
		fail(w, err)
		return
	}
	event, err := s.opts.Calendar.Event(r.Context(), userID(r), pathID(r), r.URL.Query().Get("key"), loc)
	respond(w, http.StatusOK, event, err)
}
