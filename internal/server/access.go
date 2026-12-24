package server

import (
	"context"
	"errors"
	"net/http"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/send"
	"github.com/juggle55/scrinium/internal/push"
)

// absent has the errors for ids that do not exist, by kind. They are the ones of
// the packages that would look for them, so that nobody can tell the difference
// between nothing and something of someone else.
var absent = map[access.Kind]error{
	access.Account: accounts.ErrNotFound,
	access.Mailbox: cache.ErrNoFolder,
	access.Message: cache.ErrNotFound,

	access.Sender:   accounts.ErrNoSender,
	access.Draft:    send.ErrNotFound,
	access.Upload:   send.ErrNotFound,
	access.Outgoing: send.ErrNotFound,

	access.Calendar: davstore.ErrNoCollection,
	access.Event:    davstore.ErrNotFound,

	access.Collection:  davstore.ErrNoCollection,
	access.AddressBook: davstore.ErrNoCollection,
	access.Contact:     davstore.ErrNotFound,

	access.Device:  push.ErrNoDevice,
	access.Session: auth.ErrNoLogin,
	access.Passkey: auth.ErrNoPasskey,
}

// may asks whether the user may do something with an id that came from the
// browser. Every handler that takes one has to ask first, and to go on with the
// owner in the answer, not with the user.
func (s *server) may(r *http.Request, need access.Level, kind access.Kind, id int64) (access.Grant, error) {
	return s.mayUser(r.Context(), userID(r), need, kind, id)
}

func (s *server) mayUser(ctx context.Context, userID int64, need access.Level, kind access.Kind, id int64) (access.Grant, error) {
	g, err := s.access.Ask(ctx, userID, need, kind, id)
	if errors.Is(err, access.ErrNothing) {
		err = absent[kind]
	}
	return g, err
}

// orNone is for an id that a request can do without, such as an address that was
// removed meanwhile. It returns 0 if the user may not do that with it.
func (s *server) orNone(r *http.Request, need access.Level, kind access.Kind, id int64) (int64, error) {
	if id == 0 {
		return 0, nil
	}
	_, err := s.access.Ask(r.Context(), userID(r), need, kind, id)
	if errors.Is(err, access.ErrNothing) || errors.Is(err, access.ErrReadOnly) {
		return 0, nil
	}
	return id, err
}
