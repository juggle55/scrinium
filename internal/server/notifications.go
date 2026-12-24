package server

import (
	"net/http"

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

func (s *server) getNotifications(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var out notificationSettings
	session, err := s.opts.Auth.SessionID(ctx, s.sessionToken(r))
	if err == nil {
		out.PublicKey, err = s.opts.Devices.PublicKey(ctx)
	}
	if err == nil {
		out.Devices, err = s.opts.Devices.Devices(ctx, userID(r), session)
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
	var session int64
	if err == nil {
		session, err = s.opts.Auth.SessionID(r.Context(), s.sessionToken(r))
	}
	if err == nil {
		// Apple wants to know who is sending. The address of the user would be
		// nobody's business.
		contact := s.opts.PublicURL
		if contact == "" {
			contact = "https://" + r.Host
		}
		err = s.opts.Devices.Register(r.Context(), userID(r), session, req, contact)
	}
	if err == nil {
		s.opts.Push.RemindersChanged(userID(r)) // the time zone may be new
	}
	respond(w, http.StatusNoContent, nil, err)
}

func (s *server) removeDevice(w http.ResponseWriter, r *http.Request) {
	respond(w, http.StatusNoContent, nil, s.opts.Devices.Remove(r.Context(), userID(r), pathID(r)))
}

// testDevice sends a notification to the browser that asks.
func (s *server) testDevice(w http.ResponseWriter, r *http.Request) {
	session, err := s.opts.Auth.SessionID(r.Context(), s.sessionToken(r))
	if err == nil {
		err = s.opts.Push.Test(r.Context(), userID(r), session)
	}
	respond(w, http.StatusNoContent, nil, err)
}

// accountNotify is whether an account notifies of new mail.
type accountNotify struct {
	Notify bool `json:"notify"`
}

func (s *server) setAccountNotify(w http.ResponseWriter, r *http.Request) {
	var req accountNotify
	err := readJSON(w, r, &req)
	if err == nil {
		err = s.opts.Devices.SetNotify(r.Context(), userID(r), pathID(r), req.Notify)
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
