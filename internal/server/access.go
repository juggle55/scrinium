package server

import (
	"context"
	"errors"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/pgp"
	"github.com/juggle55/scrinium/internal/mail/send"
	"github.com/juggle55/scrinium/internal/mail/tags"
	"github.com/juggle55/scrinium/internal/mail/templates"
	"github.com/juggle55/scrinium/internal/push"
	"github.com/juggle55/scrinium/internal/shares"
)

// absent has the errors for ids that do not exist, by kind. They are the ones of
// the packages that would look for them, so that nobody can tell the difference
// between nothing and something of someone else.
var absent = map[access.Kind]error{
	access.Account:        accounts.ErrNotFound,
	access.Mail:           accounts.ErrNotFound,
	access.CalendarServer: accounts.ErrNotFound,
	access.Mailbox:        cache.ErrNoFolder,
	access.Message:        cache.ErrNotFound,

	access.Sender:   accounts.ErrNoSender,
	access.Draft:    send.ErrNotFound,
	access.Upload:   send.ErrNotFound,
	access.Template: templates.ErrNotFound,
	access.Tag:      tags.ErrNotFound,
	access.OwnKey:   pgp.ErrNotFound,
	access.OtherKey: pgp.ErrNotFound,
	access.Outgoing: send.ErrNotFound,

	access.Calendar: davstore.ErrNoCollection,
	access.Event:    davstore.ErrNotFound,
	access.Task:     davstore.ErrNotFound,

	access.AddressBook:  davstore.ErrNoCollection,
	access.Contact:      davstore.ErrNotFound,
	access.ContactGroup: errNoGroup,

	access.Collection:         davstore.ErrNoCollection,
	access.CollectionSettings: davstore.ErrNoCollection,

	access.Received:   shares.ErrNoShare,
	access.EndedShare: shares.ErrNoShare,

	access.Device:  push.ErrNoDevice,
	access.Session: auth.ErrNoLogin,
	access.Passkey: auth.ErrNoPasskey,
}

// closed has the errors for what can only be read, in the same way. They say what it
// is, and where the user can change that.
var closed = map[access.Kind]error{
	access.Mail:           accounts.ErrReadOnly,
	access.CalendarServer: accounts.ErrReadOnly,
	access.Mailbox:        accounts.ErrReadOnly,
	access.Message:        accounts.ErrReadOnly,
	access.Sender:         accounts.ErrReadOnly,

	access.Calendar:     davstore.ErrReadOnly,
	access.Event:        davstore.ErrReadOnly,
	access.Task:         davstore.ErrReadOnly,
	access.AddressBook:  davstore.ErrReadOnly,
	access.Contact:      davstore.ErrReadOnly,
	access.ContactGroup: davstore.ErrReadOnly,
	access.Collection:   davstore.ErrReadOnly,
}

// errOnlyOwner means that something is shared with the user, and that this is not part of
// what others can do with it.
var errOnlyOwner = errors.New("only the owner can do that")

// may asks whether the user may do something with an id that came from the
// browser. Every handler that takes one has to ask first, and to go on with the
// owner in the answer, not with the user.
//
// It refuses what others share. A handler that is also for that asks mayShared, and has
// to see to it that nothing shows which was not shared, and that nothing happens in the
// owner's name but the change itself.
func (s *server) may(ctx context.Context, need access.Level, kind access.Kind, id int64) (access.Grant, error) {
	return s.mayUser(ctx, userID(ctx), need, kind, id)
}

func (s *server) mayUser(ctx context.Context, userID int64, need access.Level, kind access.Kind, id int64) (access.Grant, error) {
	g, err := s.ask(ctx, userID, need, kind, id)
	if err == nil && g.Shared {
		return access.Grant{}, errOnlyOwner
	}
	return g, err
}

// mayShared is may, also for what others share with the user. See there.
func (s *server) mayShared(ctx context.Context, need access.Level, kind access.Kind, id int64) (access.Grant, error) {
	return s.ask(ctx, userID(ctx), need, kind, id)
}

func (s *server) ask(ctx context.Context, userID int64, need access.Level, kind access.Kind, id int64) (access.Grant, error) {
	g, err := s.access.Ask(ctx, userID, need, kind, id)
	switch {
	case errors.Is(err, access.ErrNothing):
		err = absent[kind]
	case errors.Is(err, access.ErrSharedToRead): // the words for the user's own things would lead to the settings
	case errors.Is(err, access.ErrReadOnly) && closed[kind] != nil:
		err = closed[kind]
	}
	return g, err
}

// orNone is for an id that a request can do without, such as an address that was
// removed meanwhile. It returns 0 if the user may not do that with it, and for what
// others share: all of these are about writing and sending in one's own name.
func (s *server) orNone(ctx context.Context, need access.Level, kind access.Kind, id int64) (int64, error) {
	if id == 0 {
		return 0, nil
	}
	g, err := s.access.Ask(ctx, userID(ctx), need, kind, id)
	if errors.Is(err, access.ErrNothing) || errors.Is(err, access.ErrReadOnly) || g.Shared {
		return 0, nil
	}
	return id, err
}
