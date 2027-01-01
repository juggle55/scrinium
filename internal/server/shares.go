package server

import (
	"context"
	"log/slog"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/contacts"
	"github.com/juggle55/scrinium/internal/events"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
	"github.com/juggle55/scrinium/internal/shares"
)

// listOthers returns the names of the other users, for choosing whom to share with.
func (s *server) listOthers(ctx context.Context, _ none) ([]shares.Person, error) {
	return s.opts.Shares.Others(ctx, userID(ctx))
}

// --- the owner's side ----------------------------------------------------------------

// sharedKinds are what can be shared, by how internal/access calls it.
var sharedKinds = map[shares.Kind]access.Kind{
	shares.Account: access.Mail, shares.Mailbox: access.Mailbox, shares.Calendar: access.Calendar, shares.AddressBook: access.AddressBook,
}

// target is something of the user in the path.
type target struct {
	Kind shares.Kind `path:"kind"`
	ID   int64       `path:"id"`
}

// toShare asks whether something belongs to the user. Nobody can pass on what others
// share with them.
func (s *server) toShare(ctx context.Context, in target) (owner int64, t shares.Target, err error) {
	kind, ok := sharedKinds[in.Kind]
	if !ok {
		return 0, t, shares.ErrNoTarget
	}
	g, err := s.may(ctx, access.Read, kind, in.ID)
	return g.Owner, shares.Target(in), err
}

// sharing is what the owner sees in the dialog.
type sharing struct {
	Shares []shares.Share `json:"shares"`
	// OnlyRead means that the connection is only for reading. Shares to write are kept,
	// but only allow reading until that changes.
	OnlyRead bool           `json:"onlyRead"`
	Log      []shares.Entry `json:"log"`
}

func (s *server) getShares(ctx context.Context, in target) (out sharing, err error) {
	owner, t, err := s.toShare(ctx, in)
	if err != nil {
		return out, err
	}
	if out.Shares, out.OnlyRead, err = s.opts.Shares.Of(ctx, owner, t); err != nil {
		return out, err
	}
	out.Log, err = s.opts.Shares.Log(ctx, owner, t)
	return out, err
}

// targetFor is a share: with whom something is shared.
type targetFor struct {
	target
	User int64 `path:"user"`
}

type sharePermission struct {
	Permission shares.Permission `json:"permission"`
}

type changedShare struct {
	targetFor
	Body sharePermission
}

// putShare shares something with someone, or changes what they may do.
func (s *server) putShare(ctx context.Context, in changedShare) error {
	owner, t, err := s.toShare(ctx, in.target)
	if err != nil {
		return err
	}
	if in.Body.Permission != shares.Read && in.Body.Permission != shares.Write {
		return errBadRequest
	}
	err = s.opts.Shares.Put(ctx, owner, t, in.User, in.Body.Permission)
	if err == nil {
		s.sharesChanged(owner, in.User)
	}
	return err
}

func (s *server) endShare(ctx context.Context, in targetFor) error {
	owner, t, err := s.toShare(ctx, in.target)
	if err != nil {
		return err
	}
	err = s.opts.Shares.End(ctx, owner, t, in.User)
	if err == nil {
		s.sharesChanged(owner, in.User)
	}
	return err
}

// listEnded returns shares that have ended without the user, see shares.Ended.
func (s *server) listEnded(ctx context.Context, _ none) ([]shares.Ended, error) {
	return s.opts.Shares.Ended(ctx, userID(ctx))
}

func (s *server) forgetEnded(ctx context.Context, in byID) error {
	g, err := s.may(ctx, access.Write, access.EndedShare, in.ID)
	if err != nil {
		return err
	}
	err = s.opts.Shares.ForgetEnded(ctx, g.Owner, in.ID)
	if err == nil {
		s.sharesChanged(g.Owner) // other windows
	}
	return err
}

// sharesChanged tells the browsers of the owner and of the grantee.
func (s *server) sharesChanged(users ...int64) {
	for _, id := range users {
		s.opts.Events.Publish(id, events.Event{Type: events.TypeSharesChanged})
	}
}

// record tells the owner what someone else has changed. It is done by now, so if this does
// not work, only the log of Scrinium says so.
func (s *server) record(ctx context.Context, owner int64, t shares.Target, action shares.Action, count int) {
	if owner == userID(ctx) {
		return
	}
	// Also if the browser has given up meanwhile.
	if err := s.opts.Shares.Record(context.WithoutCancel(ctx), owner, userID(ctx), t, action, count); err != nil {
		slog.Error("cannot note a change of something shared", "err", err)
		return
	}
	// The share itself is as before, so that the browsers need not load everything again.
	s.opts.Events.Publish(owner, events.Event{Type: events.TypeShareLogged})
}

// --- the grantee's side ----------------------------------------------------------------

// listReceived returns what others share with the user.
func (s *server) listReceived(ctx context.Context, _ none) ([]shares.Received, error) {
	list, err := s.opts.Shares.With(ctx, userID(ctx))
	for i, x := range list {
		if x.AccountID != 0 && x.State == shares.Working && s.opts.Sync.Status(x.AccountID).State == mailsync.Stopped {
			list[i].State = shares.Stopped
		}
		if x.Kind == shares.Calendar && s.davStopped(x.DAVAccount, calendar.Kind) || x.Kind == shares.AddressBook && s.davStopped(x.DAVAccount, contacts.Kind) {
			list[i].State = shares.Stopped
		}
	}
	return list, err
}

func (s *server) changeReceived(ctx context.Context, in byIDWith[partial[shares.Choice]]) error {
	g, err := s.may(ctx, access.Write, access.Received, in.ID)
	if err != nil {
		return err
	}
	c, err := s.opts.Shares.Choice(ctx, g.Owner, in.ID)
	if err == nil {
		err = in.Body.over(&c)
	}
	if err == nil {
		err = s.opts.Shares.Choose(ctx, g.Owner, in.ID, c)
	}
	if err == nil {
		s.sharesChanged(g.Owner) // other windows
	}
	return err
}
