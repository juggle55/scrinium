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
	"github.com/juggle55/scrinium/internal/backup"
	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/calendar/feeds"
	"github.com/juggle55/scrinium/internal/contacts"
	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/find"
	"github.com/juggle55/scrinium/internal/mail/images"
	"github.com/juggle55/scrinium/internal/mail/later"
	"github.com/juggle55/scrinium/internal/mail/pgp"
	"github.com/juggle55/scrinium/internal/mail/rules"
	"github.com/juggle55/scrinium/internal/mail/send"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
	"github.com/juggle55/scrinium/internal/mail/tags"
	"github.com/juggle55/scrinium/internal/mail/templates"
	"github.com/juggle55/scrinium/internal/mail/unsubscribe"
	"github.com/juggle55/scrinium/internal/oauth"
	"github.com/juggle55/scrinium/internal/push"
	"github.com/juggle55/scrinium/internal/shares"
	"github.com/juggle55/scrinium/internal/transfer"
)

// Options are the dependencies the HTTP layer needs.
type Options struct {
	DB         *sql.DB
	Auth       *auth.Service
	Accounts   *accounts.Store
	Finder     *dav.Finder // of calendar servers
	MailFinder *find.Finder
	Mail       *cache.Store
	Sync       *mailsync.Manager
	Events     *events.Hub
	Images     *images.Loader
	Templates  *templates.Store
	Tags       *tags.Store
	// PGP has the keys for encrypted mail. The caller runs it.
	PGP *pgp.Service
	// Unsubscribe ends newsletters.
	Unsubscribe *unsubscribe.Client
	Send        *send.Service
	// Later has to be started and closed by the caller.
	Later *later.Service
	// Rules are on the mail servers. The caller closes it.
	Rules *rules.Service
	// DAV has the copy of the calendars and contacts.
	DAV *davstore.Store
	// DAVSync has to be started and closed by the caller.
	DAVSync  *davstore.Syncer
	Calendar *calendar.Store
	// Feeds are calendars from an address. The caller starts and closes it.
	Feeds    *feeds.Service
	Contacts *contacts.Store
	// Devices are the browsers that Push sends notifications to.
	Devices *push.Store
	Push    *push.Service
	// CalendarEditor changes events and calendars.
	CalendarEditor *calendar.Editor
	// TaskEditor changes tasks and their lists.
	TaskEditor *calendar.TaskEditor
	// ContactsEditor changes contacts and address books.
	ContactsEditor *contacts.Editor
	// Transfer imports and exports events and contacts.
	Transfer *transfer.Service
	// Backups is nil if Scrinium makes none by itself.
	Backups *backup.Keeper
	// Shares needs a shares.Watcher, which the caller starts and closes.
	Shares   *shares.Store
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
	moves   moves
}

// New returns the root HTTP handler.
func New(opts Options) http.Handler {
	return newServer(opts).handler()
}

func newServer(opts Options) *server {
	return &server{opts: opts, access: access.New(opts.DB, opts.Transfer.Owner), signIns: oauth.NewSignIns()}
}

func (s *server) handler() http.Handler {
	return limitBodyTime(securityHeaders(logRequests(checkOrigin(withExchange(s.mux(s.routes()))))))
}

// mux is the only place that registers routes. It asks for a session unless the table
// says that anyone may call a route, and for an administrator under adminPath. That a
// request comes from our own pages is checked before, for all of them, see
// checkOrigin.
func (s *server) mux(routes []route) *http.ServeMux {
	mux := http.NewServeMux()
	for _, rt := range routes {
		if err := rt.check(); err != nil {
			panic("wrong route: " + err.Error())
		}
		rt.publish = func(ctx context.Context, news []events.Type) {
			for _, what := range news {
				s.opts.Events.Publish(userID(ctx), events.Event{Type: what, Data: struct{}{}})
			}
		}
		var h http.Handler = rt
		if rt.caller() == administrators {
			h = requireAdmin(h)
		}
		if rt.caller() != anyone {
			h = s.requireSession(h)
		}
		mux.Handle(rt.pattern, h)
	}
	return mux
}

// healthz reports whether the process is up and the database answers.
func (s *server) healthz(w http.ResponseWriter, r *http.Request, _ none) {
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
	// CalendarServer is the address of the built-in server for calendars and contacts, or
	// empty if the administrator has set none.
	CalendarServer string `json:"calendarServer"`
	// MaxUploadBytes limits all attachments of a message together.
	MaxUploadBytes int64 `json:"maxUploadBytes"`
	// MinSyncMinutes is the shortest time between two looks at a server that can be chosen.
	MinSyncMinutes int `json:"minSyncMinutes"`
}

// status tells the frontend what this installation can do, and its version.
func (s *server) status(ctx context.Context, _ none) (statusResponse, error) {
	out := statusResponse{Version: s.opts.Version, HasSecretKey: s.opts.Accounts.HasKey(), CalendarServer: s.opts.Accounts.Builtin(), MaxUploadBytes: s.opts.Send.MaxUpload(), MinSyncMinutes: s.opts.Accounts.MinPace()}
	var err error
	if out.SchemaVersion, err = db.SchemaVersion(ctx, s.opts.DB); err == nil {
		out.Accounts, err = s.opts.Accounts.Count(ctx, userID(ctx))
	}
	return out, err
}

func (s *server) page(w http.ResponseWriter, r *http.Request, _ none) {
	spa(s.opts.Frontend).ServeHTTP(w, r)
}

// spa serves the built frontend. Unknown paths get index.html so client-side
// routes like /inbox/123 work on reload.
func spa(dist fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		isAsset := strings.HasPrefix(name, "assets/")
		if info, err := fs.Stat(dist, name); err == nil && !info.IsDir() && name != "index.html" && !isCopy(name) {
			switch {
			case isAsset:
				// Vite puts a content hash in every asset file name.
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			case name == "sw.js" || name == "manifest.json" || name == "theme.js":
				w.Header().Set("Cache-Control", "no-cache")
			default: // icons
				w.Header().Set("Cache-Control", "public, max-age=86400")
			}
			if name == "manifest.json" {
				w.Header().Set("Content-Type", "application/manifest+json")
			}
			serveSmallest(w, r, dist, name)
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
