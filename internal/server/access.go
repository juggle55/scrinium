package server

import (
	"context"
	"errors"
	"net/http"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/mail/cache"
)

// absent has the errors for ids that do not exist, by kind. They are the ones of
// the packages that would look for them, so that nobody can tell the difference
// between nothing and something of someone else.
var absent = map[access.Kind]error{
	access.Account: accounts.ErrNotFound,
	access.Mailbox: cache.ErrNoFolder,
	access.Message: cache.ErrNotFound,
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
