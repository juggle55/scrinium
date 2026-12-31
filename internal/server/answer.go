package server

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/calendar/feeds"
	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/mail/pgp"
	"github.com/juggle55/scrinium/internal/mail/send"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
	"github.com/juggle55/scrinium/internal/mail/tags"
	"github.com/juggle55/scrinium/internal/mail/templates"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/push"
	"github.com/juggle55/scrinium/internal/secrets"
	"github.com/juggle55/scrinium/internal/shares"
	"github.com/juggle55/scrinium/internal/webauthn"
)

// --- reading requests ----------------------------------------------------------

var errBadRequest = errors.New("invalid request")

// readJSON decodes a request body of limited size that holds one JSON value.
func readJSON(w http.ResponseWriter, r *http.Request, v any, limit int64) error {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	if d.Decode(v) != nil {
		return errBadRequest
	}
	if _, err := d.Token(); err != io.EOF {
		return errBadRequest
	}
	return nil
}

// timeZone finds out where the user is. Without it, whole days and local times
// would be wrong, so it has no default.
func timeZone(name string) (*time.Location, error) {
	loc, err := time.LoadLocation(name)
	if name == "" || name == "Local" || err != nil {
		return nil, invalid.New(phrase.Untranslated("timeZone must be a name like Europe/Berlin"))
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
	Error phrase.Text `json:"error"`
	// RetryAfterSeconds is how long to wait after too many attempts.
	RetryAfterSeconds int `json:"retryAfterSeconds,omitempty"`
}

func writeError(w http.ResponseWriter, status int, message phrase.Text) {
	writeJSON(w, status, errorResponse{Error: message})
}

// refusal is an error that has its answer with it, for what depends on the route.
type refusal struct {
	status int
	body   any
}

func (e *refusal) Error() string { return http.StatusText(e.status) }

// refuse returns an error that explain need not know.
func refuse(status int, text phrase.Text) error {
	return &refusal{status, errorResponse{Error: text}}
}

// fail explains an error to the user. What explain does not know is a problem
// of Scrinium, so it goes to the log.
func fail(w http.ResponseWriter, err error) {
	var refused *refusal
	if errors.As(err, &refused) {
		writeJSON(w, refused.status, refused.body)
		return
	}
	var limited *auth.RateLimitedError
	if errors.As(err, &limited) {
		seconds := int(math.Ceil(limited.RetryAfter.Seconds()))
		w.Header().Set("Retry-After", strconv.Itoa(seconds))
		writeJSON(w, http.StatusTooManyRequests, errorResponse{Error: phrase.TooManyAttempts.Say(), RetryAfterSeconds: seconds})
		return
	}
	if status, text := explain(err); status != 0 {
		writeError(w, status, text)
		return
	}
	slog.Error("request failed", "err", err)
	writeError(w, http.StatusInternalServerError, phrase.InternalError.Say())
}

// explain returns how to answer if a request ends with err, or 0 for errors
// that nobody expects. Add new errors for the user here.
func explain(err error) (status int, text phrase.Text) {
	var wrong *invalid.Error
	var mailServer *connect.Error
	var davServer *dav.Error
	var notTested *push.TestError
	var elsewhere *otherAddress
	var feed *feeds.Error
	var changed *pgp.Changed
	switch {
	case db.IsFull(err):
		slog.Error("the disk is full", "err", err)
		return http.StatusInsufficientStorage, phrase.DiskFull.Say()
	case errors.As(err, &feed):
		return http.StatusBadGateway, feed.Reason
	case errors.As(err, &wrong):
		return http.StatusBadRequest, wrong.Reason
	case errors.Is(err, errBadRequest), errors.Is(err, cache.ErrBadCursor), errors.Is(err, cache.ErrNoView):
		return http.StatusBadRequest, phrase.BadRequest.Say()
	case errors.As(err, &notTested):
		return http.StatusBadGateway, notTested.Reason
	case errors.Is(err, push.ErrNoDevice):
		return http.StatusNotFound, phrase.PushNoDevice.Say()
	case errors.Is(err, auth.ErrNoSession): // it has just ended
		return http.StatusUnauthorized, phrase.NotLoggedIn.Say()
	case errors.Is(err, auth.ErrNoLogin):
		return http.StatusNotFound, phrase.NoSuchLogin.Say()
	case errors.Is(err, auth.ErrNoPasskey):
		return http.StatusNotFound, phrase.NoSuchPasskey.Say()
	// Not 401: the session is all right.
	case errors.Is(err, auth.ErrConfirm):
		return http.StatusForbidden, phrase.ConfirmFirst.Say()
	case errors.Is(err, auth.ErrPasskey):
		return http.StatusBadRequest, phrase.WrongPasskey.Say()
	case errors.Is(err, auth.ErrInvalidLogin):
		return http.StatusBadRequest, phrase.WrongPassword.Say()
	case errors.Is(err, auth.ErrWrongCode):
		return http.StatusBadRequest, phrase.WrongCode.Say()
	case errors.Is(err, auth.ErrCodeNeeded):
		return http.StatusBadRequest, phrase.CodeNeeded.Say()
	case errors.Is(err, auth.ErrLoginOver):
		return http.StatusNotFound, phrase.LoginOver.Say()
	case errors.Is(err, auth.ErrSetupOver):
		return http.StatusNotFound, phrase.FactorSetupOver.Say()
	case errors.Is(err, auth.ErrNoFactor):
		return http.StatusNotFound, phrase.NoSecondFactor.Say()
	case errors.Is(err, auth.ErrFactorKey):
		return http.StatusConflict, phrase.FactorKey.Say()
	// Only for those who have proven who they are.
	case errors.Is(err, auth.ErrLocked):
		return http.StatusForbidden, phrase.UserLocked.Say()
	case errors.Is(err, auth.ErrInvitation):
		return http.StatusNotFound, phrase.InviteOver.Say()
	case errors.Is(err, auth.ErrNoAddress):
		return http.StatusConflict, phrase.InvitationsNeedAddress.Say()
	case errors.Is(err, auth.ErrUserExists):
		return http.StatusConflict, phrase.UserExists.Say()
	case errors.Is(err, auth.ErrUserNotFound):
		return http.StatusNotFound, phrase.NoSuchUser.Say()
	case errors.Is(err, auth.ErrLastAdmin):
		return http.StatusConflict, phrase.LastAdministrator.Say()
	case errors.Is(err, webauthn.ErrIPAddress):
		return http.StatusConflict, phrase.PasskeyNoIP.Say()
	case errors.Is(err, webauthn.ErrInsecure):
		return http.StatusConflict, phrase.PasskeyInsecure.Say()
	case errors.As(err, &elsewhere):
		return http.StatusConflict, phrase.PasskeyAddress.Say(elsewhere.address)

	case errors.Is(err, secrets.ErrNoKey):
		return http.StatusConflict, phrase.NoKey.Say()

	case errors.Is(err, access.ErrReadOnly):
		return http.StatusForbidden, phrase.OnlyReading.Say()
	case errors.Is(err, templates.ErrNotFound):
		return http.StatusNotFound, phrase.NoTemplate.Say()
	case errors.Is(err, shares.ErrNoTarget), errors.Is(err, shares.ErrNoShare):
		return http.StatusNotFound, phrase.NoShare.Say()
	case errors.Is(err, shares.ErrNoGrantee):
		return http.StatusNotFound, phrase.NoSuchUser.Say()
	case errors.Is(err, shares.ErrOnlyToRead):
		return http.StatusForbidden, phrase.OnlySharedToRead.Say()
	case errors.Is(err, errOthersTakePart):
		return http.StatusForbidden, phrase.OthersTakePart.Say()
	case errors.Is(err, errOnlyOwner):
		return http.StatusForbidden, phrase.OnlyOwner.Say()
	case errors.Is(err, accounts.ErrReadOnly):
		return http.StatusForbidden, phrase.AccountReadOnly.Say()
	case errors.As(err, &changed):
		end := func(fingerprint string) string { return fingerprint[max(0, len(fingerprint)-8):] }
		return http.StatusConflict, phrase.KeyChanged.Say(changed.Address, end(changed.Before), end(changed.Now))
	case errors.Is(err, pgp.ErrNotFound):
		return http.StatusNotFound, phrase.NoSuchKey.Say()
	// Not 401: the session is all right.
	case errors.Is(err, pgp.ErrLocked):
		return http.StatusForbidden, phrase.UnlockFirst.Say()
	case errors.Is(err, pgp.ErrPassphrase):
		return http.StatusBadRequest, phrase.WrongPassphrase.Say()
	case errors.Is(err, pgp.ErrNoOwnKey):
		return http.StatusBadRequest, phrase.NoOwnKey.Say()
	case errors.Is(err, pgp.ErrNoKeyFound):
		return http.StatusBadRequest, phrase.NoKeyInFile.Say()
	case errors.Is(err, pgp.ErrUnusable):
		return http.StatusBadRequest, phrase.KeyUnusable.Say()
	case errors.Is(err, pgp.ErrKnown):
		return http.StatusConflict, phrase.KeyThere.Say()
	case errors.Is(err, pgp.ErrNotPublished):
		return http.StatusNotFound, phrase.KeyNotPublished.Say()
	case errors.Is(err, tags.ErrNotFound):
		return http.StatusNotFound, phrase.NoTag.Say()
	case errors.Is(err, accounts.ErrNoPicture):
		return http.StatusNotFound, phrase.NoPicture.Say()
	case errors.Is(err, accounts.ErrNotFound):
		return http.StatusNotFound, phrase.NoAccount.Say()
	case errors.Is(err, accounts.ErrNoSender):
		return http.StatusNotFound, phrase.NoSuchSender.Say()
	case errors.Is(err, accounts.ErrPasswordNeeded):
		return http.StatusBadRequest, phrase.PasswordNeeded.Say()
	case errors.Is(err, accounts.ErrUnsent):
		return http.StatusConflict, phrase.Unsent.Say()
	case accounts.Explain(err) != nil:
		return http.StatusConflict, accounts.Explain(err)

	case errors.Is(err, cache.ErrNoFolder):
		return http.StatusNotFound, phrase.NoFolder.Say()
	case errors.Is(err, cache.ErrNotFound):
		return http.StatusNotFound, phrase.NoMessage.Say()
	case errors.Is(err, mailsync.ErrOwnerHasToConnect):
		return http.StatusBadGateway, phrase.OwnerHasToConnect.Say()
	case errors.Is(err, davstore.ErrOwnerHasToConnect):
		return http.StatusBadGateway, phrase.OwnerHasToConnectDAV.Say()
	case errors.Is(err, davstore.ErrServerFailed):
		return http.StatusBadGateway, phrase.OwnersServerFailed.Say()
	case errors.Is(err, mailsync.ErrGone):
		return http.StatusNotFound, phrase.GoneMaybeMoved.Say()
	case errors.Is(err, mailsync.ErrTooLarge):
		return http.StatusRequestEntityTooLarge, phrase.MessageTooLarge.Say()
	case errors.As(err, &mailServer):
		return http.StatusBadGateway, mailServer.Message

	case errors.Is(err, send.ErrNotFound):
		return http.StatusNotFound, phrase.NoDraft.Say()
	case errors.Is(err, send.ErrBusy):
		return http.StatusConflict, phrase.BeingSent.Say()
	case errors.Is(err, send.ErrTooLarge):
		return http.StatusRequestEntityTooLarge, phrase.AttachmentsTooBig.Say()

	case errors.Is(err, send.ErrWaiting):
		return http.StatusConflict, phrase.DraftWaiting.Say()
	case errors.Is(err, mime.ErrNotWhole):
		return http.StatusConflict, phrase.DraftNotWhole.Say()

	case errors.Is(err, davstore.ErrNotFound):
		return http.StatusNotFound, phrase.NoEvent.Say()
	case errors.Is(err, davstore.ErrNoCollection):
		return http.StatusNotFound, phrase.NoCalendar.Say()
	case errors.Is(err, davstore.ErrReadOnly):
		return http.StatusForbidden, phrase.CalendarReadOnly.Say()
	case errors.Is(err, davstore.ErrWrongUse):
		return http.StatusConflict, phrase.CalendarWrongUse.Say()
	case errors.Is(err, davstore.ErrNoLogin), errors.Is(err, davstore.ErrChanged):
		return http.StatusConflict, phrase.EnterCalendarLogin.Say()
	case errors.Is(err, davstore.ErrOtherAccount):
		return http.StatusConflict, phrase.OnlyWithinAccount.Say()
	case errors.Is(err, davstore.ErrPasswordNeeded):
		return http.StatusConflict, phrase.CalendarPasswordUnreadable.Say()
	case errors.Is(err, davstore.ErrNoVersions):
		return http.StatusConflict, phrase.EventNoVersions.Say()
	case errors.Is(err, davstore.ErrUnclear):
		return http.StatusBadGateway, phrase.EventUnclear.Say()
	case errors.Is(err, davstore.ErrCollectionUnclear):
		return http.StatusBadGateway, phrase.CalendarUnclear.Say()
	case errors.Is(err, davstore.ErrUndoTooLate):
		return http.StatusConflict, phrase.EventUndoTooLate.Say()
	case errors.Is(err, calendar.ErrInvitationChanged):
		return http.StatusConflict, phrase.InvitationChanged.Say()
	case errors.Is(err, calendar.ErrAlreadyThere):
		return http.StatusConflict, phrase.EventAlreadyThere.Say()
	case errors.Is(err, ics.ErrNotEditable):
		return http.StatusConflict, phrase.EventNotEditable.Say()
	case errors.Is(err, dav.ErrRefused):
		return http.StatusConflict, phrase.CalendarKeepsLook.Say()
	case errors.Is(err, accounts.ErrNoBuiltin):
		return http.StatusConflict, phrase.CalendarNotSetUp.Say()
	case errors.As(err, &davServer):
		return http.StatusConflict, davServer.Message
	}
	return 0, nil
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
			if !s.sessionValid(r.Context()) || !sent(quiet()) {
				return false
			}
		}
	}
}
