package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/emersion/go-imap/v2"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/connect"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/quote"
	"github.com/juggle55/scrinium/internal/shares"
)

// maxActionIDs is how many messages can be changed with one request.
const maxActionIDs = 1000

// actionRequest changes up to 1000 messages.
type actionRequest struct {
	IDs       []int64         `json:"ids"`
	Action    mailsync.Action `json:"action"`
	MailboxID int64           `json:"mailboxId,omitempty"` // only for move
	// AllowExpunge confirms the code othersDeleted.
	AllowExpunge bool `json:"allowExpunge,omitempty"`
}

type actionResult struct {
	ID    int64       `json:"id"`
	OK    bool        `json:"ok"`
	Error phrase.Text `json:"error,omitempty"`
	// Code names errors the user can do something about.
	Code actionCode `json:"code,omitempty"`
	// MovedFrom is the folder to move the message to for undoing this. It is
	// missing if nothing was moved, or if that cannot be undone.
	MovedFrom int64 `json:"movedFrom,omitempty"`
}

type actionCode string

const (
	noArchive     actionCode = "noArchive"     // the user has to pick a folder
	othersDeleted actionCode = "othersDeleted" // allowing it deletes others, too
)

type actionResults struct {
	Results []actionResult `json:"results"`
}

// messageActions changes messages. Each has its own result.
func (s *server) messageActions(ctx context.Context, in with[actionRequest]) (actionResults, error) {
	if len(in.Body.IDs) == 0 || len(in.Body.IDs) > maxActionIDs {
		return actionResults{}, errBadRequest
	}
	switch in.Body.Action {
	case mailsync.Seen, mailsync.Unseen, mailsync.Flag, mailsync.Unflag,
		mailsync.Move, mailsync.Archive, mailsync.Junk, mailsync.Trash, mailsync.Delete:
	default:
		return actionResults{}, invalid.New(phrase.Untranslated("unknown action"))
	}
	results, err := s.act(ctx, in.Body)
	if err != nil {
		return actionResults{}, err
	}
	out := make([]actionResult, 0, len(results))
	for _, r := range results {
		a := actionResult{ID: r.ID, OK: r.Err == nil, MovedFrom: r.MovedFrom}
		if r.Err != nil {
			a.Error, a.Code = explainAction(r.Err)
		}
		out = append(out, a)
	}
	return actionResults{out}, nil
}

// act changes the messages for their owners. There is a result for every id.
func (s *server) act(ctx context.Context, in actionRequest) ([]mailsync.Result, error) {
	var target access.Grant
	if in.Action == mailsync.Move {
		var err error
		if target, err = s.mayShared(ctx, access.Write, access.Mailbox, in.MailboxID); err != nil {
			return nil, err
		}
	}
	grants, err := s.access.Each(ctx, userID(ctx), access.Message, in.IDs)
	if err != nil {
		return nil, err
	}
	results := map[int64]mailsync.Result{}
	shared := map[int64]bool{} // owners who are someone else
	byOwner := map[int64][]int64{}
	readOnly := map[int64][]int64{} // the same for what is only marked here
	for _, id := range in.IDs {
		switch g := grants[id]; {
		case g.Level == access.Nothing:
			results[id] = mailsync.Result{ID: id, Err: mailsync.ErrGone}
		case g.Level < access.Write && (in.Action == mailsync.Seen || in.Action == mailsync.Unseen):
			readOnly[g.Owner] = append(readOnly[g.Owner], id)
		case g.Level < access.Write && g.Shared:
			results[id] = mailsync.Result{ID: id, Err: access.ErrSharedToRead}
		case g.Level < access.Write:
			results[id] = mailsync.Result{ID: id, Err: accounts.ErrReadOnly}
		case in.Action == mailsync.Move && g.Owner != target.Owner:
			results[id] = mailsync.Result{ID: id, Err: mailsync.ErrOtherAccount}
		default:
			byOwner[g.Owner] = append(byOwner[g.Owner], id)
			shared[g.Owner] = g.Shared
		}
	}
	for owner, ids := range readOnly {
		done, err := s.opts.Sync.MarkHere(ctx, owner, userID(ctx), ids, in.Action == mailsync.Seen)
		if err != nil {
			return nil, err
		}
		for _, result := range done {
			results[result.ID] = result
		}
	}
	for owner, ids := range byOwner {
		var before []cache.Location
		if shared[owner] {
			if before, err = s.opts.Mail.LocateAll(ctx, owner, ids); err != nil {
				return nil, err
			}
		}
		done, err := s.opts.Sync.Act(ctx, mailsync.Request{
			UserID: owner, IDs: ids, Action: in.Action, MailboxID: in.MailboxID,
			// What else the owner has marked as deleted is not for others to remove.
			AllowExpunge: in.AllowExpunge && !shared[owner],
		})
		if err != nil {
			return nil, err
		}
		s.recordActions(ctx, owner, in.Action, before, done)
		for _, result := range done {
			results[result.ID] = result
		}
	}
	out := make([]mailsync.Result, len(in.IDs))
	for i, id := range in.IDs {
		out[i] = results[id]
	}
	return out, nil
}

// recordActions tells the owner what someone else has done, for each folder.
func (s *server) recordActions(ctx context.Context, owner int64, action mailsync.Action, before []cache.Location, done []mailsync.Result) {
	worked := map[int64]bool{}
	for _, r := range done {
		worked[r.ID] = r.Err == nil
	}
	count := map[int64]int{}
	for _, l := range before {
		if worked[l.ID] {
			count[l.MailboxID]++
		}
	}
	for mailbox, n := range count {
		s.record(ctx, owner, shares.Target{Kind: shares.Mailbox, ID: mailbox}, shares.Action(action), n)
	}
}

func explainAction(err error) (text phrase.Text, code actionCode) {
	var others *mailsync.ErrOthersDeleted
	var connErr *connect.Error
	var refused *imap.Error
	switch {
	case errors.Is(err, mailsync.ErrGone):
		return phrase.Gone.Say(), ""
	case errors.Is(err, access.ErrSharedToRead):
		return phrase.OnlyReading.Say(), ""
	case errors.Is(err, mailsync.ErrNoArchive):
		return phrase.NoArchive.Say(), noArchive
	case errors.As(err, &others):
		return phrase.OthersDeleted.Say(strconv.Itoa(others.Count)), othersDeleted
	case errors.Is(err, mailsync.ErrOtherAccount):
		return phrase.OtherAccount.Say(), ""
	case errors.Is(err, mailsync.ErrNotInTrash):
		return phrase.NotInTrash.Say(), ""
	case errors.Is(err, mailsync.ErrReadElsewhere):
		return phrase.ReadElsewhere.Say(), ""
	case errors.Is(err, mailsync.ErrNotRemoved):
		return phrase.NotRemoved.Say(), ""
	case errors.As(err, &connErr):
		return connErr.Message, ""
	case errors.As(err, &refused):
		return phrase.ActionRefused.Say(quote.Line(refused.Text)), ""
	case accounts.Explain(err) != nil:
		return accounts.Explain(err), ""
	}
	slog.Warn("message action failed", "err", err)
	return phrase.MailServerFailed.Say(), ""
}

// archiveFolder is where archived messages go. Without a mailbox, a new one is
// created.
type archiveFolder struct {
	MailboxID int64 `json:"mailboxId,omitempty"`
}

// setArchive picks the folder for archived messages.
func (s *server) setArchive(ctx context.Context, in byIDWith[archiveFolder]) error {
	account, err := s.may(ctx, access.Write, access.Mail, in.ID)
	if err != nil {
		return err
	}
	if in.Body.MailboxID == 0 {
		err = s.opts.Sync.CreateArchive(ctx, account.Owner, in.ID)
	} else if _, err = s.may(ctx, access.Write, access.Mailbox, in.Body.MailboxID); err == nil {
		err = s.opts.Sync.SetArchive(ctx, account.Owner, in.ID, in.Body.MailboxID)
	}
	switch {
	case errors.Is(err, mailsync.ErrOtherAccount):
		return cache.ErrNoFolder
	case errors.Is(err, mailsync.ErrHasRole):
		return invalid.New(phrase.FolderHasRole.Say())
	case errors.Is(err, errOnlyOwner), errors.Is(err, access.ErrReadOnly):
		return err
	case err != nil && !errors.Is(err, cache.ErrNoFolder) && !errors.Is(err, accounts.ErrReadOnly):
		text, _ := explainAction(err)
		return refuse(http.StatusBadGateway, text)
	}
	return err
}
