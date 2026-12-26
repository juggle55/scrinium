package server

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/mail/cache"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
)

// This file is what differs for mail that belongs to someone else.

// undoTime is how long someone can take back what they have moved in a folder of
// someone else.
const undoTime = 10 * time.Minute

// moves remembers what users have moved out of folders of others. What they delete or
// archive goes to folders that they may not have, so without this, they could not take it back.
// It is only in memory, and allows nothing but the way back.
type moves struct {
	mu  sync.Mutex
	all map[movedMessage]move
}

type movedMessage struct{ userID, id int64 }

type move struct {
	owner, from, to int64 // folders
	at              time.Time
}

// remember notes where messages were, and where they are now.
func (m *moves) remember(userID, owner int64, before, after []cache.Location) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for key, x := range m.all {
		if time.Since(x.at) > undoTime {
			delete(m.all, key)
		}
	}
	from := map[int64]int64{}
	for _, l := range before {
		from[l.ID] = l.MailboxID
	}
	for _, l := range after {
		if was := from[l.ID]; was != 0 && was != l.MailboxID {
			if m.all == nil {
				m.all = map[movedMessage]move{}
			}
			m.all[movedMessage{userID, l.ID}] = move{owner, was, l.MailboxID, time.Now()}
		}
	}
}

// back returns those of the messages that a user has moved out of a folder a moment ago,
// with where they went.
func (m *moves) back(userID, owner, mailboxID int64, ids []int64) map[int64]int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	found := map[int64]int64{}
	for _, id := range ids {
		if x, ok := m.all[movedMessage{userID, id}]; ok && x.owner == owner && x.from == mailboxID && time.Since(x.at) <= undoTime {
			found[id] = x.to
		}
	}
	return found
}

func (m *moves) forget(userID int64, ids []int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, id := range ids {
		delete(m.all, movedMessage{userID, id})
	}
}

// movedBack returns those of the messages that the user takes back to a folder of someone else. It
// has to be asked before whether they may write there. A message that is somewhere else by
// now is not one of them: the owner has decided about it.
func (s *server) movedBack(ctx context.Context, target access.Grant, mailboxID int64, ids []int64) (map[int64]bool, error) {
	if !target.Shared {
		return nil, nil
	}
	to := s.moves.back(userID(ctx), target.Owner, mailboxID, ids)
	if len(to) == 0 {
		return nil, nil
	}
	now, err := s.opts.Mail.LocateAll(ctx, target.Owner, ids)
	back := map[int64]bool{}
	for _, l := range now {
		if to[l.ID] == l.MailboxID && l.MailboxID != 0 {
			back[l.ID] = true
		}
	}
	return back, err
}

// changeShared changes messages of someone else, and tells the owner. back means that the user
// takes something back.
func (s *server) changeShared(ctx context.Context, r mailsync.Request, back bool) ([]mailsync.Result, error) {
	before, err := s.opts.Mail.LocateAll(ctx, r.UserID, r.IDs)
	if err != nil {
		return nil, err
	}
	owner := access.Grant{Owner: r.UserID, Shared: true}
	r.ActorID = userID(ctx)
	r.AllowExpunge = false // what else the owner has marked as deleted is not for others to remove
	done, err := s.opts.Sync.Act(ctx, r)
	if err != nil {
		return nil, forReader(owner, err)
	}
	var moved []int64
	for i, x := range done {
		done[i].Err = forReader(owner, x.Err)
		if x.MovedFrom != 0 {
			moved = append(moved, x.ID)
		}
	}
	s.recordActions(ctx, r, before, done, back)
	if back {
		s.moves.forget(r.ActorID, moved)
	} else if len(moved) > 0 {
		after, err := s.opts.Mail.LocateAll(context.WithoutCancel(ctx), r.UserID, moved)
		if err != nil {
			return nil, err
		}
		s.moves.remember(r.ActorID, r.UserID, before, after)
	}
	return done, nil
}

// forReader takes out of an error what only concerns the owner.
func forReader(g access.Grant, err error) error { return hideCause(g, err, mailsync.ForOthers) }

// hideCause runs hide on an error about something shared. Whoever runs Scrinium finds the cause
// in its log.
func hideCause(g access.Grant, err error, hide func(error) error) error {
	if err == nil || !g.Shared {
		return err
	}
	hidden := hide(err)
	if hidden != err { //nolint:errorlint // whether it is the same one
		slog.Warn("something shared does not work", "owner", g.Owner, "err", err)
	}
	return hidden
}
