package server

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/emersion/go-imap/v2"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/connect"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
)

// maxActionIDs is how many messages can be changed with one request.
const maxActionIDs = 1000

type actionRequest struct {
	IDs       []int64         `json:"ids"`
	Action    mailsync.Action `json:"action"`
	MailboxID int64           `json:"mailboxId"` // only for move
	// AllowExpunge confirms the code othersDeleted.
	AllowExpunge bool `json:"allowExpunge"`
}

type actionResult struct {
	ID    int64  `json:"id"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
	// Code names errors the user can do something about: noArchive or
	// othersDeleted.
	Code string `json:"code,omitempty"`
	// MovedFrom is the folder to move the message to for undoing this. It is
	// missing if nothing was moved, or if that cannot be undone.
	MovedFrom int64 `json:"movedFrom,omitempty"`
}

func (s *server) messageActions(w http.ResponseWriter, r *http.Request) {
	var in actionRequest
	if err := readJSON(w, r, &in); err != nil || len(in.IDs) == 0 || len(in.IDs) > maxActionIDs {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	switch in.Action {
	case mailsync.Seen, mailsync.Unseen, mailsync.Flag, mailsync.Unflag,
		mailsync.Move, mailsync.Archive, mailsync.Trash, mailsync.Delete:
	default:
		writeError(w, http.StatusBadRequest, "unknown action")
		return
	}
	results, err := s.opts.Sync.Act(r.Context(), mailsync.Request{
		UserID: currentUser(r.Context()).ID, IDs: in.IDs, Action: in.Action, MailboxID: in.MailboxID, AllowExpunge: in.AllowExpunge,
	})
	if errors.Is(err, cache.ErrNotFound) {
		writeError(w, http.StatusNotFound, "This folder does not exist any more.")
		return
	}
	if err != nil {
		internalError(w, err)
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
	writeJSON(w, http.StatusOK, map[string]any{"results": out})
}

func explainAction(err error) (text, code string) {
	var others *mailsync.ErrOthersDeleted
	var connErr *connect.Error
	var refused *imap.Error
	switch {
	case errors.Is(err, mailsync.ErrGone):
		return "This message is no longer on the server.", ""
	case errors.Is(err, mailsync.ErrNoArchive):
		return "This account has no archive folder yet.", "noArchive"
	case errors.As(err, &others):
		return fmt.Sprintf("The server can only remove all messages marked as deleted at once, and this folder has %d more of them.", others.Count), "othersDeleted"
	case errors.Is(err, mailsync.ErrOtherAccount):
		return "Messages can only be moved within their account.", ""
	case errors.Is(err, mailsync.ErrNotInTrash):
		return "Only messages in the trash can be deleted for good.", ""
	case errors.Is(err, mailsync.ErrNotRemoved):
		return "The message was copied, but the server did not remove it from its old folder.", ""
	case errors.As(err, &connErr):
		return connErr.Message, ""
	case errors.As(err, &refused):
		return "The server refused: " + refused.Text, ""
	case errors.Is(err, accounts.ErrPasswordNeeded):
		return "The stored password cannot be read. Edit the account and enter it again.", ""
	}
	slog.Warn("message action failed", "err", err)
	return "The connection to the mail server failed.", ""
}

// setArchive picks the folder for archived messages. Without a mailbox, a new
// one is created.
func (s *server) setArchive(w http.ResponseWriter, r *http.Request) {
	var in struct {
		MailboxID int64 `json:"mailboxId"`
	}
	if err := readJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request")
		return
	}
	ctx, id := r.Context(), pathID(r)
	user := currentUser(ctx).ID
	_, err := s.opts.Accounts.Get(ctx, user, id)
	if err != nil {
		accountError(w, err)
		return
	}
	if in.MailboxID == 0 {
		err = s.opts.Sync.CreateArchive(ctx, user, id)
	} else {
		err = s.opts.Sync.SetArchive(ctx, user, id, in.MailboxID)
	}
	switch {
	case errors.Is(err, cache.ErrNotFound), errors.Is(err, mailsync.ErrOtherAccount):
		writeError(w, http.StatusNotFound, "This folder does not exist any more.")
	case errors.Is(err, mailsync.ErrHasRole):
		writeError(w, http.StatusBadRequest, "This folder has another purpose. Pick an ordinary one.")
	case err != nil:
		text, _ := explainAction(err)
		writeError(w, http.StatusBadGateway, text)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
