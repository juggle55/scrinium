package server

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/phrase"
)

const (
	sessionCookie = "scrinium_session"
	// browserCookie outlives the session, so that a login with a known browser is
	// no news. It gives access to nothing.
	browserCookie = "scrinium_browser"
)

// cookieName adds a prefix with which browsers only accept a cookie from this
// very host over HTTPS. Otherwise another subdomain could set it, and log
// someone in as a different user.
func (s *server) cookieName(name string) string {
	if s.opts.InsecureCookies {
		return name
	}
	return "__Host-" + name
}

type userKey struct{}

// currentUser returns the logged-in user. It may only be called from
// handlers behind requireSession.
func currentUser(ctx context.Context) auth.User {
	return ctx.Value(userKey{}).(auth.User)
}

// userID is the id of the logged-in user, see currentUser.
func userID(r *http.Request) int64 { return currentUser(r.Context()).ID }

// requireSession answers 401 unless the request has a valid session, and puts
// the user into the request context.
func (s *server) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, err := s.authenticate(w, r)
		if errors.Is(err, auth.ErrNoSession) {
			writeError(w, http.StatusUnauthorized, phrase.NotLoggedIn.Say())
			return
		}
		if err != nil {
			fail(w, err)
			return
		}
		r = r.WithContext(context.WithValue(r.Context(), userKey{}, user))
		if r.ContentLength != 0 {
			r.Body = patientBody{r.Body, http.NewResponseController(w)}
		}
		next.ServeHTTP(w, r)
	})
}

// authenticate returns the user of the session, or auth.ErrNoSession.
func (s *server) authenticate(w http.ResponseWriter, r *http.Request) (auth.User, error) {
	token := s.sessionToken(r)
	if token == "" {
		return auth.User{}, auth.ErrNoSession
	}
	user, refreshed, err := s.opts.Auth.Authenticate(r.Context(), token)
	if err == nil && refreshed {
		s.setCookie(w, sessionCookie, token, auth.SessionLifetime)
	}
	return user, err
}

// sessionToken is empty if there is no session cookie.
func (s *server) sessionToken(r *http.Request) string {
	cookie, err := r.Cookie(s.cookieName(sessionCookie))
	if err != nil {
		return ""
	}
	return cookie.Value
}

type loginRequest struct {
	Name     string `json:"name"`
	Password string `json:"password"`
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := readJSON(w, r, &req); err != nil {
		fail(w, errBadRequest)
		return
	}

	session, err := s.opts.Auth.Login(r.Context(), req.Name, req.Password, s.client(r))
	if err != nil {
		s.loginFailed(w, r, err, phrase.WrongLogin)
		return
	}
	s.loggedIn(w, r, session)
	writeJSON(w, http.StatusOK, session.User)
}

// client is what the request says about where it comes from.
func (s *server) client(r *http.Request) auth.Client {
	c := auth.Client{IP: s.clientIP(r), UserAgent: r.UserAgent()}
	if cookie, err := r.Cookie(s.cookieName(browserCookie)); err == nil {
		c.Browser = cookie.Value
	}
	return c
}

// loggedIn sends the cookies of a new session, and tells the user's other devices
// if the browser is a new one.
func (s *server) loggedIn(w http.ResponseWriter, r *http.Request, session auth.Session) {
	s.setCookie(w, sessionCookie, session.Token, auth.SessionLifetime)
	s.setCookie(w, browserCookie, session.Browser, auth.BrowserLifetime)
	if session.New {
		s.opts.Push.NewLogin(session.User.ID, session.ID, r.UserAgent())
	}
	s.loginsChanged(session.User.ID)
}

// loginFailed answers after a wrong password or passkey.
func (s *server) loginFailed(w http.ResponseWriter, r *http.Request, err error, wrong phrase.Phrase) {
	switch {
	case errors.Is(err, auth.ErrInvalidLogin), errors.Is(err, auth.ErrPasskey):
		// The name is left out: people sometimes type their password into it.
		slog.Warn("failed login", "ip", s.clientIP(r))
		writeError(w, http.StatusUnauthorized, wrong.Say())
	default:
		s.failSlowly(w, err)
	}
}

// failSlowly is fail for everything that the limiter protects.
func (s *server) failSlowly(w http.ResponseWriter, err error) {
	var limited *auth.RateLimitedError
	if !errors.As(err, &limited) {
		fail(w, err)
		return
	}
	seconds := int(math.Ceil(limited.RetryAfter.Seconds()))
	w.Header().Set("Retry-After", strconv.Itoa(seconds))
	writeJSON(w, http.StatusTooManyRequests, errorResponse{Error: phrase.TooManyAttempts.Say(), RetryAfterSeconds: seconds})
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	session, owner, err := s.session(r)
	if err == nil {
		err = s.opts.Auth.Logout(r.Context(), s.sessionToken(r))
	}
	if err != nil {
		fail(w, err)
		return
	}
	s.setCookie(w, sessionCookie, "", -time.Second) // delete it
	s.opts.Events.EndSession(owner, session)        // other windows of this browser
	s.loginsChanged(owner)
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, currentUser(r.Context()))
}

func (s *server) setCookie(w http.ResponseWriter, name, value string, lifetime time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name:     s.cookieName(name),
		Value:    value,
		Path:     "/",
		MaxAge:   int(lifetime.Seconds()),
		HttpOnly: true,
		Secure:   !s.opts.InsecureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}

// checkOrigin rejects state-changing requests that do not come from our own
// pages (CSRF). It compares Origin, or Referer if there is no Origin, with the
// Host header, so a reverse proxy must pass Host through unchanged.
func checkOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && !sameOrigin(r) {
			writeError(w, http.StatusForbidden, phrase.WrongOrigin.Say())
			return
		}
		next.ServeHTTP(w, r)
	})
}

func sameOrigin(r *http.Request) bool {
	source := r.Header.Get("Origin")
	if source == "" {
		source = r.Header.Get("Referer")
	}
	u, err := url.Parse(source)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return false // also covers "Origin: null"
	}
	// The scheme cannot be compared: behind a TLS proxy we only see HTTP.
	return sameHost(u, r.Host)
}

// clientIP returns the address a request came from. X-Forwarded-For is only
// believed when the connection comes from a trusted proxy. It is read from
// the right, because everything left of the last trusted proxy's entry can be
// made up by the client.
func (s *server) clientIP(r *http.Request) netip.Addr {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return netip.Addr{}
	}
	ip := peer.Addr().Unmap()
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0 && s.isTrustedProxy(ip); i-- {
		hop, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		ip = hop.Unmap()
	}
	return ip
}

func (s *server) isTrustedProxy(ip netip.Addr) bool {
	for _, p := range s.opts.TrustedProxies {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}
