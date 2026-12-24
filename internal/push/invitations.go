package push

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/mail/cache"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
	"github.com/juggle55/scrinium/internal/phrase"
)

// loadTimeout is how long a notification waits for the invitation in it.
const loadTimeout = 5 * time.Second

// mailEvent is an invitation or the like in a message. Nil means that there is
// none, or none to believe.
type mailEvent struct {
	*calendar.Invitation
	start time.Time // in the time zone of the user
}

// readInvitation finds out what a message says about an event. If anything goes
// wrong, the notification has the subject.
func (s *Service) readInvitation(userID, accountID int64, message cache.Arrival, arrived []mailsync.Arrival) *mailEvent {
	i := slices.IndexFunc(arrived, func(a mailsync.Arrival) bool { return a.ID == message.ID && a.Invitation != nil })
	if i < 0 || s.loader == nil || s.calendar == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(s.ctx, loadTimeout)
	defer cancel()
	data, method, err := s.loader.LoadInvitation(ctx, userID, message.ID, arrived[i].Invitation)
	if err != nil || data == "" {
		slog.Info("cannot read an invitation for its notification", "message", message.ID, "err", err)
		return nil
	}
	zone, known, err := s.store.zone(ctx, userID)
	if err != nil || !known {
		return nil
	}
	v, err := s.calendar.Invitation(ctx, userID, calendar.InvitationMail{Data: data, Method: method, From: message.Address, AccountID: accountID}, time.Now(), zone)
	if err != nil || v.Event == nil || v.NoTime || v.Doubt != calendar.NoDoubt {
		return nil
	}
	start, _, err := v.Event.Moments(zone)
	if err != nil {
		return nil
	}
	return &mailEvent{v, start}
}

// text is empty if the subject says more.
func (e *mailEvent) text(language string, now time.Time) string {
	if e == nil {
		return ""
	}
	w := phrase.NotificationIn(language)
	title := shorten(e.Event.Title, maxTitle)
	when := w.When(e.start, now.In(e.start.Location()), e.Event.AllDay)
	switch {
	case e.Kind == ics.MethodReply:
		if e.Answerer != nil && e.Answerer.Participant != "" && e.State == calendar.InvitationNewer {
			return w.Answered(e.Answerer.Status, title, when)
		}
	case e.Event.Organizer == nil:
	case e.Kind == ics.MethodRequest && (e.State == calendar.InvitationNew || e.State == calendar.InvitationSame):
		return w.Invited(title, when)
	case e.Kind == ics.MethodRequest && e.State == calendar.InvitationNewer:
		return w.Changed(title, when)
	case e.Kind == ics.MethodCancel && e.State == calendar.InvitationNewer:
		return w.Cancelled(title, when)
	}
	return ""
}

// zone is where the user is, if a browser has said it.
func (s *Store) zone(ctx context.Context, userID int64) (loc *time.Location, known bool, err error) {
	var name string
	if err := s.db.QueryRowContext(ctx, `SELECT time_zone FROM users WHERE id = ?`, userID).Scan(&name); err != nil {
		return nil, false, err
	}
	loc, err = time.LoadLocation(name)
	return loc, name != "" && err == nil, nil
}
