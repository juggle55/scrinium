package calendar

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore"
)

func (b *editBench) readOnly(on bool) {
	b.T.Helper()
	if err := b.store.SetReadOnly(context.Background(), 1, b.calendar, on); err != nil {
		b.T.Fatal(err)
	}
}

// TestReadOnlyCalendarGetsNoRequests has a calendar that the server lets the user write,
// but the user has made read-only.
func TestReadOnlyCalendarGetsNoRequests(t *testing.T) {
	eachEditor(t, func(b *editBench) {
		t, ctx := b.T, context.Background()
		b.account()
		series := b.create(ics.Change{Title: ptr("Edit series"), Times: at("2026-03-02T09:00", "2026-03-02T10:00"),
			Repeat: &ics.Repeat{Unit: ics.EveryDay, Interval: 1, Count: 5}})
		single := b.create(ics.Change{Title: ptr("Edit single"), Times: at("2026-03-02T12:00", "2026-03-02T13:00")})
		gone := b.create(ics.Change{Title: ptr("Edit gone"), Times: at("2026-03-02T14:00", "2026-03-02T15:00")})
		undo, err := b.remove(gone, "")
		if err != nil {
			t.Fatal(err)
		}
		invitation := message("REQUEST", meeting("05", "1"))
		if _, err := b.answer(invitation, InvitationAnswer{Decision: Accept}); err != nil {
			t.Fatal(err)
		}
		if b.Count(`SELECT COALESCE(invitation_calendar, 0) FROM users WHERE id = 1`) != int(b.calendar) {
			t.Error("the calendar of the last answer is not remembered")
		}
		var next string // the second one of the series
		period, err := b.store.Events(ctx, 1, time.Date(2026, 3, 3, 0, 0, 0, 0, time.UTC), time.Date(2026, 3, 4, 0, 0, 0, 0, time.UTC), time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range period.Events {
			if e.EventID == series.EventID {
				next = e.Key
			}
		}
		b.Settle()
		if len(b.server.Changes()) == 0 {
			t.Fatal("nothing was recorded")
		}

		b.readOnly(true)
		// In a tab that still shows the calendar as it was:
		x := ics.Change{Title: ptr("Edit x"), Times: at("2026-03-01T09:00", "2026-03-01T10:00")}
		for what, do := range map[string]func() error{
			"create": func() error {
				_, err := b.editor.Create(ctx, 1, NewEvent{CalendarID: b.calendar, Change: x}, time.UTC)
				return err
			},
			"change": func() error { _, err := b.change(single, EventChange{Change: x}); return err },
			"change one": func() error {
				_, err := b.change(series, EventChange{Key: next, Only: true, Change: title("Edit y")})
				return err
			},
			"change following": func() error {
				_, err := b.change(series, EventChange{Key: next, Following: true, Change: title("Edit y")})
				return err
			},
			"delete":     func() error { _, err := b.remove(single, ""); return err },
			"delete one": func() error { _, err := b.remove(series, next); return err },
			"undo":       func() error { _, err := b.editor.Undo(ctx, 1, undo, time.UTC); return err },
			"invite": func() error {
				_, err := b.editor.Invite(ctx, 1, single.EventID, single.ETag, true, time.Now(), time.UTC)
				return err
			},
			"answer again": func() error {
				_, err := b.answer(invitation, InvitationAnswer{Decision: Decline, Keep: true})
				return err
			},
			"answer something new": func() error {
				other := invitation
				other.Data = strings.Replace(other.Data, "UID:meeting", "UID:another", 1)
				_, err := b.answer(other, InvitationAnswer{Decision: Accept})
				return err
			},
			"rename":          func() error { return b.editor.ChangeCalendar(ctx, 1, b.calendar, ptr("Edit renamed"), nil) },
			"delete calendar": func() error { return b.editor.DeleteCalendar(ctx, 1, b.calendar, "Edit") },
		} {
			if err := do(); !errors.Is(err, davstore.ErrReadOnly) {
				t.Errorf("%s: %v", what, err)
			}
		}
		b.Now(1)
		b.Settle()
		if got := b.server.Changes(); len(got) != 0 {
			t.Errorf("the server was asked for %q", got)
		}

		// It is not the one for invitations any more, and none that can be written.
		if b.Count(`SELECT COUNT(*) FROM users WHERE id = 1 AND invitation_calendar IS NOT NULL`) != 0 {
			t.Error("still the calendar for invitations")
		}
		other := invitation
		other.Data = strings.Replace(other.Data, "UID:meeting", "UID:another", 1)
		if v := b.invitation(other); v.CalendarID == b.calendar {
			t.Error("proposed for an invitation")
		}
		if v := b.invitation(invitation); !v.ReadOnly {
			t.Error("the answer can still be changed")
		}
		if e, err := b.store.Event(ctx, 1, series.EventID, next, time.UTC); err != nil || e.CanFollow {
			t.Errorf("dividing the series is offered: %v", err)
		}

		b.readOnly(false)
		if _, err := b.change(single, EventChange{Change: title("Edit again")}); err != nil {
			t.Errorf("after switching back: %v", err)
		}
		if got := b.server.Changes(); len(got) != 1 {
			t.Errorf("after switching back: %q", got)
		}
	})
}

// TestReadOnlyByServerOrUser has all four combinations, before and after a sync that
// changes what the server says.
func TestReadOnlyByServerOrUser(t *testing.T) {
	sim := davtest.NewSim(t)
	for _, name := range []string{"neither", "server", "user", "both"} {
		sim.Set("alice", name, name)
	}
	sim.SetReadOnly("alice", "server")
	sim.SetReadOnly("alice", "both")
	b := newBench(t, sim.URL)
	b.Login(1, "alice", davtest.SimPassword)
	b.Settle()
	ctx := t.Context()
	list := func() map[string]Calendar {
		t.Helper()
		all, err := b.store.Calendars(ctx, 1)
		if err != nil || len(all) != 4 {
			t.Fatal(all, err)
		}
		out := map[string]Calendar{}
		for _, c := range all {
			out[c.Name] = c
		}
		return out
	}
	editor := davstore.NewEditor(b.Store, b.Sync, Kind)
	check := func(when string, byServer ...string) {
		t.Helper()
		for name, c := range list() {
			server, user := strings.Contains(strings.Join(byServer, " "), name), name == "user" || name == "both"
			if c.ReadOnly != (server || user) || c.ServerReadOnly != server {
				t.Errorf("%s: %+v", when, c)
			}
			if _, err := editor.Target(ctx, 1, c.ID); errors.Is(err, davstore.ErrReadOnly) != (server || user) {
				t.Errorf("%s: writing into %s: %v", when, name, err)
			}
		}
	}
	for _, name := range []string{"user", "both"} {
		if err := b.store.SetReadOnly(ctx, 1, list()[name].ID, true); err != nil {
			t.Fatal(err)
		}
	}
	check("at first", "server", "both")
	b.Now(1)
	b.Settle()
	check("after a sync", "server", "both")

	// The server changes its mind about all of them.
	for _, name := range []string{"neither", "user"} {
		sim.SetReadOnly("alice", name)
	}
	for _, name := range []string{"server", "both"} {
		sim.SetWritable("alice", name)
	}
	b.Now(1)
	b.Settle()
	check("the other way round", "neither", "user")
	b.Restart()
	b.Settle()
	check("after a restart", "neither", "user")

	if err := b.store.SetReadOnly(ctx, 2, list()["both"].ID, false); !errors.Is(err, davstore.ErrNoCollection) {
		t.Errorf("of someone else: %v", err)
	}
}
