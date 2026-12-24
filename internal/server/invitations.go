package server

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/locale"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/mail/send"
	"github.com/juggle55/scrinium/internal/phrase"
)

// openInvitation finds the invitation in the message in the path.
func (s *server) openInvitation(r *http.Request) (calendar.InvitationMail, error) {
	owner, l, m, err := s.openMessage(r.Context(), pathID(r))
	if err != nil {
		return calendar.InvitationMail{}, err
	}
	out := calendar.InvitationMail{AccountID: l.AccountID}
	var ok bool
	if out.Data, out.Method, ok = m.Invitation(); !ok {
		return out, cache.ErrNotFound
	}
	if len(m.From) > 0 {
		out.From = m.From[0].Addr
	}
	account, err := s.opts.Accounts.Get(r.Context(), owner, l.AccountID)
	out.SenderID = account.SenderFor(m).ID
	return out, err
}

// getInvitation compares the invitation in a message with the calendar. Like
// every GET request, it changes nothing.
func (s *server) getInvitation(w http.ResponseWriter, r *http.Request) {
	loc, err := timeZone(r.URL.Query().Get("timeZone"))
	if err != nil {
		fail(w, err)
		return
	}
	mail, err := s.openInvitation(r)
	if err != nil {
		fail(w, messageError(err))
		return
	}
	v, err := s.opts.Calendar.Invitation(r.Context(), userID(r.Context()), mail, time.Now(), loc)
	respond(w, http.StatusOK, v, err)
}

// invitationAnswer is a decision, and the language of the mail.
type invitationAnswer struct {
	calendar.InvitationAnswer
	Language string `json:"language,omitempty"` // English by default
}

// answeredInvitation says what has happened.
type answeredInvitation struct {
	// Undo brings a removed event back for a short time.
	Undo string `json:"undo"`
	// Warning is there if the calendar was changed, but no answer can be sent.
	Warning phrase.Text `json:"warning,omitempty"`
}

// answerInvitation changes the calendar first. If that fails, nobody is told
// something that is not true.
func (s *server) answerInvitation(w http.ResponseWriter, r *http.Request) {
	var req invitationAnswer
	if err := readJSON(w, r, &req); err != nil {
		fail(w, err)
		return
	}
	loc, err := timeZone(r.URL.Query().Get("timeZone"))
	if err != nil {
		fail(w, err)
		return
	}
	mail, err := s.openInvitation(r)
	if err != nil {
		fail(w, messageError(err))
		return
	}
	// Both only matter for some answers.
	if req.CalendarID, err = s.orNone(r.Context(), access.Write, access.Calendar, req.CalendarID); err == nil {
		req.SenderID, err = s.orNone(r.Context(), access.Write, access.Sender, req.SenderID)
	}
	if err != nil {
		fail(w, err)
		return
	}
	reply, undo, err := s.opts.CalendarEditor.AnswerInvitation(r.Context(), userID(r.Context()), mail, req.InvitationAnswer, time.Now(), loc)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, answeredInvitation{Undo: undo, Warning: s.sendReply(r, reply, req.Language, loc)})
}

// eventAnswer is the same from the event in the calendar.
type eventAnswer struct {
	calendar.EventAnswer
	Language string `json:"language,omitempty"`
}

func (s *server) answerEvent(w http.ResponseWriter, r *http.Request) {
	changeEvent(w, r, http.StatusOK, func(req eventAnswer, loc *time.Location) (answeredInvitation, error) {
		owner, err := s.eventToChange(r)
		if err != nil {
			return answeredInvitation{}, err
		}
		reply, err := s.opts.CalendarEditor.Answer(r.Context(), owner, pathID(r), req.EventAnswer, time.Now(), loc)
		if err != nil {
			return answeredInvitation{}, err
		}
		return answeredInvitation{Warning: s.sendReply(r, reply, req.Language, loc)}, nil
	})
}

// sendReply puts the answer into the outbox. The calendar has it already, so
// a failure is only a warning.
func (s *server) sendReply(r *http.Request, reply *calendar.ReplyMail, language string, loc *time.Location) phrase.Text {
	if reply == nil {
		return nil
	}
	start, _, err := reply.Event.Moments(loc)
	if err == nil {
		o := mime.Outgoing{To: []mime.Address{{Addr: reply.To}}, Calendar: reply.Calendar, Method: "REPLY"}
		o.Subject, o.Text = phrase.AnswerMail(locale.In(language), string(reply.Decision), s.senderName(r, reply.SenderID), reply.Event.Title, start, reply.Event.AllDay, reply.Comment)
		err = s.opts.Send.QueueLetters(context.WithoutCancel(r.Context()), userID(r.Context()), reply.SenderID, send.Letter{Outgoing: o})
	}
	if err != nil {
		slog.Error("cannot send the answer to an invitation", "err", err)
		return phrase.AnswerNotSent.Say()
	}
	return nil
}

// senderName is how the user calls themselves in mail.
func (s *server) senderName(r *http.Request, id int64) string {
	list, err := s.opts.Accounts.List(r.Context(), userID(r.Context()))
	if err != nil {
		slog.Error("cannot read the accounts", "err", err)
	}
	for _, a := range list {
		for _, sender := range a.Senders {
			if sender.ID == id {
				return strings.TrimSpace(senderText(sender))
			}
		}
	}
	return ""
}

func senderText(s accounts.Sender) string {
	if s.Name == "" {
		return s.Address
	}
	return s.Name + " (" + s.Address + ")"
}
