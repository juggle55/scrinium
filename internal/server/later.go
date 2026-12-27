package server

import (
	"context"
	"errors"
	"net/http"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/mail/later"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
	"github.com/juggle55/scrinium/internal/phrase"
)

// listLater has what the user has put away, and their messages that wait for an answer.
func (s *server) listLater(ctx context.Context, _ none) (later.List, error) {
	return s.opts.Later.List(ctx, userID(ctx))
}

// laterRequest puts up to 1000 messages away until a time (RFC 3339), or gives those that are away
// another one.
type laterRequest struct {
	IDs []int64 `json:"ids"`
	At  string  `json:"at"`
}

// putAway moves messages to the folder for later. Each has its own result, and is taken back by
// moving it to where it was. That is only for the user's own accounts.
func (s *server) putAway(ctx context.Context, in with[laterRequest]) (actionResults, error) {
	if len(in.Body.IDs) == 0 || len(in.Body.IDs) > maxActionIDs {
		return actionResults{}, errBadRequest
	}
	at, err := sendTime(in.Body.At)
	if err != nil {
		return actionResults{}, err
	}
	grants, err := s.access.Each(ctx, userID(ctx), access.Message, in.Body.IDs)
	if err != nil {
		return actionResults{}, err
	}
	results := map[int64]mailsync.Result{}
	var ids []int64
	for _, id := range in.Body.IDs {
		switch g := grants[id]; {
		case g.Level == access.Nothing:
			results[id] = mailsync.Result{ID: id, Err: mailsync.ErrGone}
		case g.Shared:
			results[id] = mailsync.Result{ID: id, Err: errOnlyOwner}
		case g.Level < access.Write:
			results[id] = mailsync.Result{ID: id, Err: accounts.ErrReadOnly}
		default:
			ids = append(ids, id)
		}
	}
	if len(ids) > 0 {
		done, err := s.opts.Later.PutAway(ctx, userID(ctx), ids, at)
		if err != nil {
			return actionResults{}, laterError(err)
		}
		for _, r := range done {
			results[r.ID] = r
		}
	}
	list := make([]mailsync.Result, 0, len(in.Body.IDs))
	for _, id := range in.Body.IDs {
		list = append(list, results[id])
	}
	return explainResults(list), nil
}

// awaitRequest says when to remind the user if nobody has answered (RFC 3339).
type awaitRequest struct {
	At string `json:"at"`
}

// awaitAnswer reminds the user of a message that they have sent, unless someone answers it.
func (s *server) awaitAnswer(ctx context.Context, in byIDWith[awaitRequest]) error {
	g, err := s.may(ctx, access.Write, access.Message, in.ID)
	if err != nil {
		return err
	}
	at, err := sendTime(in.Body.At)
	if err != nil {
		return err
	}
	return laterError(s.opts.Later.Await(ctx, g.Owner, in.ID, at))
}

// endAwait stops waiting for an answer.
func (s *server) endAwait(ctx context.Context, in byID) error {
	g, err := s.may(ctx, access.Write, access.Message, in.ID)
	if err != nil {
		return err
	}
	return s.opts.Later.EndAwait(ctx, g.Owner, in.ID)
}

func laterError(err error) error {
	switch {
	case errors.Is(err, later.ErrAnswered):
		return refuse(http.StatusConflict, phrase.AlreadyAnswered.Say())
	case errors.Is(err, later.ErrNotSent):
		return refuse(http.StatusBadRequest, phrase.NotSentByUser.Say())
	case errors.Is(err, later.ErrDraft):
		return errBadRequest
	}
	return err
}
