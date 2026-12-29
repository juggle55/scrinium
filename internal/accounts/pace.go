package accounts

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"github.com/juggle55/scrinium/internal/accounts/queries"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/pace"
	"github.com/juggle55/scrinium/internal/phrase"
)

// What counts if nobody can say what was chosen. The same as in the database.
const (
	usualFolders = 5
	usualDAV     = 2
)

// Pace is how often Scrinium looks at one account, in minutes. 0 is as for all accounts of the user.
type Pace struct {
	SyncFoldersMinutes int `json:"syncFoldersMinutes"` // the folders of the mail, but the inbox
	SyncDAVMinutes     int `json:"syncDavMinutes"`     // calendars, contacts and tasks
}

// SetMinPace says which of pace.Choices is the shortest that anyone can have, before anything else is done
// with the Store.
func (s *Store) SetMinPace(minutes int) { s.minPace = minutes }

// MinPace returns it.
func (s *Store) MinPace() int { return max(1, s.minPace) }

// AllowedPace reports whether a user can choose this now.
func (s *Store) AllowedPace(minutes int) bool {
	return minutes >= s.MinPace() && pace.Known(minutes)
}

// SetPace stores how often to look at an account of a user.
func (s *Store) SetPace(ctx context.Context, userID, id int64, p Pace) error {
	was, err := s.q.Pace(ctx, queries.PaceParams{ID: id, UserID: userID})
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	// What was chosen before the administrator has set another limit can stay.
	for _, c := range [][2]int{{p.SyncFoldersMinutes, was.SyncFoldersMinutes}, {p.SyncDAVMinutes, was.SyncDavMinutes}} {
		if c[0] != 0 && c[0] != c[1] && !s.AllowedPace(c[0]) {
			return invalid.New(phrase.BadRequest.Say())
		}
	}
	return s.q.SetPace(ctx, queries.SetPaceParams{SyncFoldersMinutes: p.SyncFoldersMinutes, SyncDavMinutes: p.SyncDAVMinutes, ID: id, UserID: userID})
}

// Rounds is how long to wait between two looks at an account.
type Rounds struct {
	Folders time.Duration
	// Inbox is for servers that cannot say by themselves that there is new mail.
	Inbox time.Duration
	DAV   time.Duration
}

// RoundsOf returns what was chosen for an account, or else for all of the user, but never less than the
// administrator allows.
func (s *Store) RoundsOf(ctx context.Context, id int64) Rounds {
	p, err := s.q.RoundsOf(ctx, id)
	if err != nil {
		if ctx.Err() == nil {
			slog.Error("cannot read how often to look at an account", "account", id, "err", err)
		}
		p = queries.RoundsOfRow{Folders: usualFolders, Dav: usualDAV}
	}
	inbox := p.Folders
	if inbox <= usualFolders {
		inbox = 1 // new mail should not have to wait, unless someone wants to spare the server
	}
	minutes := func(n int64) time.Duration { return time.Duration(max(int64(s.MinPace()), n)) * s.Minute }
	return Rounds{minutes(p.Folders), minutes(inbox), minutes(p.Dav)}
}
