package server

import (
	"context"
	"log/slog"
	"slices"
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

// openInvitation finds the invitation in a message.
func (s *server) openInvitation(ctx context.Context, may asking, messageID int64) (g access.Grant, out calendar.InvitationMail, err error) {
	g, l, m, err := s.openMessage(ctx, may, messageID)
	if err != nil {
		return g, out, err
	}
	out.AccountID = l.AccountID
	var ok bool
	if out.Data, out.Method, ok = m.Invitation(); !ok {
		return g, out, cache.ErrNotFound
	}
	if len(m.From) > 0 {
		out.From = m.From[0].Addr
	}
	list, err := s.opts.Accounts.List(ctx, userID(ctx))
	out.SenderID = answerFrom(list, l.AccountID, m).ID
	return g, out, err
}

// answerFrom returns the address that an answer to a message comes from. Nothing can be
// sent from a read-only account, so it is the default one then.
func answerFrom(list []accounts.Account, accountID int64, m *mime.Message) accounts.Sender {
	i := slices.IndexFunc(list, func(a accounts.Account) bool { return a.ID == accountID && !a.ReadOnly })
	if i < 0 {
		return accounts.DefaultSender(list)
	}
	return list[i].SenderFor(m)
}

type invitationIn struct {
	byID
	zoned
}

// getInvitation compares the invitation in a message with the calendar. Like
// every GET request, it changes nothing. One in the mail of someone else is only shown.
func (s *server) getInvitation(ctx context.Context, in invitationIn) (v calendar.Invitation, err error) {
	loc, err := timeZone(in.TimeZone)
	if err != nil {
		return v, err
	}
	g, mail, err := s.openInvitation(ctx, s.mayShared, in.ID)
	if err != nil {
		return v, messageError(err)
	}
	if g.Shared {
		return calendar.InvitationForOthers(mail, loc), nil
	}
	return found(s.opts.Calendar.Invitation(ctx, userID(ctx), mail, time.Now(), loc))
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

type invitationAnswerIn struct {
	byID
	Body invitationAnswer
	zoned
}

// answerInvitation changes the calendar first, then it sends the answer. If the first
// fails, nobody is told something that is not true.
func (s *server) answerInvitation(ctx context.Context, in invitationAnswerIn) (out answeredInvitation, err error) {
	req := in.Body
	loc, err := timeZone(in.TimeZone)
	if err != nil {
		return out, err
	}
	_, mail, err := s.openInvitation(ctx, s.may, in.ID)
	if err != nil {
		return out, messageError(err)
	}
	// Both only matter for some answers.
	if req.CalendarID, err = s.orNone(ctx, access.Write, access.Calendar, req.CalendarID); err == nil {
		req.SenderID, err = s.orNone(ctx, access.Write, access.Sender, req.SenderID)
	}
	if err != nil {
		return out, err
	}
	reply, undo, err := s.opts.CalendarEditor.AnswerInvitation(ctx, userID(ctx), mail, req.InvitationAnswer, time.Now(), loc)
	if err != nil {
		return out, err
	}
	return answeredInvitation{Undo: undo, Warning: s.sendReply(ctx, reply, req.Language, loc)}, nil
}

// eventAnswer is the same from the event in the calendar.
type eventAnswer struct {
	calendar.EventAnswer
	Language string `json:"language,omitempty"`
}

type eventAnswerIn struct {
	byID
	Body eventAnswer
	zoned
}

// answerEvent changes an earlier answer from the calendar.
func (s *server) answerEvent(ctx context.Context, in eventAnswerIn) (answeredInvitation, error) {
	return changeEvent(in.zoned, func(loc *time.Location) (answeredInvitation, error) {
		answer := in.Body.EventAnswer
		e, err := s.eventToChange(ctx, s.may, in.ID, "")
		if err == nil {
			answer.SenderID, err = s.orNone(ctx, access.Write, access.Sender, answer.SenderID)
		}
		if err != nil {
			return answeredInvitation{}, err
		}
		reply, err := s.opts.CalendarEditor.Answer(ctx, e.Owner, in.ID, answer, time.Now(), loc)
		if err != nil {
			return answeredInvitation{}, err
		}
		return answeredInvitation{Warning: s.sendReply(ctx, reply, in.Body.Language, loc)}, nil
	})
}

// sendReply puts the answer into the outbox. The calendar has it already, so
// a failure is only a warning.
func (s *server) sendReply(ctx context.Context, reply *calendar.ReplyMail, language string, loc *time.Location) phrase.Text {
	if reply == nil {
		return nil
	}
	start, _, err := reply.Event.Moments(loc)
	if err == nil {
		o := mime.Outgoing{To: []mime.Address{{Addr: reply.To}}, Calendar: reply.Calendar, Method: "REPLY"}
		o.Subject, o.Text = phrase.AnswerMail(locale.In(language), string(reply.Decision), s.senderName(ctx, reply.SenderID), reply.Event.Title, start, reply.Event.AllDay, reply.Comment)
		err = s.opts.Send.QueueLetters(context.WithoutCancel(ctx), userID(ctx), reply.SenderID, send.Letter{Outgoing: o})
	}
	if err != nil {
		slog.Error("cannot send the answer to an invitation", "err", err)
		return phrase.AnswerNotSent.Say()
	}
	return nil
}

// senderName is how the user calls themselves in mail.
func (s *server) senderName(ctx context.Context, id int64) string {
	list, err := s.opts.Accounts.List(ctx, userID(ctx))
	if err != nil {
		slog.Error("cannot read the accounts", "err", err)
	}
	for _, a := range list {
		for _, sender := range a.Senders() {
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
