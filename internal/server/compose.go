package server

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/contacts"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/locale"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/mail/pgp"
	"github.com/juggle55/scrinium/internal/mail/rich"
	"github.com/juggle55/scrinium/internal/mail/send"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
	"github.com/juggle55/scrinium/internal/phrase"
)

const (
	maxDraftJSON = 10 << 20 // more than the text itself, because of escaping
	suggestions  = 8
)

func (s *server) listDrafts(ctx context.Context, _ none) ([]send.Summary, error) {
	return s.opts.Send.Drafts(ctx, userID(ctx))
}

// newDraft is how a message starts.
type newDraft struct {
	Mode draftMode `json:"mode"`
	// AccountID is for a new message, which comes from its default address. If the
	// account is read-only, that of another one is proposed.
	AccountID int64 `json:"accountId,omitempty"`
	// SenderID starts a new message from one of the user's addresses instead. One that
	// was removed meanwhile does not count.
	SenderID  int64 `json:"senderId,omitempty"`
	MessageID int64 `json:"messageId,omitempty"` // to answer, forward or go on with
	// Language is for the line above the quoted message, English by default.
	Language string `json:"language,omitempty"`
}

type draftMode string

const (
	modeNew      draftMode = "new"
	modeReply    draftMode = "reply"
	modeReplyAll draftMode = "replyAll"
	modeForward  draftMode = "forward"
	// modeContinue goes on with a message in a Drafts folder, whoever has written it.
	modeContinue draftMode = "continue"
)

// createDraft starts a message: a new one, or one that answers or forwards
// another.
func (s *server) createDraft(ctx context.Context, in with[newDraft]) (d send.Draft, err error) {
	req := in.Body
	if req.Mode == modeContinue {
		return s.continueDraft(ctx, req.MessageID)
	}
	list, err := s.opts.Accounts.List(ctx, userID(ctx))
	if err != nil {
		return d, err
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
		id, err := s.orNone(ctx, access.Write, access.Mail, req.AccountID)
		if err != nil {
			return d, err
		}
		if from = account(id).DefaultSender(); id == 0 && account(req.AccountID).ReadOnly {
			from = accounts.DefaultSender(list) // nothing can be sent from there
		}
		chosen, err := s.orNone(ctx, access.Write, access.Sender, req.SenderID)
		if err != nil {
			return d, err
		}
		for _, a := range list {
			if i := slices.IndexFunc(a.Senders(), func(x accounts.Sender) bool { return x.ID == chosen }); i >= 0 {
				from = a.Senders()[i]
			}
		}
	case modeReply, modeReplyAll, modeForward:
		// What others share can be answered, too, but only in the user's own name: from their
		// default address, because the message was not for them.
		_, l, m, protection, err := s.openProtected(ctx, s.mayShared, req.MessageID)
		if err != nil {
			return d, messageError(err)
		}
		if protection.State == pgp.Locked {
			return d, pgp.ErrLocked // the answer would quote nothing
		}
		from = answerFrom(list, l.AccountID, m)
		language := locale.In(req.Language)
		if req.Mode == modeForward {
			o = mime.Forward(m, language)
			break
		}
		var own []string
		for _, a := range list {
			for _, sender := range a.Senders() {
				own = append(own, sender.Address)
			}
		}
		o = mime.Reply(m, req.Mode == modeReplyAll, own, language)
	default:
		return d, errBadRequest
	}
	p, err := s.opts.Auth.Preferences(ctx, userID(ctx))
	if err != nil {
		return d, err
	}
	if !p.Formatting {
		o.Rich = nil
	} else if o.Rich == nil && strings.Count(o.Text, "\n") < rich.MaxBlocks {
		d := rich.FromText(o.Text)
		o.Rich = &d
	}
	return s.opts.Send.CreateDraft(ctx, userID(ctx), from.ID, o)
}

// continueDraft makes a draft of a message in a Drafts folder. That needs Write,
// because the message is replaced when the draft changes.
func (s *server) continueDraft(ctx context.Context, messageID int64) (d send.Draft, err error) {
	g, err := s.may(ctx, access.Write, access.Message, messageID)
	if err != nil {
		return d, err
	}
	l, err := s.opts.Mail.Locate(ctx, g.Owner, messageID)
	if err != nil {
		return d, err
	}
	if l.Role != cache.Drafts {
		return d, errBadRequest
	}
	place := mailsync.DraftPlace{Mailbox: l.Mailbox, UIDValidity: l.UIDValidity, UID: l.UID}
	return s.opts.Send.Continue(ctx, g.Owner, l.AccountID, place, func() (found send.Loaded, err error) {
		if found.Raw, err = s.opts.Sync.Source(ctx, l); err != nil {
			return found, err
		}
		session, user, err := s.session(ctx)
		if err == nil {
			found.Open, err = s.opts.PGP.OpenSource(ctx, user, session, found.Raw)
		}
		return found, err
	})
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

// convertText changes between plain and formatted text, or reads HTML that was
// pasted. It stores nothing.
func (s *server) convertText(_ context.Context, in with[partial[convertRequest]]) (converted, error) {
	var d rich.Doc
	req := in.Body.Given
	switch {
	case req.Rich != nil:
		d = rich.Clean(*req.Rich)
	case req.HTML != nil:
		d = rich.FromHTML(*req.HTML, nil)
	case req.Text != nil:
		d = rich.FromText(*req.Text)
	default:
		return converted{}, errBadRequest
	}
	if len(d) > rich.MaxBlocks && req.Rich == nil {
		return converted{}, invalid.New(phrase.TooLongToFormat.Say())
	}
	return converted{d.Text(), d, d.IsPlain()}, nil
}

func (s *server) getDraft(ctx context.Context, in byID) (d send.Draft, err error) {
	g, err := s.may(ctx, access.Read, access.Draft, in.ID)
	if err != nil {
		return d, err
	}
	return s.opts.Send.Draft(ctx, g.Owner, in.ID)
}

func (s *server) updateDraft(ctx context.Context, in byIDWith[send.Content]) error {
	c := in.Body
	g, err := s.may(ctx, access.Write, access.Draft, in.ID)
	if err == nil {
		c.AccountID, err = s.orNone(ctx, access.Read, access.Account, c.AccountID)
	}
	if err == nil {
		c.SenderID, err = s.orNone(ctx, access.Write, access.Sender, c.SenderID)
	}
	if err != nil {
		return err
	}
	return s.opts.Send.UpdateDraft(ctx, g.Owner, in.ID, c)
}

func (s *server) deleteDraft(ctx context.Context, in byID) error {
	g, err := s.may(ctx, access.Write, access.Draft, in.ID)
	if err != nil {
		return err
	}
	return s.opts.Send.DeleteDraft(ctx, g.Owner, in.ID)
}

// closeDraft says that the user has stopped writing, so that the copy on the mail
// server can follow at once.
func (s *server) closeDraft(ctx context.Context, in byID) error {
	g, err := s.may(ctx, access.Write, access.Draft, in.ID)
	if err != nil {
		return err
	}
	return s.opts.Send.CloseDraft(ctx, g.Owner, in.ID)
}

// upload attaches a file to a draft. The form has the field "draftId", and then the file as
// "file", or as "image" if it belongs into the text. The answer is an Upload.
func (s *server) upload(w http.ResponseWriter, r *http.Request, _ none) {
	limit := s.opts.Send.MaxUpload()
	r.Body = http.MaxBytesReader(w, r.Body, limit+64<<10)
	a, draftID, inText, err := readUpload(r, limit)
	if err != nil {
		fail(w, err)
		return
	}
	var u send.Upload
	g, err := s.may(r.Context(), access.Write, access.Draft, draftID)
	if err == nil && inText {
		u, err = s.opts.Send.AddImage(r.Context(), g.Owner, draftID, a.Data)
	} else if err == nil {
		u, err = s.opts.Send.AddUpload(r.Context(), g.Owner, draftID, a)
	}
	respond(w, http.StatusCreated, u, err)
}

func readUpload(r *http.Request, limit int64) (a mime.Attachment, draftID int64, inText bool, err error) {
	form, err := r.MultipartReader()
	if err != nil {
		return a, 0, false, errBadRequest
	}
	field, err := form.NextPart()
	if err != nil || field.FormName() != "draftId" {
		return a, 0, false, errBadRequest
	}
	text, err := io.ReadAll(io.LimitReader(field, 20))
	if err != nil {
		return a, 0, false, errBadRequest
	}
	if draftID, err = strconv.ParseInt(string(text), 10, 64); err != nil {
		return a, 0, false, errBadRequest
	}
	file, err := form.NextPart()
	if err != nil || file.FormName() != "file" && file.FormName() != "image" {
		return a, 0, false, errBadRequest
	}
	inText = file.FormName() == "image"
	a.Name, a.Type = file.FileName(), file.Header.Get("Content-Type")
	a.Data, err = io.ReadAll(io.LimitReader(file, limit+1))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) || int64(len(a.Data)) > limit {
		return a, 0, false, send.ErrTooLarge
	} else if err != nil {
		return a, 0, false, errBadRequest // the upload was interrupted
	}
	return a, draftID, inText, nil
}

// getUpload returns a file of a draft, which the editor needs for the images in the text.
func (s *server) getUpload(w http.ResponseWriter, r *http.Request, in byID) {
	var f mime.Attachment
	g, err := s.may(r.Context(), access.Read, access.Upload, in.ID)
	if err == nil {
		f, err = s.opts.Send.File(r.Context(), g.Owner, in.ID)
	}
	if err != nil {
		fail(w, err)
		return
	}
	mediaType, image := mime.TypeOf(f.Data)
	writeData(w, mediaType, mime.Disposition(image, f.Name), "private, max-age=3600", f.Data)
}

func (s *server) deleteUpload(ctx context.Context, in byID) error {
	g, err := s.may(ctx, access.Write, access.Upload, in.ID)
	if err != nil {
		return err
	}
	return s.opts.Send.DeleteUpload(ctx, g.Owner, in.ID)
}

type sendRequest struct {
	DraftID int64 `json:"draftId"`
	// At is when to send it (RFC 3339). Without it, that is now.
	At string `json:"at,omitempty"`
}

type sendResponse struct {
	OutboxID int64 `json:"outboxId"`
	// UndoSeconds is how long the message waits in the outbox, to be taken back.
	UndoSeconds int `json:"undoSeconds"`
}

// sendMessage puts a draft into the outbox. It is sent in the background. Status 403 can ask for the passphrase
// of the user's key, see unlockKeys.
func (s *server) sendMessage(ctx context.Context, in with[sendRequest]) (out sendResponse, err error) {
	g, err := s.may(ctx, access.Write, access.Draft, in.Body.DraftID)
	if err != nil {
		return out, err
	}
	var when send.When
	if in.Body.At != "" {
		when.At, err = sendTime(in.Body.At)
	} else {
		var p auth.Preferences
		p, err = s.opts.Auth.Preferences(ctx, userID(ctx))
		out.UndoSeconds, when.Wait = p.UndoSeconds, time.Duration(p.UndoSeconds)*time.Second
	}
	if err == nil {
		var session int64
		if session, _, err = s.session(ctx); err == nil {
			out.OutboxID, err = s.opts.Send.Queue(ctx, g.Owner, session, in.Body.DraftID, when)
		}
	}
	return out, err
}

func sendTime(at string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return t, errBadRequest
	}
	return t, nil
}

func (s *server) listOutbox(ctx context.Context, _ none) ([]send.Item, error) {
	list, err := s.opts.Send.Outbox(ctx, userID(ctx))
	for i := range list {
		item := &list[i]
		if item.ScheduledAt != "" && item.State == send.Queued && item.Blocked == nil && s.opts.Sync.Status(item.AccountID).State == mailsync.Stopped {
			item.Blocked = phrase.WaitsForLogin.Say()
		}
	}
	return list, err
}

// retryOutbox sends a message now.
func (s *server) retryOutbox(ctx context.Context, in byID) error {
	g, err := s.may(ctx, access.Write, access.Outgoing, in.ID)
	if err != nil {
		return err
	}
	session, _, err := s.session(ctx)
	if err != nil {
		return err
	}
	return s.opts.Send.Retry(ctx, g.Owner, session, in.ID)
}

// newTime is when to send a message (RFC 3339).
type newTime struct {
	At string `json:"at"`
}

func (s *server) rescheduleOutbox(ctx context.Context, in byIDWith[newTime]) error {
	g, err := s.may(ctx, access.Write, access.Outgoing, in.ID)
	if err != nil {
		return err
	}
	at, err := sendTime(in.Body.At)
	if err != nil {
		return err
	}
	session, _, err := s.session(ctx)
	if err != nil {
		return err
	}
	return s.opts.Send.Reschedule(ctx, g.Owner, session, in.ID, at)
}

// editResponse names the draft that a message became again.
type editResponse struct {
	DraftID int64 `json:"draftId"`
}

// editOutbox takes a message back and returns the id of its draft.
func (s *server) editOutbox(ctx context.Context, in byID) (out editResponse, err error) {
	g, err := s.may(ctx, access.Write, access.Outgoing, in.ID)
	if err == nil {
		out.DraftID, err = s.opts.Send.Edit(ctx, g.Owner, in.ID)
	}
	return out, err
}

func (s *server) discardOutbox(ctx context.Context, in byID) error {
	g, err := s.may(ctx, access.Write, access.Outgoing, in.ID)
	if err != nil {
		return err
	}
	return s.opts.Send.Discard(ctx, g.Owner, in.ID)
}

type typedAddress struct {
	Q string `query:"q"` // the beginning of a name or an address
}

// suggestAddresses finds contacts and people known from mail.
func (s *server) suggestAddresses(ctx context.Context, in typedAddress) ([]contacts.Suggestion, error) {
	return s.opts.Contacts.Suggest(ctx, userID(ctx), in.Q, suggestions)
}
