package server

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/emersion/go-imap/v2"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/connect"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/quote"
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

func (s *server) messageActions(w http.ResponseWriter, r *http.Request) {
	var in actionRequest
	if err := readJSON(w, r, &in); err != nil || len(in.IDs) == 0 || len(in.IDs) > maxActionIDs {
		fail(w, errBadRequest)
		return
	}
	switch in.Action {
	case mailsync.Seen, mailsync.Unseen, mailsync.Flag, mailsync.Unflag,
		mailsync.Move, mailsync.Archive, mailsync.Trash, mailsync.Delete:
	default:
		writeError(w, http.StatusBadRequest, phrase.Untranslated("unknown action"))
		return
	}
	results, err := s.opts.Sync.Act(r.Context(), mailsync.Request{
		UserID: userID(r), IDs: in.IDs, Action: in.Action, MailboxID: in.MailboxID, AllowExpunge: in.AllowExpunge,
	})
	if err != nil {
		fail(w, err)
		return
	}
	out := make([]actionResult, 0, len(results))
	for _, r := range results {
		a := actionResult{ID: r.ID, OK: r.Err == nil, MovedFrom: r.MovedFrom}
		if r.Err != nil {
			a.Error, a.Code = explainAction(r.Err)
		}
		out = append(out, a)
	}
	writeJSON(w, http.StatusOK, actionResults{out})
}

func explainAction(err error) (text phrase.Text, code actionCode) {
	var others *mailsync.ErrOthersDeleted
	var connErr *connect.Error
	var refused *imap.Error
	switch {
	case errors.Is(err, mailsync.ErrGone):
		return phrase.Gone.Say(), ""
	case errors.Is(err, mailsync.ErrNoArchive):
		return phrase.NoArchive.Say(), noArchive
	case errors.As(err, &others):
		return phrase.OthersDeleted.Say(strconv.Itoa(others.Count)), othersDeleted
	case errors.Is(err, mailsync.ErrOtherAccount):
		return phrase.OtherAccount.Say(), ""
	case errors.Is(err, mailsync.ErrNotInTrash):
		return phrase.NotInTrash.Say(), ""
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
func (s *server) setArchive(w http.ResponseWriter, r *http.Request) {
	var in archiveFolder
	if err := readJSON(w, r, &in); err != nil {
		fail(w, errBadRequest)
		return
	}
	ctx, id := r.Context(), pathID(r)
	user := userID(r)
	_, err := s.opts.Accounts.Get(ctx, user, id)
	if err != nil {
		fail(w, err)
		return
	}
	if in.MailboxID == 0 {
		err = s.opts.Sync.CreateArchive(ctx, user, id)
	} else {
		err = s.opts.Sync.SetArchive(ctx, user, id, in.MailboxID)
	}
	switch {
	case errors.Is(err, cache.ErrNoFolder), errors.Is(err, mailsync.ErrOtherAccount):
		writeError(w, http.StatusNotFound, phrase.NoFolder.Say())
	case errors.Is(err, mailsync.ErrHasRole):
		writeError(w, http.StatusBadRequest, phrase.FolderHasRole.Say())
	case err != nil:
		text, _ := explainAction(err)
		writeError(w, http.StatusBadGateway, text)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
