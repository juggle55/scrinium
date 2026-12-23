package server

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/secrets"
)

const calendarTimeout = 20 * time.Second

func (s *server) getDAVAccount(w http.ResponseWriter, r *http.Request) {
	a, err := s.opts.Calendar.Account(r.Context(), currentUser(r.Context()).ID)
	if err != nil {
		calendarError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

// saveDAVAccount logs in first and stores nothing if that fails.
func (s *server) saveDAVAccount(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := readJSON(w, r, &req); err != nil {
		calendarError(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), calendarTimeout)
	defer cancel()
	if err := s.opts.Calendar.Save(ctx, currentUser(ctx).ID, req.Username, req.Password); err != nil {
		calendarError(w, err)
		return
	}
	s.opts.CalendarSync.LoginChanged(currentUser(ctx).ID)
	s.getDAVAccount(w, r)
}

func (s *server) deleteDAVAccount(w http.ResponseWriter, r *http.Request) {
	if err := s.opts.Calendar.Delete(r.Context(), currentUser(r.Context()).ID); err != nil {
		calendarError(w, err)
		return
	}
	s.opts.CalendarSync.LoginRemoved(currentUser(r.Context()).ID)
	w.WriteHeader(http.StatusNoContent)
}

type calendarsResponse struct {
	Calendars []calendar.Calendar `json:"calendars"`
	Status    *calendar.Status    `json:"status"` // null without a login
}

// listCalendars returns the calendars as they were loaded last.
func (s *server) listCalendars(w http.ResponseWriter, r *http.Request) {
	userID := currentUser(r.Context()).ID
	list, err := s.opts.Calendar.Calendars(r.Context(), userID)
	if err != nil {
		calendarError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, calendarsResponse{list, s.opts.CalendarSync.Status(userID)})
}

// updateCalendar hides a calendar or shows it again.
func (s *server) updateCalendar(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Hidden *bool `json:"hidden"`
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		calendarError(w, calendar.ErrNoCalendar)
		return
	}
	if err := readJSON(w, r, &req); err != nil || req.Hidden == nil {
		calendarError(w, errBadRequest)
		return
	}
	userID := currentUser(r.Context()).ID
	if err := s.opts.Calendar.SetHidden(r.Context(), userID, id, *req.Hidden); err != nil {
		calendarError(w, err)
		return
	}
	s.opts.Events.Publish(userID, events.Event{Type: events.TypeCalendarStatus}) // other windows
	w.WriteHeader(http.StatusNoContent)
}

// refreshCalendars starts a sync and does not wait for it.
func (s *server) refreshCalendars(w http.ResponseWriter, r *http.Request) {
	s.opts.CalendarSync.Now(currentUser(r.Context()).ID)
	w.WriteHeader(http.StatusNoContent)
}

// maxPeriod is a year with some days before and after.
const maxPeriod = 400 * 24 * time.Hour

func (s *server) listEvents(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	from, err1 := time.Parse(time.RFC3339, query.Get("from"))
	to, err2 := time.Parse(time.RFC3339, query.Get("to"))
	if err1 != nil || err2 != nil || !from.Before(to) || to.Sub(from) > maxPeriod {
		writeError(w, http.StatusBadRequest, "from and to must be times like 2026-01-31T00:00:00Z, at most 400 days apart")
		return
	}
	loc, ok := timeZone(w, r)
	if !ok {
		return
	}
	period, err := s.opts.Calendar.Events(r.Context(), currentUser(r.Context()).ID, from, to, loc)
	if err != nil {
		calendarError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, period)
}

// getEvent returns one occurrence of an event, see calendar.Store.Event.
func (s *server) getEvent(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		calendarError(w, calendar.ErrNotFound)
		return
	}
	loc, ok := timeZone(w, r)
	if !ok {
		return
	}
	event, err := s.opts.Calendar.Event(r.Context(), currentUser(r.Context()).ID, id, r.URL.Query().Get("key"), loc)
	if err != nil {
		calendarError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, event)
}

// timeZone reads where the user is. Without it, whole days and local times
// would be wrong, so it has no default.
func timeZone(w http.ResponseWriter, r *http.Request) (*time.Location, bool) {
	name := r.URL.Query().Get("timeZone")
	loc, err := time.LoadLocation(name)
	if name == "" || name == "Local" || err != nil {
		writeError(w, http.StatusBadRequest, "timeZone must be a name like Europe/Berlin")
		return nil, false
	}
	return loc, true
}

func calendarError(w http.ResponseWriter, err error) {
	var invalid *calendar.InvalidError
	var failed *dav.Error
	switch {
	case errors.As(err, &invalid):
		writeError(w, http.StatusBadRequest, invalid.Reason)
	case errors.Is(err, errBadRequest):
		writeError(w, http.StatusBadRequest, "invalid request")
	case errors.As(err, &failed):
		writeError(w, http.StatusConflict, failed.Message)
	case errors.Is(err, calendar.ErrNotFound):
		writeError(w, http.StatusNotFound, "This event does not exist anymore.")
	case errors.Is(err, calendar.ErrNoCalendar):
		writeError(w, http.StatusNotFound, "This calendar does not exist anymore.")
	case errors.Is(err, calendar.ErrNotConfigured):
		writeError(w, http.StatusConflict, "The calendar is not set up. The administrator has to set SCRINIUM_DAV_URL.")
	case errors.Is(err, secrets.ErrNoKey):
		writeError(w, http.StatusConflict, "Scrinium has no secret key, so it cannot store passwords. Set SCRINIUM_SECRET_KEY_FILE, see the README.")
	default:
		internalError(w, err)
	}
}
