package server

import (
	"context"
	"errors"
	"slices"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/shares"
)

// This file is what differs for events and contacts that belong to someone else.

// errOthersTakePart means that a change would send messages in the owner's name.
var errOthersTakePart = errors.New("only the owner can change an event with participants")

// sharedEvent finds an event for someone else than its owner. One that they must not see is
// like one that does not exist. alone means that they may change it if they may write.
func (s *server) sharedEvent(ctx context.Context, owner, id int64) (o davstore.Object, alone bool, err error) {
	if o, err = s.opts.DAV.Object(ctx, owner, calendar.Kind, id); err != nil {
		return o, false, err
	}
	open, alone := ics.ForOthers(o.Data)
	if !open {
		return davstore.Object{}, false, davstore.ErrNotFound
	}
	return o, alone, nil
}

// forOthers leaves out what is about the owner: their answer, and from which address they
// invite.
func forOthers(e calendar.EventDetails, alone bool) calendar.EventDetails {
	e.Mine, e.SenderID, e.Unsent, e.Declined = nil, 0, 0, false
	e.Attendees = slices.Clone(e.Attendees)
	for i := range e.Attendees {
		e.Attendees[i].Told = "" // what the owner still has to tell them
	}
	e.CanFollow = e.CanFollow && alone
	return e
}

// eventAccess is an event that someone wants to change.
type eventAccess struct {
	access.Grant
	collection int64 // only for what is shared
}

// eventToChange asks about an event, in the version that the user has seen. One that is not
// there counts as deleted meanwhile, so that the user can create it again.
func (s *server) eventToChange(ctx context.Context, may asking, id int64, etag string) (e eventAccess, err error) {
	if e.Grant, err = may(ctx, access.Write, access.Event, id); err == nil && e.Shared {
		var o davstore.Object
		var alone bool
		o, alone, err = s.sharedEvent(ctx, e.Owner, id)
		e.collection = o.CollectionID
		switch {
		case err != nil:
		case !alone:
			err = errOthersTakePart
		case o.ETag != etag:
			// What was checked is not what would change.
			err = &calendar.Conflict{Current: &calendar.EventDetails{}} // filled in by checked
		}
	}
	if errors.Is(err, davstore.ErrNotFound) {
		err = &calendar.Conflict{}
	}
	return e, err
}

// checked goes through the answer to a change of a shared event. A conflict shows what the
// event is like now, which others may not see any more.
func (s *server) checked(ctx context.Context, e eventAccess, id int64, load func() (calendar.EventDetails, error), err error) error {
	var conflict *calendar.Conflict
	if !e.Shared || !errors.As(err, &conflict) || conflict.Current == nil {
		return err
	}
	_, alone, err := s.sharedEvent(ctx, e.Owner, id)
	if err == nil {
		var now calendar.EventDetails
		if now, err = load(); err == nil {
			now = forOthers(now, alone)
			return &calendar.Conflict{Current: &now}
		}
	}
	if errors.Is(err, davstore.ErrNotFound) {
		return &calendar.Conflict{}
	}
	return err
}

// moveTo asks about the collection that something moves to, which has to belong to the same
// user. From one user to another would be a copy that the first one does not know of.
func (s *server) moveTo(ctx context.Context, from access.Grant, kind access.Kind, id int64) error {
	if !from.Shared {
		_, err := s.may(ctx, access.Write, kind, id)
		return err
	}
	to, err := s.mayShared(ctx, access.Write, kind, id)
	if err == nil && to.Owner != from.Owner {
		err = errOnlyOwner
	}
	return err
}

func (s *server) recordEvent(ctx context.Context, e access.Grant, collection int64, action shares.Action) {
	s.record(ctx, e.Owner, shares.Target{Kind: shares.Calendar, ID: collection}, action, 1)
}

func (s *server) recordContact(ctx context.Context, c access.Grant, collection int64, action shares.Action) {
	s.record(ctx, c.Owner, shares.Target{Kind: shares.AddressBook, ID: collection}, action, 1)
}

// ownerState fills in whether the owner of a shared collection has to connect it again.
func (s *server) ownerState(o *davstore.Owner, kind *davstore.Kind) {
	if o != nil {
		o.Stopped = s.davStopped(o.AccountID, kind)
	}
}

func (s *server) davStopped(accountID int64, kind *davstore.Kind) bool {
	status := s.opts.DAVSync.Status(accountID, kind)
	return status != nil && status.State == davstore.Stopped
}

// forDAVReader takes out of an error what only concerns the owner.
func forDAVReader(g access.Grant, err error) error {
	return hideCause(g, err, davstore.ForOthers)
}

// ownerOfDeleted finds whose something is that the user wants to bring back. If it belongs to
// someone else, they still have to be allowed to write there.
func (s *server) ownerOfDeleted(ctx context.Context, editor interface {
	Deleted(userID int64, undo string) (owner, collectionID int64, ok bool)
}, kind access.Kind, undo string) (g access.Grant, collection int64, err error) {
	user := userID(ctx)
	owner, collection, ok := editor.Deleted(user, undo)
	if !ok || owner == user {
		return access.Grant{Owner: user, Level: access.Write}, collection, nil // Undo says if it is too late
	}
	g, err = s.mayShared(ctx, access.Write, kind, collection)
	return g, collection, err
}
