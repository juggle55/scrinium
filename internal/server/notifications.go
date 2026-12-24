package server

import (
	"context"
	"errors"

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
func (s *server) session(ctx context.Context) (id, owner int64, err error) {
	id, err = s.opts.Auth.SessionID(ctx, s.sessionToken(ctx))
	if err != nil {
		return 0, 0, err
	}
	g, err := s.may(ctx, access.Write, access.Session, id)
	if errors.Is(err, auth.ErrNoLogin) {
		err = auth.ErrNoSession // it is the user's own
	}
	return id, g.Owner, err
}

func (s *server) getNotifications(ctx context.Context, _ none) (out notificationSettings, err error) {
	session, owner, err := s.session(ctx)
	if err == nil {
		out.PublicKey, err = s.opts.Devices.PublicKey(ctx)
	}
	if err == nil {
		out.Devices, err = s.opts.Devices.Devices(ctx, owner, session)
	}
	if err == nil {
		out.Silent, err = s.opts.Devices.Silent(ctx, userID(ctx))
	}
	return out, err
}

// registerDevice turns notifications on for the browser that asks.
func (s *server) registerDevice(ctx context.Context, in with[push.NewDevice]) error {
	session, owner, err := s.session(ctx)
	if err != nil {
		return err
	}
	// Apple wants to know who is sending. The address of the user would be
	// nobody's business.
	contact := s.opts.PublicURL
	if contact == "" {
		contact = "https://" + requestOf(ctx).Host
	}
	if err := s.opts.Devices.Register(ctx, owner, session, in.Body, contact); err != nil {
		return err
	}
	s.opts.Push.RemindersChanged(owner) // the time zone may be new
	return nil
}

func (s *server) removeDevice(ctx context.Context, in byID) error {
	g, err := s.may(ctx, access.Write, access.Device, in.ID)
	if errors.Is(err, push.ErrNoDevice) {
		return nil // it is gone already
	}
	if err != nil {
		return err
	}
	return s.opts.Devices.Remove(ctx, g.Owner, in.ID)
}

// testDevice sends a notification to the browser that asks.
func (s *server) testDevice(ctx context.Context, _ none) error {
	session, owner, err := s.session(ctx)
	if err != nil {
		return err
	}
	return s.opts.Push.Test(ctx, owner, session)
}

// accountNotify is whether an account notifies of new mail.
type accountNotify struct {
	Notify bool `json:"notify"`
}

func (s *server) setAccountNotify(ctx context.Context, in byIDWith[accountNotify]) error {
	g, err := s.may(ctx, access.Write, access.Account, in.ID)
	if errors.Is(err, accounts.ErrNotFound) {
		return nil // nothing there that could notify
	}
	if err != nil {
		return err
	}
	return s.opts.Devices.SetNotify(ctx, g.Owner, in.ID, in.Body.Notify)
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

func (s *server) setVisibility(ctx context.Context, in with[pageVisibility]) error {
	s.opts.Events.SetVisible(userID(ctx), in.Body.Page, in.Body.Visible)
	return nil
}
