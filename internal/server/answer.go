package server

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/mail/send"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
	"github.com/juggle55/scrinium/internal/secrets"
)

// --- reading requests ----------------------------------------------------------

var errBadRequest = errors.New("invalid request")

// readJSON decodes a request body of limited size that holds one JSON value.
func readJSON(w http.ResponseWriter, r *http.Request, v any) error {
	return readLargeJSON(w, r, v, 16<<10)
}

func readLargeJSON(w http.ResponseWriter, r *http.Request, v any, limit int64) error {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	if d.Decode(v) != nil {
		return errBadRequest
	}
	if _, err := d.Token(); err != io.EOF {
		return errBadRequest
	}
	return nil
}

// pathID returns the id in the path, or 0, which belongs to nothing.
func pathID(r *http.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id
}

// timeZone finds out where the user is. Without it, whole days and local times
// would be wrong, so it has no default.
func timeZone(name string) (*time.Location, error) {
	loc, err := time.LoadLocation(name)
	if name == "" || name == "Local" || err != nil {
		return nil, invalid.New("timeZone must be a name like Europe/Berlin")
	}
	return loc, nil
}

// --- answers -------------------------------------------------------------------

// respond sends v, or explains err.
func respond(w http.ResponseWriter, status int, v any, err error) {
	switch {
	case err != nil:
		fail(w, err)
	case status == http.StatusNoContent:
		w.WriteHeader(status)
	default:
		writeJSON(w, status, v)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Warn("write json", "err", err)
	}
}

// errorResponse is the answer to a request that failed.
type errorResponse struct {
	Error string `json:"error"`
	// RetryAfterSeconds is how long to wait after too many attempts.
	RetryAfterSeconds int `json:"retryAfterSeconds,omitempty"`
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Error: message})
}

// fail explains an error to the user. What explain does not know is a problem
// of Scrinium, so it goes to the log.
func fail(w http.ResponseWriter, err error) {
	if status, text := explain(err); status != 0 {
		writeError(w, status, text)
		return
	}
	slog.Error("request failed", "err", err)
	writeError(w, http.StatusInternalServerError, "internal error")
}

// explain returns how to answer if a request ends with err, or 0 for errors
// that nobody expects. Add new errors for the user here.
func explain(err error) (status int, text string) {
	var wrong *invalid.Error
	var mailServer *connect.Error
	var davServer *dav.Error
	switch {
	case errors.As(err, &wrong):
		return http.StatusBadRequest, wrong.Reason
	case errors.Is(err, errBadRequest), errors.Is(err, cache.ErrBadCursor):
		return http.StatusBadRequest, "invalid request"
	case errors.Is(err, secrets.ErrNoKey):
		return http.StatusConflict, "Scrinium has no secret key, so it cannot store or read passwords. Set SCRINIUM_SECRET_KEY_FILE, see the README."

	case errors.Is(err, accounts.ErrNotFound):
		return http.StatusNotFound, "This account does not exist."
	case errors.Is(err, accounts.ErrPasswordNeeded):
		return http.StatusBadRequest, "Enter the password again. It is needed when the server, encryption or user name changes, or when the stored one cannot be read."
	case errors.Is(err, accounts.ErrUnsent):
		return http.StatusConflict, "This account still has messages in the outbox. Send or discard them first."
	case accounts.Explain(err) != "":
		return http.StatusConflict, accounts.Explain(err)

	case errors.Is(err, cache.ErrNoFolder):
		return http.StatusNotFound, "This folder does not exist any more."
	case errors.Is(err, cache.ErrNotFound):
		return http.StatusNotFound, "This message does not exist."
	case errors.Is(err, mailsync.ErrGone):
		return http.StatusNotFound, "This message is no longer on the server. It may have been moved or deleted."
	case errors.Is(err, mailsync.ErrTooLarge):
		return http.StatusRequestEntityTooLarge, "This message is larger than 50 MB, which is more than Scrinium can open."
	case errors.As(err, &mailServer):
		return http.StatusBadGateway, mailServer.Message

	case errors.Is(err, send.ErrNotFound):
		return http.StatusNotFound, "This message does not exist any more. It may have been sent or discarded."
	case errors.Is(err, send.ErrBusy):
		return http.StatusConflict, "This message is being sent right now."
	case errors.Is(err, send.ErrTooLarge):
		return http.StatusRequestEntityTooLarge, "The attachments of this message are too large."

	case errors.Is(err, calendar.ErrNotFound):
		return http.StatusNotFound, "This event does not exist anymore."
	case errors.Is(err, calendar.ErrNoCalendar):
		return http.StatusNotFound, "This calendar does not exist anymore."
	case errors.Is(err, calendar.ErrNotConfigured):
		return http.StatusConflict, "The calendar is not set up. The administrator has to set SCRINIUM_DAV_URL."
	case errors.As(err, &davServer):
		return http.StatusConflict, davServer.Message
	}
	return 0, ""
}

// --- streams -------------------------------------------------------------------

// heartbeat keeps proxies from closing a quiet stream.
const heartbeat = 25 * time.Second

// stream answers with first, and then with what comes out of ch, as it comes.
// quiet is sent now and then. It returns true when ch is closed, and false if
// the browser has gone or the user has logged out.
func stream[T any](s *server, w http.ResponseWriter, r *http.Request, contentType string, first func() error, ch <-chan T, write func(T) error, quiet func() error) bool {
	h := w.Header()
	h.Set("Content-Type", contentType)
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no") // nginx would hold it back
	conn := http.NewResponseController(w)
	sent := func(err error) bool { return err == nil && conn.Flush() == nil }

	if !sent(first()) {
		return false
	}
	ticker := time.NewTicker(heartbeat)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return false
		case v, open := <-ch:
			if !open {
				return true
			}
			if !sent(write(v)) {
				return false
			}
		case <-ticker.C:
			if !s.sessionValid(r) || !sent(quiet()) {
				return false
			}
		}
	}
}
