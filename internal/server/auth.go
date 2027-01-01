package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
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

// stateHeader has the state of the user's events, see events.Hub.
const stateHeader = "Scrinium-State"

// currentUser returns the logged-in user. It may only be called for routes that need
// a session, see route.
func currentUser(ctx context.Context) auth.User {
	return ctx.Value(userKey{}).(auth.User)
}

// userID is the id of the logged-in user, see currentUser.
func userID(ctx context.Context) int64 { return currentUser(ctx).ID }

// requireSession answers 401 unless the request has a valid session, and puts
// the user into the request context.
func (s *server) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, err := s.authenticate(r.Context())
		if errors.Is(err, auth.ErrNoSession) {
			if needed, setupErr := s.opts.Auth.NeedsSetup(r.Context()); setupErr != nil {
				err = setupErr
			} else if needed {
				err = refuse(http.StatusUnauthorized, phrase.SetupNeeded.Say())
			}
		}
		if err != nil {
			fail(w, err)
			return
		}
		// From before the answer is made: what changes meanwhile may be missing in it.
		w.Header().Set(stateHeader, s.opts.Events.State(user.ID))
		r = r.WithContext(context.WithValue(r.Context(), userKey{}, user))
		if r.ContentLength != 0 {
			r.Body = patientBody{r.Body, http.NewResponseController(w)}
		}
		next.ServeHTTP(w, r)
	})
}

// authenticate returns the user of the session, or auth.ErrNoSession.
func (s *server) authenticate(ctx context.Context) (auth.User, error) {
	token := s.sessionToken(ctx)
	if token == "" {
		return auth.User{}, auth.ErrNoSession
	}
	user, refreshed, err := s.opts.Auth.Authenticate(ctx, token)
	if err == nil && refreshed {
		s.setCookie(ctx, sessionCookie, token, auth.SessionLifetime)
	}
	return user, err
}

// sessionToken is empty if there is no session cookie.
func (s *server) sessionToken(ctx context.Context) string {
	cookie, err := requestOf(ctx).Cookie(s.cookieName(sessionCookie))
	if err != nil {
		return ""
	}
	return cookie.Value
}

type loginRequest struct {
	Name     string `json:"name"`
	Password string `json:"password"`
}

func (s *server) login(ctx context.Context, in with[loginRequest]) (out loginAnswer, err error) {
	session, err := s.opts.Auth.Login(ctx, in.Body.Name, in.Body.Password, s.client(ctx))
	if err != nil {
		return out, s.loginError(ctx, err, phrase.WrongLogin)
	}
	return s.answerLogin(ctx, session), nil
}

// firstUser is who begins with a new installation.
type firstUser struct {
	Code     string `json:"code"` // the one in the log
	Name     string `json:"name"`
	Password string `json:"password"`
}

// setUp creates the first user and logs them in. Without a session, every other route says whether
// that is still to be done.
func (s *server) setUp(ctx context.Context, in with[firstUser]) (user auth.User, err error) {
	session, err := s.opts.Auth.Setup(ctx, in.Body.Code, strings.TrimSpace(in.Body.Name), in.Body.Password, s.client(ctx))
	switch {
	case errors.Is(err, auth.ErrNoSetup):
		return user, refuse(http.StatusNotFound, phrase.SetupOver.Say())
	case errors.Is(err, auth.ErrSetupCode):
		slog.Warn("failed setup", "ip", s.clientIP(requestOf(ctx)))
		return user, refuse(http.StatusForbidden, phrase.WrongSetupCode.Say())
	case err != nil:
		return user, err
	}
	slog.Info("the first user was created")
	s.loggedIn(ctx, session)
	return session.User, nil
}

// client is what the request says about where it comes from.
func (s *server) client(ctx context.Context) auth.Client {
	r := requestOf(ctx)
	c := auth.Client{IP: s.clientIP(r), UserAgent: r.UserAgent()}
	if cookie, err := r.Cookie(s.cookieName(browserCookie)); err == nil {
		c.Browser = cookie.Value
	}
	return c
}

// loggedIn sends the cookies of a new session, and tells the user's other devices
// if the browser is a new one.
func (s *server) loggedIn(ctx context.Context, session auth.Session) {
	s.setCookie(ctx, sessionCookie, session.Token, auth.SessionLifetime)
	s.setCookie(ctx, browserCookie, session.Browser, auth.BrowserLifetime)
	if session.New {
		s.opts.Push.NewLogin(session.User.ID, session.ID, requestOf(ctx).UserAgent())
	}
	s.loginsChanged(session.User.ID)
}

// loginError is for a wrong password, code or passkey at the login.
func (s *server) loginError(ctx context.Context, err error, wrong phrase.Phrase) error {
	if errors.Is(err, auth.ErrInvalidLogin) || errors.Is(err, auth.ErrPasskey) || errors.Is(err, auth.ErrWrongCode) {
		// The name is left out: people sometimes type their password into it.
		slog.Warn("failed login", "ip", s.clientIP(requestOf(ctx)))
		return refuse(http.StatusUnauthorized, wrong.Say())
	}
	return err
}

func (s *server) logout(ctx context.Context, _ none) error {
	session, owner, err := s.session(ctx)
	if err == nil {
		err = s.opts.Auth.Logout(ctx, s.sessionToken(ctx))
	}
	if err != nil {
		return err
	}
	s.setCookie(ctx, sessionCookie, "", -time.Second) // delete it
	s.opts.Events.EndSession(owner, session)          // other windows of this browser
	s.opts.PGP.Lock(session)
	s.loginsChanged(owner)
	return nil
}

// me returns the logged-in user.
func (s *server) me(ctx context.Context, _ none) (auth.User, error) {
	return currentUser(ctx), nil
}

func (s *server) setCookie(ctx context.Context, name, value string, lifetime time.Duration) {
	http.SetCookie(ctx.Value(exchangeKey{}).(exchange).w, &http.Cookie{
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
