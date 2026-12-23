package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/mail/cache"
)

const (
	defaultPageSize = 50
	maxPageSize     = 200
	// heartbeat keeps proxies from closing a quiet event stream.
	heartbeat = 25 * time.Second
)

func (s *server) listMailboxes(w http.ResponseWriter, r *http.Request) {
	list, err := s.opts.Mail.Mailboxes(r.Context(), currentUser(r.Context()).ID)
	if err != nil {
		internalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *server) listMessages(w http.ResponseWriter, r *http.Request) {
	mailboxID, err := strconv.ParseInt(r.URL.Query().Get("mailbox"), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "mailbox must be a number")
		return
	}
	limit, err := pageSize(r)
	if err != nil {
		writePage(w, cache.Page{}, err)
		return
	}
	page, err := s.opts.Mail.Messages(r.Context(), currentUser(r.Context()).ID, mailboxID, r.URL.Query().Get("before"), limit)
	writePage(w, page, err)
}

func (s *server) unifiedInbox(w http.ResponseWriter, r *http.Request) {
	limit, err := pageSize(r)
	if err != nil {
		writePage(w, cache.Page{}, err)
		return
	}
	page, err := s.opts.Mail.UnifiedInbox(r.Context(), currentUser(r.Context()).ID, r.URL.Query().Get("before"), limit)
	writePage(w, page, err)
}

func pageSize(r *http.Request) (int, error) {
	text := r.URL.Query().Get("limit")
	if text == "" {
		return defaultPageSize, nil
	}
	n, err := strconv.Atoi(text)
	if err != nil || n < 1 {
		return 0, errBadRequest
	}
	return min(n, maxPageSize), nil
}

func writePage(w http.ResponseWriter, page cache.Page, err error) {
	switch {
	case errors.Is(err, cache.ErrNotFound):
		writeError(w, http.StatusNotFound, "This folder does not exist.")
	case errors.Is(err, cache.ErrBadCursor), errors.Is(err, errBadRequest):
		writeError(w, http.StatusBadRequest, "invalid request")
	case err != nil:
		internalError(w, err)
	default:
		writeJSON(w, http.StatusOK, page)
	}
}

func (s *server) accountStatus(w http.ResponseWriter, r *http.Request) {
	id, err := accountID(r)
	if err == nil { // checks that the account belongs to the user
		_, err = s.opts.Accounts.Get(r.Context(), currentUser(r.Context()).ID, id)
	}
	if err != nil {
		accountError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.opts.Sync.Status(id))
}

// events streams changes to the browser as server-sent events. Whatever
// happened before the stream opened is not repeated, so the browser reloads
// its data on every (re)connect.
func (s *server) events(w http.ResponseWriter, r *http.Request) {
	ch, cancel := s.opts.Events.Subscribe(currentUser(r.Context()).ID)
	defer cancel()

	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no") // nginx would hold events back
	stream := http.NewResponseController(w)
	send := func(format string, args ...any) bool {
		if _, err := fmt.Fprintf(w, format, args...); err != nil {
			return false
		}
		return stream.Flush() == nil
	}
	if !send(": connected\n\n") {
		return
	}

	ticker := time.NewTicker(heartbeat)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case e, open := <-ch:
			if !open {
				return
			}
			data, err := json.Marshal(e.Data)
			if err != nil {
				internalError(w, err)
				return
			}
			if !send("event: %s\ndata: %s\n\n", e.Type, data) {
				return
			}
		case <-ticker.C:
			if !s.sessionValid(r) || !send(": still here\n\n") {
				return
			}
		}
	}
}

// sessionValid tells whether a long-lived request may go on, since its user
// may have logged out meanwhile.
func (s *server) sessionValid(r *http.Request) bool {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return false
	}
	_, _, err = s.opts.Auth.Authenticate(r.Context(), cookie.Value)
	return !errors.Is(err, auth.ErrNoSession)
}
