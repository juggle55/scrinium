package server

import (
	"context"

	"github.com/juggle55/scrinium/internal/access"
	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/calendar/feeds"
	"github.com/juggle55/scrinium/internal/events"
)

// birthdaysChange leaves out what stays.
type birthdaysChange struct {
	Shown  *bool                      `json:"shown"`
	Hidden *bool                      `json:"hidden"`
	Remind *calendar.BirthdayReminder `json:"remind"`
}

func (s *server) updateBirthdays(ctx context.Context, in with[partial[birthdaysChange]]) error {
	req := in.Body.Given
	b, err := s.opts.Calendar.Birthdays(ctx, userID(ctx))
	if err != nil {
		return err
	}
	if req.Shown != nil {
		b.Shown = *req.Shown
	}
	if req.Hidden != nil {
		b.Hidden = *req.Hidden
	}
	if req.Remind != nil {
		switch *req.Remind {
		case calendar.NoBirthdayReminder, calendar.OnTheDay, calendar.TheDayBefore:
			b.Remind = *req.Remind
		default:
			return errBadRequest
		}
	}
	if err := s.opts.Calendar.SetBirthdays(ctx, userID(ctx), b); err != nil {
		return err
	}
	s.opts.Events.Publish(userID(ctx), events.Event{Type: events.TypeCalendarChanged})
	return nil
}

// lookAtAddress says what is at an address, before the user subscribes to it.
func (s *server) lookAtAddress(ctx context.Context, in with[feeds.Address]) (feeds.Preview, error) {
	return s.opts.Feeds.Look(ctx, userID(ctx), in.Body.Address)
}

func (s *server) subscribe(ctx context.Context, in with[feeds.NewSubscription]) error {
	_, err := s.opts.Feeds.Subscribe(ctx, userID(ctx), in.Body)
	return err
}

// updateSubscription changes what only Scrinium knows of the calendar.
func (s *server) updateSubscription(ctx context.Context, in byIDWith[partial[feeds.Change]]) error {
	g, err := s.subscription(ctx, in.ID)
	if err != nil {
		return err
	}
	return s.opts.Feeds.Change(ctx, g.Owner, in.ID, in.Body.Given)
}

func (s *server) endSubscription(ctx context.Context, in byID) error {
	g, err := s.subscription(ctx, in.ID)
	if err != nil {
		return err
	}
	return s.opts.Feeds.Remove(ctx, g.Owner, in.ID)
}

// subscription asks about one that the user wants to change. Those with whom it is shared cannot.
func (s *server) subscription(ctx context.Context, id int64) (access.Grant, error) {
	if _, err := s.may(ctx, access.Read, access.Calendar, id); err != nil {
		return access.Grant{}, err
	}
	return s.may(ctx, access.Write, access.CollectionSettings, id)
}
