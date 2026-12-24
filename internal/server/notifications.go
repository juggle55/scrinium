package server

import (
	"errors"
	"net/http"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/push"
)

// notificationSettings is everything about notifications, except how much they
// say, which is one of the preferences.
type notificationSettings struct {
	// PublicKey is what a browser needs to turn them on. It is empty if Scrinium
	// has no secret key.
	PublicKey string        `json:"publicKey"`
	Devices   []push.Device `json:"devices"`
	// Silent has the ids of the accounts that do not notify.
	Silent []int64 `json:"silent"`
}

// session returns the id of the session that a request belongs to, and whose it
// is.
func (s *server) session(r *http.Request) (id, owner int64, err error) {
	id, err = s.opts.Auth.SessionID(r.Context(), s.sessionToken(r))
	if err != nil {
		return 0, 0, err
	}
	g, err := s.may(r, access.Write, access.Session, id)
	if errors.Is(err, auth.ErrNoLogin) {
		err = auth.ErrNoSession // it is the user's own
	}
	return id, g.Owner, err
}

func (s *server) getNotifications(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var out notificationSettings
	session, owner, err := s.session(r)
	if err == nil {
		out.PublicKey, err = s.opts.Devices.PublicKey(ctx)
	}
	if err == nil {
		out.Devices, err = s.opts.Devices.Devices(ctx, owner, session)
	}
	if err == nil {
		out.Silent, err = s.opts.Devices.Silent(ctx, userID(r))
	}
	respond(w, http.StatusOK, out, err)
}

// registerDevice turns notifications on for the browser that asks.
func (s *server) registerDevice(w http.ResponseWriter, r *http.Request) {
	var req push.NewDevice
	err := readJSON(w, r, &req)
	var session, owner int64
	if err == nil {
		session, owner, err = s.session(r)
	}
	if err == nil {
		// Apple wants to know who is sending. The address of the user would be
		// nobody's business.
		contact := s.opts.PublicURL
		if contact == "" {
			contact = "https://" + r.Host
		}
		err = s.opts.Devices.Register(r.Context(), owner, session, req, contact)
	}
	if err == nil {
		s.opts.Push.RemindersChanged(owner) // the time zone may be new
	}
	respond(w, http.StatusNoContent, nil, err)
}

func (s *server) removeDevice(w http.ResponseWriter, r *http.Request) {
	g, err := s.may(r, access.Write, access.Device, pathID(r))
	if err == nil {
		err = s.opts.Devices.Remove(r.Context(), g.Owner, pathID(r))
	} else if errors.Is(err, push.ErrNoDevice) {
		err = nil // it is gone already
	}
	respond(w, http.StatusNoContent, nil, err)
}

// testDevice sends a notification to the browser that asks.
func (s *server) testDevice(w http.ResponseWriter, r *http.Request) {
	session, owner, err := s.session(r)
	if err == nil {
		err = s.opts.Push.Test(r.Context(), owner, session)
	}
	respond(w, http.StatusNoContent, nil, err)
}

// accountNotify is whether an account notifies of new mail.
type accountNotify struct {
	Notify bool `json:"notify"`
}

func (s *server) setAccountNotify(w http.ResponseWriter, r *http.Request) {
	var req accountNotify
	var g access.Grant
	err := readJSON(w, r, &req)
	if err == nil {
		g, err = s.may(r, access.Write, access.Account, pathID(r))
	}
	if err == nil {
		err = s.opts.Devices.SetNotify(r.Context(), g.Owner, pathID(r), req.Notify)
	} else if errors.Is(err, accounts.ErrNotFound) {
		err = nil // nothing there that could notify
	}
	respond(w, http.StatusNoContent, nil, err)
}

// pageVisibility tells whether the user can see a window. While they do,
// notifications wait.
type pageVisibility struct {
	// Page is the name the window has given itself when it opened the stream of
	// events.
	Page    string `json:"page"`
	Visible bool   `json:"visible"`
}

const maxPageName = 64

func (s *server) setVisibility(w http.ResponseWriter, r *http.Request) {
	var req pageVisibility
	err := readJSON(w, r, &req)
	if err == nil {
		s.opts.Events.SetVisible(userID(r), req.Page, req.Visible)
	}
	respond(w, http.StatusNoContent, nil, err)
}
