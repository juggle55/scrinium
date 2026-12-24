package push

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"time"

	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/phrase"
)

const (
	// lookAhead is how far reminders are calculated at once.
	lookAhead = 6 * time.Hour
	// late is how old a reminder may be. Phones tell the calendar server about new
	// events, and Scrinium asks it only now and then.
	late = 15 * time.Minute
	// A sleeping computer or a changed clock would make a long wait wrong.
	longestSleep = time.Minute
	// maxPerHour protects from calendars with nonsense.
	maxPerHour = 30
)

// reminders is what is known about one user.
type reminders struct {
	next  []calendar.Reminder // by time
	until time.Time           // everything until then is in next
	sent  []time.Time         // within the last hour
}

// remind waits for reminders and sends them, until the service is closed.
func (s *Service) remind() error {
	known := map[int64]*reminders{}
	for {
		next := s.checkReminders(known, time.Now())
		if !s.sleepUntil(next) {
			return nil
		}
	}
}

// sleepUntil waits for a time on the clock, or until something changes. It is
// false when the service is closed.
func (s *Service) sleepUntil(next time.Time) bool {
	for last := time.Now().Round(0); ; {
		// Not the whole time at once: a sleeping computer or a changed clock would
		// make the wait wrong.
		timer := time.NewTimer(min(longestSleep, max(0, next.Sub(last))))
		select {
		case <-s.ctx.Done():
			timer.Stop()
			return false
		case <-timer.C:
		case <-s.poked:
			timer.Stop()
			// Several changes usually come together.
			select {
			case <-s.ctx.Done():
				return false
			case <-time.After(s.opts.Settle):
				return true
			}
		}
		now := time.Now().Round(0)
		if !now.Before(next) || now.Before(last.Add(-time.Minute)) {
			return true
		}
		last = now
	}
}

// RemindersChanged makes the service look again at the events of a user. It does
// not block.
func (s *Service) RemindersChanged(userID int64) {
	s.changedMu.Lock()
	defer s.changedMu.Unlock()
	s.changed[userID] = true
	select {
	case s.poked <- struct{}{}:
	default:
	}
}

// checkReminders sends what is due, and returns when to look again. known is
// empty after a start.
func (s *Service) checkReminders(known map[int64]*reminders, now time.Time) time.Time {
	now = now.Round(0) // the clock on the wall counts
	s.changedMu.Lock()
	for id := range s.changed {
		if r := known[id]; r != nil {
			r.until = time.Time{}
		}
	}
	clear(s.changed)
	s.changedMu.Unlock()

	next, soon := now.Add(time.Hour), now.Add(time.Minute)
	users, err := s.store.reminded(s.ctx)
	if err != nil {
		if s.ctx.Err() == nil {
			slog.Warn("cannot look for reminders", "err", err)
		}
		return soon
	}
	for id := range known {
		if !slices.ContainsFunc(users, func(u remindedUser) bool { return u.id == id }) {
			delete(known, id) // starts anew when it is turned on again
		}
	}
	for _, u := range users {
		if err := s.remindUser(known, u, now); err != nil {
			if s.ctx.Err() == nil {
				slog.Warn("cannot look for reminders", "user", u.id, "err", err)
			}
			delete(known, u.id)
			next = soon
		} else if r := known[u.id]; len(r.next) > 0 && r.next[0].At.Before(next) {
			next = r.next[0].At
		}
	}
	return next
}

func (s *Service) remindUser(known map[int64]*reminders, u remindedUser, now time.Time) error {
	r := known[u.id]
	// The second case is a clock that was set back.
	if r == nil || !now.Before(r.until) || r.until.Sub(now) > lookAhead {
		// Everything since the last look, and a bit more for events that have come
		// late. What was shown already is sorted out below.
		from := now.Add(-late)
		if u.checked.Before(from) {
			from = u.checked
		}
		if u.since.After(from) {
			from = u.since
		}
		until := now.Add(lookAhead)
		list, err := s.calendar.Reminders(s.ctx, u.id, from, until, u.zone)
		if err != nil {
			return err
		}
		fresh := &reminders{next: list, until: until}
		if r != nil {
			fresh.sent = r.sent
		}
		r = fresh
		known[u.id] = r
	}

	due := 0
	for ; due < len(r.next) && !r.next[due].At.After(now); due++ {
		next := r.next[due]
		if next.At.Before(now.Add(-late)) && !next.Start.After(now) {
			continue // the event has begun meanwhile
		}
		r.sent = slices.DeleteFunc(r.sent, func(t time.Time) bool { return now.Sub(t) > time.Hour })
		if len(r.sent) >= maxPerHour {
			slog.Warn("too many reminders, some are not shown", "user", u.id)
			break
		}
		// Written down first: rather none than two after a crash.
		first, err := s.store.markShown(s.ctx, u.id, next)
		if err != nil {
			return err
		}
		if first {
			r.sent = append(r.sent, now)
			if err := s.sendReminder(u, next, now); err != nil {
				return err
			}
		}
	}
	for ; due < len(r.next) && !r.next[due].At.After(now); due++ { // after too many
	}
	r.next = r.next[due:]
	return s.store.setChecked(s.ctx, u.id, now)
}

// SkipReminders notes that the reminders of an event until now were shown, before
// it is stored. The event is the rest of a series that was divided.
func (s *Store) SkipReminders(ctx context.Context, userID int64, text string, until time.Time) error {
	zone, _, err := s.zone(ctx, userID)
	if err != nil {
		return err
	}
	// Older ones would not come any more, see remindUser. After a pause, they can
	// be as old as that.
	for _, r := range calendar.RemindersOf(text, until.AddDate(0, 0, -32), until, zone) {
		if _, err := s.markShown(ctx, userID, r); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) sendReminder(u remindedUser, r calendar.Reminder, now time.Time) error {
	devices, err := s.store.targetIDs(s.ctx, u.id, 0)
	if err != nil {
		return err
	}
	// Later it would be useless. A reminder at the start or on a whole day still
	// is of use for a while.
	useful := r.Start
	if useful.Before(now.Add(late)) {
		useful = now.Add(late)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range devices {
		s.start("reminding", func() error {
			return s.deliver(id, useful, func(t target) notification { return aboutEvent(r, t, u.zone, time.Now()) })
		})
	}
	return nil
}

func eventWords(language string) phrase.EventWords {
	if auth.Language(language) == auth.German {
		return phrase.GermanEvent
	}
	return phrase.EnglishEvent
}

func aboutEvent(r calendar.Reminder, t target, zone *time.Location, now time.Time) notification {
	w, start := eventWords(t.language), r.Start.In(zone)
	n := notification{Tag: fmt.Sprintf("event-%x", r.Mark[:8]), Language: t.language, Title: w.Reminder(), Body: w.When(start, now.In(zone), r.AllDay)}
	day := start.Format(time.DateOnly)
	if r.AllDay {
		day = r.Occurrence.Start
	}
	n.Path = "/calendar/list/" + day + "?" + url.Values{"event": {fmt.Sprint(r.EventID)}, "key": {r.Key}}.Encode()
	if auth.NotifyDetail(t.detail) == auth.NotifySubject {
		n.Title = shorten(w.Title(r.Title), maxTitle)
		if place := shorten(r.Location, maxTitle); place != "" {
			n.Body += " · " + place
		}
	}
	return n
}

// --- in the database -----------------------------------------------------------------

// remindedUser wants reminders and has a device for them.
type remindedUser struct {
	id      int64
	zone    *time.Location
	checked time.Time // until then, everything was looked at
	since   time.Time // nothing before that is of interest
}

func (s *Store) reminded(ctx context.Context) (list []remindedUser, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT u.id, u.time_zone, u.reminders_checked_at, u.reminders_since FROM users AS u
		WHERE u.reminders AND EXISTS (SELECT 1`+alive+`AND d.user_id = u.id) ORDER BY u.id`, db.Timestamp(time.Now()))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var u remindedUser
		var zone string
		var checked, since int64
		if err := rows.Scan(&u.id, &zone, &checked, &since); err != nil {
			return nil, err
		}
		if u.zone, err = time.LoadLocation(zone); err != nil {
			u.zone = time.UTC
		}
		u.checked, u.since = time.Unix(checked, 0), time.Unix(since, 0)
		list = append(list, u)
	}
	return list, rows.Err()
}

// markShown reports whether this is the first time.
func (s *Store) markShown(ctx context.Context, userID int64, r calendar.Reminder) (first bool, err error) {
	expires := r.At
	if r.End.After(expires) {
		expires = r.End
	}
	return db.Changed(s.db.ExecContext(ctx, `INSERT OR IGNORE INTO shown_reminders (user_id, mark, expires_at) VALUES (?, ?, ?)`,
		userID, r.Mark, expires.Add(48*time.Hour).Unix()))
}

func (s *Store) setChecked(ctx context.Context, userID int64, now time.Time) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE users SET reminders_checked_at = ? WHERE id = ?`, now.Unix(), userID); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM shown_reminders WHERE expires_at < ?`, now.Unix())
	return err
}
