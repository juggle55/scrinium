package server

import (
	"context"
	"log/slog"
	"time"

	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/locale"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/mail/send"
	"github.com/juggle55/scrinium/internal/phrase"
)

// eventInvite asks to tell the participants about an event as it is.
type eventInvite struct {
	ETag string `json:"etag"`
	// All also includes who knows it already.
	All bool `json:"all"`
}

// inviteAgain tells the participants about an event as it is.
func (s *server) inviteAgain(ctx context.Context, in changeOf[eventInvite]) (answeredInvitation, error) {
	return changeEvent(in.zoned, func(loc *time.Location) (answeredInvitation, error) {
		e, err := s.eventToChange(ctx, s.may, in.ID, "")
		if err != nil {
			return answeredInvitation{}, err
		}
		letters, err := s.opts.CalendarEditor.Invite(ctx, e.Owner, in.ID, in.Body.ETag, in.Body.All, time.Now(), loc)
		if err != nil {
			return answeredInvitation{}, err
		}
		return answeredInvitation{Warning: s.sendLetters(ctx, letters, loc, in.Language)}, nil
	})
}

// sendLetters puts one message for each participant into the outbox. The
// calendar is up to date already, so a failure is only a warning.
func (s *server) sendLetters(ctx context.Context, letters []calendar.Letter, loc *time.Location, language string) phrase.Text {
	if len(letters) == 0 {
		return nil
	}
	who := s.senderName(ctx, letters[0].SenderID)
	type sameText struct {
		kind    ics.NoticeKind
		removed bool
	}
	first := map[sameText]int{} // index of the letter with a copy
	var out []send.Letter
	for _, l := range letters {
		start, end, err := l.Event.Moments(loc)
		if err != nil {
			slog.Error("cannot write an invitation", "err", err)
			return phrase.InvitesNotSent.Say()
		}
		kind := string(l.Kind)
		if l.Removed {
			kind = "removed"
		}
		o := send.Letter{Outgoing: mime.Outgoing{To: []mime.Address{l.To}, Calendar: l.Calendar, Method: l.Method}}
		o.Subject, o.Text = phrase.InviteMail(locale.In(language), kind, who, phrase.InviteEvent{Title: l.Event.Title, Start: start, End: end, AllDay: l.Event.AllDay,
			Repeats: l.Event.Recurrence != "", Place: l.Event.Location, Description: l.Event.Description})
		same := sameText{l.Kind, l.Removed}
		if at, ok := first[same]; ok {
			o.NoCopy = true
			out[at].Others = append(out[at].Others, l.To)
		} else {
			first[same] = len(out)
		}
		out = append(out, o)
	}
	if err := s.opts.Send.QueueLetters(context.WithoutCancel(ctx), userID(ctx), letters[0].SenderID, out...); err != nil {
		slog.Error("cannot send invitations", "err", err)
		return phrase.InvitesNotSent.Say()
	}
	return nil
}
