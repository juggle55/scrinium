package server

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/dav"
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
	s.getDAVAccount(w, r)
}

func (s *server) deleteDAVAccount(w http.ResponseWriter, r *http.Request) {
	if err := s.opts.Calendar.Delete(r.Context(), currentUser(r.Context()).ID); err != nil {
		calendarError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) listCalendars(w http.ResponseWriter, r *http.Request) {
	list, err := s.opts.Calendar.Calendars(r.Context(), currentUser(r.Context()).ID)
	if err != nil {
		calendarError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// refreshCalendars asks the server and returns the new list.
func (s *server) refreshCalendars(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), calendarTimeout)
	defer cancel()
	if err := s.opts.Calendar.Refresh(ctx, currentUser(ctx).ID); err != nil {
		calendarError(w, err)
		return
	}
	s.listCalendars(w, r)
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
	case errors.Is(err, calendar.ErrNotConfigured):
		writeError(w, http.StatusConflict, "The calendar is not set up. The administrator has to set SCRINIUM_DAV_URL.")
	case errors.Is(err, calendar.ErrNoLogin):
		writeError(w, http.StatusConflict, "Log in to the calendar server first.")
	case errors.Is(err, calendar.ErrPasswordNeeded), errors.Is(err, secrets.ErrNoKey):
		writeError(w, http.StatusConflict, "The stored password can't be read with the current key. Enter it again.")
	case errors.Is(err, calendar.ErrChanged):
		writeError(w, http.StatusConflict, "The login was changed meanwhile. Try again.")
	default:
		internalError(w, err)
	}
}
