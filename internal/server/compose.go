package server

import (
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/locale"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/mail/rich"
	"github.com/juggle55/scrinium/internal/mail/send"
	"github.com/juggle55/scrinium/internal/phrase"
)

const (
	maxDraftJSON = 10 << 20 // more than the text itself, because of escaping
	suggestions  = 8
)

func (s *server) listDrafts(w http.ResponseWriter, r *http.Request) {
	list, err := s.opts.Send.Drafts(r.Context(), userID(r))
	respond(w, http.StatusOK, list, err)
}

// newDraft is how a message starts.
type newDraft struct {
	Mode      draftMode `json:"mode"`
	AccountID int64     `json:"accountId,omitempty"` // for a new message, which comes from its default address
	MessageID int64     `json:"messageId,omitempty"` // to answer or forward
	// Language is for the line above the quoted message, English by default.
	Language auth.Language `json:"language,omitempty"`
}

type draftMode string

const (
	modeNew      draftMode = "new"
	modeReply    draftMode = "reply"
	modeReplyAll draftMode = "replyAll"
	modeForward  draftMode = "forward"
)

// createDraft starts a message: a new one, or one that answers or forwards
// another.
func (s *server) createDraft(w http.ResponseWriter, r *http.Request) {
	var req newDraft
	if err := readJSON(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	list, err := s.opts.Accounts.List(r.Context(), userID(r))
	if err != nil {
		fail(w, err)
		return
	}
	account := func(id int64) accounts.Account {
		i := slices.IndexFunc(list, func(a accounts.Account) bool { return a.ID == id })
		if i < 0 {
			return accounts.Account{}
		}
		return list[i]
	}
	var o mime.Outgoing
	var from accounts.Sender
	switch req.Mode {
	case "", modeNew:
		from = account(req.AccountID).DefaultSender()
	case modeReply, modeReplyAll, modeForward:
		l, m, err := s.openMessageID(r, req.MessageID)
		if err != nil {
			messageError(w, err)
			return
		}
		from = account(l.AccountID).SenderFor(m)
		language := locale.In(string(req.Language))
		if req.Mode == modeForward {
			o = mime.Forward(m, language)
			break
		}
		var own []string
		for _, a := range list {
			for _, sender := range a.Senders {
				own = append(own, sender.Address)
			}
		}
		o = mime.Reply(m, req.Mode == modeReplyAll, own, language)
	default:
		fail(w, errBadRequest)
		return
	}
	p, err := s.opts.Auth.Preferences(r.Context(), userID(r))
	if err != nil {
		fail(w, err)
		return
	}
	if !p.Formatting {
		o.Rich = nil
	} else if o.Rich == nil && strings.Count(o.Text, "\n") < rich.MaxBlocks {
		d := rich.FromText(o.Text)
		o.Rich = &d
	}
	d, err := s.opts.Send.CreateDraft(r.Context(), userID(r), from.ID, o)
	respond(w, http.StatusCreated, d, err)
}

// convertRequest has a text in one form, for getting it in the other.
type convertRequest struct {
	// Text is plain, and HTML what the user pastes. One of them is given.
	Text *string `json:"text"`
	HTML *string `json:"html"`
	// Rich is what to make plain text of.
	Rich *rich.Doc `json:"rich"`
}

// converted has the text in both forms.
type converted struct {
	Text string   `json:"text"`
	Rich rich.Doc `json:"rich"`
	// Plain means that nothing is lost in plain text.
	Plain bool `json:"plain"`
}

// convertText changes between plain and formatted text. It stores nothing.
func (s *server) convertText(w http.ResponseWriter, r *http.Request) {
	var req convertRequest
	if err := readLargeJSON(w, r, &req, maxDraftJSON); err != nil {
		fail(w, err)
		return
	}
	var d rich.Doc
	switch {
	case req.Rich != nil:
		d = rich.Clean(*req.Rich)
	case req.HTML != nil:
		d = rich.FromHTML(*req.HTML)
	case req.Text != nil:
		d = rich.FromText(*req.Text)
	default:
		fail(w, errBadRequest)
		return
	}
	if len(d) > rich.MaxBlocks && req.Rich == nil {
		fail(w, invalid.New(phrase.TooLongToFormat.Say()))
		return
	}
	writeJSON(w, http.StatusOK, converted{d.Text(), d, d.IsPlain()})
}

func (s *server) getDraft(w http.ResponseWriter, r *http.Request) {
	d, err := s.opts.Send.Draft(r.Context(), userID(r), pathID(r))
	respond(w, http.StatusOK, d, err)
}

func (s *server) updateDraft(w http.ResponseWriter, r *http.Request) {
	var c send.Content
	err := readLargeJSON(w, r, &c, maxDraftJSON)
	if err == nil {
		err = s.opts.Send.UpdateDraft(r.Context(), userID(r), pathID(r), c)
	}
	respond(w, http.StatusNoContent, nil, err)
}

func (s *server) deleteDraft(w http.ResponseWriter, r *http.Request) {
	err := s.opts.Send.DeleteDraft(r.Context(), userID(r), pathID(r))
	respond(w, http.StatusNoContent, nil, err)
}

// upload attaches a file to a draft. The form has the field "draftId",
// followed by the file as "file".
func (s *server) upload(w http.ResponseWriter, r *http.Request) {
	limit := s.opts.Send.MaxUpload()
	r.Body = http.MaxBytesReader(w, r.Body, limit+64<<10)
	a, draftID, err := readUpload(r, limit)
	if err != nil {
		fail(w, err)
		return
	}
	u, err := s.opts.Send.AddUpload(r.Context(), userID(r), draftID, a)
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
	err := s.opts.Send.DeleteUpload(r.Context(), userID(r), pathID(r))
	respond(w, http.StatusNoContent, nil, err)
}

type sendRequest struct {
	DraftID int64 `json:"draftId"`
}

type sendResponse struct {
	OutboxID int64 `json:"outboxId"`
}

// sendMessage puts a draft into the outbox. It is sent in the background.
func (s *server) sendMessage(w http.ResponseWriter, r *http.Request) {
	var req sendRequest
	if err := readJSON(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	id, err := s.opts.Send.Queue(r.Context(), userID(r), req.DraftID)
	respond(w, http.StatusAccepted, sendResponse{id}, err)
}

func (s *server) listOutbox(w http.ResponseWriter, r *http.Request) {
	list, err := s.opts.Send.Outbox(r.Context(), userID(r))
	respond(w, http.StatusOK, list, err)
}

func (s *server) retryOutbox(w http.ResponseWriter, r *http.Request) {
	err := s.opts.Send.Retry(r.Context(), userID(r), pathID(r))
	respond(w, http.StatusNoContent, nil, err)
}

// editResponse names the draft that a message became again.
type editResponse struct {
	DraftID int64 `json:"draftId"`
}

// editOutbox takes a message back and returns the id of its draft.
func (s *server) editOutbox(w http.ResponseWriter, r *http.Request) {
	id, err := s.opts.Send.Edit(r.Context(), userID(r), pathID(r))
	respond(w, http.StatusOK, editResponse{id}, err)
}

func (s *server) discardOutbox(w http.ResponseWriter, r *http.Request) {
	err := s.opts.Send.Discard(r.Context(), userID(r), pathID(r))
	respond(w, http.StatusNoContent, nil, err)
}

// suggestAddresses finds contacts and people known from mail.
func (s *server) suggestAddresses(w http.ResponseWriter, r *http.Request) {
	list, err := s.opts.Contacts.Suggest(r.Context(), userID(r), r.URL.Query().Get("q"), suggestions)
	respond(w, http.StatusOK, list, err)
}
