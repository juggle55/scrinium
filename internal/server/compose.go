package server

import (
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/mail/send"
)

const (
	maxDraftJSON = 10 << 20 // more than the text itself, because of escaping
	suggestions  = 8
)

func (s *server) listDrafts(w http.ResponseWriter, r *http.Request) {
	list, err := s.opts.Send.Drafts(r.Context(), currentUser(r.Context()).ID)
	respond(w, http.StatusOK, list, err)
}

// createDraft starts a message: a new one, or one that answers or forwards
// messageId.
func (s *server) createDraft(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AccountID int64  `json:"accountId"` // for a new message
		Mode      string `json:"mode"`      // new, reply, replyAll or forward
		MessageID int64  `json:"messageId"`
	}
	if err := readJSON(w, r, &req); err != nil {
		sendError(w, err)
		return
	}
	userID := currentUser(r.Context()).ID
	var o mime.Outgoing
	switch req.Mode {
	case "", "new":
	case "reply", "replyAll", "forward":
		l, m, err := s.openMessageID(r, req.MessageID)
		if err != nil {
			messageError(w, err)
			return
		}
		req.AccountID = l.AccountID
		if req.Mode == "forward" {
			o = mime.Forward(m)
			break
		}
		accounts, err := s.opts.Accounts.List(r.Context(), userID)
		if err != nil {
			internalError(w, err)
			return
		}
		var own []string
		for _, a := range accounts {
			own = append(own, a.Email)
		}
		o = mime.Reply(m, req.Mode == "replyAll", own)
	default:
		sendError(w, errBadRequest)
		return
	}
	d, err := s.opts.Send.CreateDraft(r.Context(), userID, req.AccountID, o)
	respond(w, http.StatusCreated, d, err)
}

func (s *server) getDraft(w http.ResponseWriter, r *http.Request) {
	d, err := s.opts.Send.Draft(r.Context(), currentUser(r.Context()).ID, pathID(r))
	respond(w, http.StatusOK, d, err)
}

func (s *server) updateDraft(w http.ResponseWriter, r *http.Request) {
	var c send.Content
	err := readLargeJSON(w, r, &c, maxDraftJSON)
	if err == nil {
		err = s.opts.Send.UpdateDraft(r.Context(), currentUser(r.Context()).ID, pathID(r), c)
	}
	respond(w, http.StatusNoContent, nil, err)
}

func (s *server) deleteDraft(w http.ResponseWriter, r *http.Request) {
	err := s.opts.Send.DeleteDraft(r.Context(), currentUser(r.Context()).ID, pathID(r))
	respond(w, http.StatusNoContent, nil, err)
}

// upload attaches a file to a draft. The form has the field "draftId",
// followed by the file as "file".
func (s *server) upload(w http.ResponseWriter, r *http.Request) {
	limit := s.opts.Send.MaxUpload()
	r.Body = http.MaxBytesReader(w, r.Body, limit+64<<10)
	a, draftID, err := readUpload(r, limit)
	if err != nil {
		sendError(w, err)
		return
	}
	u, err := s.opts.Send.AddUpload(r.Context(), currentUser(r.Context()).ID, draftID, a)
	respond(w, http.StatusCreated, u, err)
}

func readUpload(r *http.Request, limit int64) (a mime.Attachment, draftID int64, err error) {
	form, err := r.MultipartReader()
	if err != nil {
		return a, 0, errBadRequest
	}
	field, err := form.NextPart()
	if err != nil || field.FormName() != "draftId" {
		return a, 0, errBadRequest
	}
	text, err := io.ReadAll(io.LimitReader(field, 20))
	if err != nil {
		return a, 0, errBadRequest
	}
	if draftID, err = strconv.ParseInt(string(text), 10, 64); err != nil {
		return a, 0, errBadRequest
	}
	file, err := form.NextPart()
	if err != nil || file.FormName() != "file" {
		return a, 0, errBadRequest
	}
	a.Name, a.Type = file.FileName(), file.Header.Get("Content-Type")
	a.Data, err = io.ReadAll(io.LimitReader(file, limit+1))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) || int64(len(a.Data)) > limit {
		return a, 0, send.ErrTooLarge
	} else if err != nil {
		return a, 0, errBadRequest // the upload was interrupted
	}
	return a, draftID, nil
}

func (s *server) deleteUpload(w http.ResponseWriter, r *http.Request) {
	err := s.opts.Send.DeleteUpload(r.Context(), currentUser(r.Context()).ID, pathID(r))
	respond(w, http.StatusNoContent, nil, err)
}

// sendMessage puts a draft into the outbox. It is sent in the background.
func (s *server) sendMessage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DraftID int64 `json:"draftId"`
	}
	if err := readJSON(w, r, &req); err != nil {
		sendError(w, err)
		return
	}
	id, err := s.opts.Send.Queue(r.Context(), currentUser(r.Context()).ID, req.DraftID)
	respond(w, http.StatusAccepted, map[string]int64{"outboxId": id}, err)
}

func (s *server) listOutbox(w http.ResponseWriter, r *http.Request) {
	list, err := s.opts.Send.Outbox(r.Context(), currentUser(r.Context()).ID)
	respond(w, http.StatusOK, list, err)
}

func (s *server) retryOutbox(w http.ResponseWriter, r *http.Request) {
	err := s.opts.Send.Retry(r.Context(), currentUser(r.Context()).ID, pathID(r))
	respond(w, http.StatusNoContent, nil, err)
}

// editOutbox takes a message back and returns the id of its draft.
func (s *server) editOutbox(w http.ResponseWriter, r *http.Request) {
	id, err := s.opts.Send.Edit(r.Context(), currentUser(r.Context()).ID, pathID(r))
	respond(w, http.StatusOK, map[string]int64{"draftId": id}, err)
}

func (s *server) discardOutbox(w http.ResponseWriter, r *http.Request) {
	err := s.opts.Send.Discard(r.Context(), currentUser(r.Context()).ID, pathID(r))
	respond(w, http.StatusNoContent, nil, err)
}

func (s *server) suggestAddresses(w http.ResponseWriter, r *http.Request) {
	list, err := s.opts.Mail.Suggest(r.Context(), currentUser(r.Context()).ID, r.URL.Query().Get("q"), suggestions)
	respond(w, http.StatusOK, list, err)
}

// pathID returns the id in the path, or 0, which belongs to nothing.
func pathID(r *http.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id
}

func respond(w http.ResponseWriter, status int, v any, err error) {
	switch {
	case err != nil:
		sendError(w, err)
	case status == http.StatusNoContent:
		w.WriteHeader(status)
	default:
		writeJSON(w, status, v)
	}
}

func sendError(w http.ResponseWriter, err error) {
	var invalid *send.InvalidError
	switch {
	case errors.Is(err, send.ErrNotFound):
		writeError(w, http.StatusNotFound, "This message does not exist any more. It may have been sent or discarded.")
	case errors.Is(err, send.ErrBusy):
		writeError(w, http.StatusConflict, "This message is being sent right now.")
	case errors.Is(err, send.ErrTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "The attachments of this message are too large.")
	case errors.As(err, &invalid):
		writeError(w, http.StatusBadRequest, invalid.Reason)
	case errors.Is(err, errBadRequest):
		writeError(w, http.StatusBadRequest, "invalid request")
	default:
		internalError(w, err)
	}
}
