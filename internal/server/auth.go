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

const sessionCookie = "scrinium_session"

// cookieName adds a prefix with which browsers only accept the cookie from this
// very host over HTTPS. Otherwise another subdomain could set it, and log
// someone in as a different user.
func (s *server) cookieName() string {
	if s.opts.InsecureCookies {
		return sessionCookie
	}
	return "__Host-" + sessionCookie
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
		s.setSessionCookie(w, token, auth.SessionLifetime)
	}
	return user, err
}

// sessionToken is empty if there is no session cookie.
func (s *server) sessionToken(r *http.Request) string {
	cookie, err := r.Cookie(s.cookieName())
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

	ip := s.clientIP(r)
	token, user, err := s.opts.Auth.Login(r.Context(), req.Name, req.Password, ip, r.UserAgent())
	var limited *auth.RateLimitedError
	switch {
	case errors.As(err, &limited):
		seconds := int(math.Ceil(limited.RetryAfter.Seconds()))
		w.Header().Set("Retry-After", strconv.Itoa(seconds))
		writeJSON(w, http.StatusTooManyRequests, errorResponse{Error: phrase.TooManyAttempts.Say(), RetryAfterSeconds: seconds})
	case errors.Is(err, auth.ErrInvalidLogin):
		// The name is left out: people sometimes type their password into it.
		slog.Warn("failed login", "ip", ip)
		writeError(w, http.StatusUnauthorized, phrase.WrongLogin.Say())
	case err != nil:
		fail(w, err)
	default:
		s.setSessionCookie(w, token, auth.SessionLifetime)
		writeJSON(w, http.StatusOK, user)
	}
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	if err := s.opts.Auth.Logout(r.Context(), s.sessionToken(r)); err != nil {
		fail(w, err)
		return
	}
	s.setSessionCookie(w, "", -time.Second) // delete it
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, currentUser(r.Context()))
}

func (s *server) setSessionCookie(w http.ResponseWriter, value string, lifetime time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name:     s.cookieName(),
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
