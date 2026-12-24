// Package server wires up Scrinium's HTTP routes.
package server

import (
	"context"
	"database/sql"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"path"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/contacts"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/images"
	"github.com/juggle55/scrinium/internal/mail/send"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
	"github.com/juggle55/scrinium/internal/oauth"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/push"
	"github.com/juggle55/scrinium/internal/transfer"
)

// Options are the dependencies the HTTP layer needs.
type Options struct {
	DB       *sql.DB
	Auth     *auth.Service
	Accounts *accounts.Store
	Mail     *cache.Store
	Sync     *mailsync.Manager
	Events   *events.Hub
	Images   *images.Loader
	Send     *send.Service
	// DAV has the logins to the calendar and contacts server.
	DAV *davstore.Store
	// DAVSync has to be started and closed by the caller.
	DAVSync  *davstore.Syncer
	Calendar *calendar.Store
	Contacts *contacts.Store
	// Devices are the browsers that Push sends notifications to.
	Devices *push.Store
	Push    *push.Service
	// CalendarEditor changes events and calendars.
	CalendarEditor *calendar.Editor
	// ContactsEditor changes contacts and address books.
	ContactsEditor *contacts.Editor
	// Transfer imports and exports events and contacts.
	Transfer *transfer.Service
	Version  string
	Frontend fs.FS // built single-page app (web/dist)

	// InsecureCookies allows the session cookie over plain HTTP.
	InsecureCookies bool
	// TrustedProxies may tell us the client address in X-Forwarded-For.
	TrustedProxies []netip.Prefix
	// PublicURL is where OAuth providers send the browser back to, and
	// Providers the configured ones.
	PublicURL string
	Providers []*oauth.Provider
}

type server struct {
	opts    Options
	access  *access.Checker
	signIns *oauth.SignIns
}

// router remembers its routes, so that a test can call all of them.
type router struct {
	mux      *http.ServeMux
	patterns []string
}

func newRouter() *router { return &router{mux: http.NewServeMux()} }

func (r *router) HandleFunc(pattern string, handler http.HandlerFunc) {
	r.patterns = append(r.patterns, pattern)
	r.mux.HandleFunc(pattern, handler)
}

// New returns the root HTTP handler.
func New(opts Options) http.Handler {
	return newServer(opts).handler()
}

func (s *server) handler() http.Handler {
	return limitBodyTime(securityHeaders(logRequests(checkOrigin(s.public(s.api()).mux))))
}

func newServer(opts Options) *server {
	return &server{opts: opts, access: access.New(opts.DB, opts.Transfer.Owner), signIns: oauth.NewSignIns()}
}

// api has the routes that need a session. Add new ones here, and to the table in
// routes_test.go.
func (s *server) api() *router {
	api := newRouter()
	api.HandleFunc("GET /api/v1/auth/me", s.me)
	api.HandleFunc("POST /api/v1/auth/logout", s.logout)
	api.HandleFunc("GET /api/v1/auth/sessions", s.listLogins)
	api.HandleFunc("DELETE /api/v1/auth/sessions", s.endOtherLogins)
	api.HandleFunc("DELETE /api/v1/auth/sessions/{id}", s.endLogin)
	api.HandleFunc("GET /api/v1/auth/passkeys", s.listPasskeys)
	api.HandleFunc("POST /api/v1/auth/passkeys", s.addPasskey)
	api.HandleFunc("POST /api/v1/auth/passkeys/options", s.askNewPasskey)
	api.HandleFunc("PATCH /api/v1/auth/passkeys/{id}", s.renamePasskey)
	api.HandleFunc("DELETE /api/v1/auth/passkeys/{id}", s.deletePasskey)
	api.HandleFunc("POST /api/v1/auth/confirm", s.confirm)
	api.HandleFunc("POST /api/v1/auth/confirm/options", s.askConfirmation)
	api.HandleFunc("GET /api/v1/status", s.status)
	api.HandleFunc("GET /api/v1/accounts", s.listAccounts)
	api.HandleFunc("POST /api/v1/accounts", s.createAccount)
	api.HandleFunc("POST /api/v1/accounts/test", s.testAccount)
	api.HandleFunc("PATCH /api/v1/accounts/{id}", s.updateAccount)
	api.HandleFunc("DELETE /api/v1/accounts/{id}", s.deleteAccount)
	api.HandleFunc("GET /api/v1/accounts/{id}/status", s.accountStatus)
	api.HandleFunc("PUT /api/v1/accounts/{id}/archive", s.setArchive)
	api.HandleFunc("GET /api/v1/accounts/{id}/auth-server", s.getAuthServer)
	api.HandleFunc("PUT /api/v1/accounts/{id}/auth-server", s.setAuthServer)
	api.HandleFunc("POST /api/v1/accounts/{id}/senders", s.addSender)
	api.HandleFunc("PATCH /api/v1/accounts/{id}/senders/{sender}", s.updateSender)
	api.HandleFunc("DELETE /api/v1/accounts/{id}/senders/{sender}", s.deleteSender)
	api.HandleFunc("GET /api/v1/oauth/providers", s.oauthProviders)
	api.HandleFunc("POST /api/v1/oauth/{provider}/start", s.startSignIn)
	api.HandleFunc("GET /api/v1/oauth/result", s.signInResult)
	api.HandleFunc("GET /api/v1/mailboxes", s.listMailboxes)
	api.HandleFunc("GET /api/v1/messages", s.listMessages)
	api.HandleFunc("GET /api/v1/messages/{id}", s.getMessage)
	api.HandleFunc("POST /api/v1/messages/{id}/opened", s.messageOpened)
	api.HandleFunc("GET /api/v1/messages/{id}/conversation", s.getConversation)
	api.HandleFunc("GET /api/v1/messages/{id}/source", s.getSource)
	api.HandleFunc("GET /api/v1/messages/{id}/invitation", s.getInvitation)
	api.HandleFunc("POST /api/v1/messages/{id}/invitation", s.answerInvitation)
	api.HandleFunc("GET /api/v1/messages/{id}/parts/{part}", s.getPart)
	api.HandleFunc("GET /api/v1/messages/{id}/images/{n}", s.getImage)
	api.HandleFunc("POST /api/v1/messages/actions", s.messageActions)
	api.HandleFunc("POST /api/v1/messages/send", s.sendMessage)
	api.HandleFunc("GET /api/v1/drafts", s.listDrafts)
	api.HandleFunc("POST /api/v1/drafts", s.createDraft)
	api.HandleFunc("GET /api/v1/drafts/{id}", s.getDraft)
	api.HandleFunc("PUT /api/v1/drafts/{id}", s.updateDraft)
	api.HandleFunc("DELETE /api/v1/drafts/{id}", s.deleteDraft)
	api.HandleFunc("POST /api/v1/drafts/{id}/closed", s.closeDraft)
	api.HandleFunc("POST /api/v1/drafts/convert", s.convertText)
	api.HandleFunc("POST /api/v1/uploads", s.upload)
	api.HandleFunc("DELETE /api/v1/uploads/{id}", s.deleteUpload)
	api.HandleFunc("GET /api/v1/outbox", s.listOutbox)
	api.HandleFunc("POST /api/v1/outbox/{id}/retry", s.retryOutbox)
	api.HandleFunc("PUT /api/v1/outbox/{id}/time", s.rescheduleOutbox)
	api.HandleFunc("POST /api/v1/outbox/{id}/edit", s.editOutbox)
	api.HandleFunc("DELETE /api/v1/outbox/{id}", s.discardOutbox)
	api.HandleFunc("GET /api/v1/addresses", s.suggestAddresses)
	api.HandleFunc("GET /api/v1/image-senders", s.listImageSenders)
	api.HandleFunc("POST /api/v1/image-senders", s.addImageSender)
	api.HandleFunc("DELETE /api/v1/image-senders", s.deleteImageSender)
	api.HandleFunc("GET /api/v1/preferences", s.getPreferences)
	api.HandleFunc("PATCH /api/v1/preferences", s.updatePreferences)
	api.HandleFunc("GET /api/v1/notifications", s.getNotifications)
	api.HandleFunc("PUT /api/v1/notifications/device", s.registerDevice)
	api.HandleFunc("POST /api/v1/notifications/test", s.testDevice)
	api.HandleFunc("DELETE /api/v1/notifications/devices/{id}", s.removeDevice)
	api.HandleFunc("PUT /api/v1/notifications/accounts/{id}", s.setAccountNotify)
	api.HandleFunc("POST /api/v1/visibility", s.setVisibility)
	api.HandleFunc("GET /api/v1/unified-inbox", s.unifiedInbox)
	api.HandleFunc("POST /api/v1/search", s.search)
	api.HandleFunc("POST /api/v1/search/texts", s.searchTexts)
	api.HandleFunc("POST /api/v1/search/calendar", s.searchCalendar)
	api.HandleFunc("POST /api/v1/search/contacts", s.searchContacts)
	api.HandleFunc("GET /api/v1/dav/account", s.getDAVAccount)
	api.HandleFunc("PUT /api/v1/dav/account", s.saveDAVAccount)
	api.HandleFunc("DELETE /api/v1/dav/account", s.deleteDAVAccount)
	api.HandleFunc("GET /api/v1/address-books", s.listAddressBooks)
	api.HandleFunc("POST /api/v1/address-books", s.createAddressBook)
	api.HandleFunc("PATCH /api/v1/address-books/{id}", s.updateAddressBook)
	api.HandleFunc("DELETE /api/v1/address-books/{id}", s.deleteAddressBook)
	api.HandleFunc("POST /api/v1/address-books/refresh", s.refreshAddressBooks)
	api.HandleFunc("GET /api/v1/contacts", s.listContacts)
	api.HandleFunc("POST /api/v1/contacts", s.createContact)
	api.HandleFunc("POST /api/v1/contacts/undo", s.undoDeleteContact)
	api.HandleFunc("GET /api/v1/contacts/{id}", s.getContact)
	api.HandleFunc("PUT /api/v1/contacts/{id}", s.updateContact)
	api.HandleFunc("DELETE /api/v1/contacts/{id}", s.deleteContact)
	api.HandleFunc("GET /api/v1/contacts/{id}/photo", s.getContactPhoto)
	api.HandleFunc("GET /api/v1/calendars", s.listCalendars)
	api.HandleFunc("POST /api/v1/calendars", s.createCalendar)
	api.HandleFunc("PATCH /api/v1/calendars/{id}", s.updateCalendar)
	api.HandleFunc("DELETE /api/v1/calendars/{id}", s.deleteCalendar)
	api.HandleFunc("POST /api/v1/calendars/refresh", s.refreshCalendars)
	api.HandleFunc("GET /api/v1/calendar/events", s.listEvents)
	api.HandleFunc("POST /api/v1/calendar/events", s.createEvent)
	api.HandleFunc("POST /api/v1/calendar/events/undo", s.undoDeleteEvent)
	api.HandleFunc("GET /api/v1/calendar/events/{id}", s.getEvent)
	api.HandleFunc("PUT /api/v1/calendar/events/{id}", s.updateEvent)
	api.HandleFunc("DELETE /api/v1/calendar/events/{id}", s.deleteEvent)
	api.HandleFunc("POST /api/v1/calendar/events/{id}/answer", s.answerEvent)
	api.HandleFunc("POST /api/v1/calendar/events/{id}/invite", s.inviteAgain)
	api.HandleFunc("GET /api/v1/export", s.exportEverything)
	api.HandleFunc("GET /api/v1/calendars/{id}/export", s.exportCalendar)
	api.HandleFunc("GET /api/v1/address-books/{id}/export", s.exportAddressBook)
	api.HandleFunc("GET /api/v1/import", s.getImport)
	api.HandleFunc("POST /api/v1/import", s.readImport)
	api.HandleFunc("POST /api/v1/import/{id}/preview", s.previewImport)
	api.HandleFunc("POST /api/v1/import/{id}/start", s.startImport)
	api.HandleFunc("POST /api/v1/import/{id}/undo", s.undoImport)
	api.HandleFunc("DELETE /api/v1/import/{id}", s.stopImport)
	api.HandleFunc("GET /api/v1/events", s.events)
	api.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, phrase.Untranslated("not found"))
	})
	return api
}

// public has the routes that need no session, and those of api behind the check
// for one.
func (s *server) public(api *router) *router {
	public := newRouter()
	public.HandleFunc("GET /healthz", s.healthz)
	public.HandleFunc("GET /locales/{$}", listLocales) // the login page is translated, too
	public.HandleFunc("GET /locales/{file}", getLocale)
	public.HandleFunc("POST /api/v1/auth/login", s.login)
	public.HandleFunc("POST /api/v1/auth/passkey", s.loginPasskey)
	public.HandleFunc("POST /api/v1/auth/passkey/options", s.askPasskey)
	public.HandleFunc("GET "+oauthCallback, s.finishSignIn) // checks the session itself
	public.mux.Handle("/api/", s.requireSession(api.mux))
	public.mux.Handle("/", spa(s.opts.Frontend))
	return public
}

// healthz reports whether the process is up and the database answers.
func (s *server) healthz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.opts.DB.PingContext(ctx); err != nil {
		http.Error(w, "database unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Write([]byte("ok\n")) //nolint:errcheck
}

// statusResponse is about this installation.
type statusResponse struct {
	Version       string `json:"version"`
	SchemaVersion int    `json:"schemaVersion"`
	Accounts      int    `json:"accounts"` // of the logged-in user
	// HasSecretKey is false if mail passwords cannot be stored or read.
	HasSecretKey bool `json:"hasSecretKey"`
	// MaxUploadBytes limits all attachments of a message together.
	MaxUploadBytes int64 `json:"maxUploadBytes"`
}

// status tells the frontend what this installation can do, and its version.
func (s *server) status(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	resp := statusResponse{Version: s.opts.Version, HasSecretKey: s.opts.Accounts.HasKey(), MaxUploadBytes: s.opts.Send.MaxUpload()}

	var err error
	if resp.SchemaVersion, err = db.SchemaVersion(ctx, s.opts.DB); err != nil {
		fail(w, err)
		return
	}
	resp.Accounts, err = s.opts.Accounts.Count(ctx, userID(r))
	respond(w, http.StatusOK, resp, err)
}

// spa serves the built frontend. Unknown paths get index.html so client-side
// routes like /inbox/123 work on reload.
func spa(dist fs.FS) http.Handler {
	files := http.FileServerFS(dist)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		isAsset := strings.HasPrefix(name, "assets/")
		if info, err := fs.Stat(dist, name); err == nil && !info.IsDir() && name != "index.html" {
			switch {
			case isAsset:
				// Vite puts a content hash in every asset file name.
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			case name == "sw.js" || name == "manifest.json":
				w.Header().Set("Cache-Control", "no-cache")
			default: // icons
				w.Header().Set("Cache-Control", "public, max-age=86400")
			}
			if name == "manifest.json" {
				w.Header().Set("Content-Type", "application/manifest+json")
			}
			files.ServeHTTP(w, r)
			return
		}
		// A page instead of a missing script or icon would only confuse. Our
		// routes have no dot in the first part.
		if isAsset || name != "index.html" && !strings.Contains(name, "/") && path.Ext(name) != "" {
			http.NotFound(w, r)
			return
		}

		index, err := fs.ReadFile(dist, "index.html")
		if err != nil {
			http.Error(w, "frontend not built: run `make web`", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(index) //nolint:errcheck
	})
}

// securityHeaders sets a strict baseline. Mail is shown in a sandboxed iframe
// with its own, stricter policy.
func securityHeaders(next http.Handler) http.Handler {
	const csp = "default-src 'self'; " +
		"img-src 'self' data: blob:; " +
		"style-src 'self' 'unsafe-inline'; " +
		"frame-src 'self' blob:; " +
		"object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Cross-Origin-Opener-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// Unwrap lets http.ResponseController flush the event stream.
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		if r.URL.Path == "/healthz" {
			return
		}
		slog.Debug("http", "method", r.Method, "path", r.URL.Path,
			"status", rec.status, "duration", time.Since(start).Round(time.Microsecond))
	})
}
