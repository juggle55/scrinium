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
	"github.com/juggle55/scrinium/internal/invalid"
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
		if b.Count(`SELECT COALESCE(invitation_calendar, 0) FROM user_settings WHERE user_id = 1`) != int(b.calendar) {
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
		if b.Count(`SELECT COUNT(*) FROM user_settings WHERE user_id = 1 AND invitation_calendar IS NOT NULL`) != 0 {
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

// TestInvitedInAReadOnlyAccount answers and organizes with addresses that nothing can be
// sent from.
func TestInvitedInAReadOnlyAccount(t *testing.T) {
	eachEditor(t, func(b *editBench) {
		t, ctx := b.T, context.Background()
		b.account() // me@x.test is the sender 1
		b.Exec(`INSERT INTO accounts (id, user_id, name, color) VALUES (9, 1, 'second@x.test', ''); INSERT INTO logins (id, account_id, username) VALUES (9, 9, ''); INSERT INTO mail_settings (account_id, login_id, email, imap_host, smtp_host) VALUES (9, 9, 'second@x.test', '', '')`)
		other := int64(b.Count(`SELECT id FROM senders WHERE account_id = 9`))
		e, err := b.editor.Create(ctx, 1, NewEvent{CalendarID: b.calendar, SenderID: 1, Notify: SendNotices,
			Change: ics.Change{Title: ptr("Edit party"), Times: at("2099-03-02T10:00", "2099-03-02T11:00"), Attendees: invited("bob@x.test")}}, time.UTC)
		if err != nil || len(e.Letters) != 1 {
			t.Fatal(e, err)
		}
		b.Exec(`UPDATE accounts SET read_only = 1 WHERE id = (SELECT account_id FROM senders WHERE id = 1)`)

		// The user was invited, but the answer has to come from another address.
		mail := message("REQUEST", meeting("05", "1"))
		v := b.invitation(mail)
		if v.Mine == nil || v.Mine.SenderID != 0 || !strings.HasPrefix(v.Mine.Address, "me") {
			t.Fatalf("invited: %+v", v.Mine)
		}
		var wrong *invalid.Error
		b.server.Changes()
		for _, sender := range []int64{0, 1} {
			if _, err := b.answer(mail, InvitationAnswer{Decision: Accept, SenderID: sender}); !errors.As(err, &wrong) {
				t.Errorf("answered from %d: %v", sender, err)
			}
		}
		if got := b.server.Changes(); len(got) != 0 {
			t.Errorf("without an answer, the calendar was changed: %q", got)
		}
		reply, err := b.answer(mail, InvitationAnswer{Decision: Accept, SenderID: other})
		if err != nil || reply.SenderID != other || !strings.Contains(reply.Calendar, "mailto:"+v.Mine.Address) || strings.Contains(reply.Calendar, "second@x.test") {
			t.Fatalf("answered: %+v, %v", reply, err)
		}

		// The same later, from the calendar.
		stored := *b.invitation(mail).Stored
		again := EventAnswer{Decision: Maybe, ETag: stored.ETag, SenderID: 1}
		if _, err := b.editor.Answer(ctx, 1, stored.EventID, again, time.Now(), time.UTC); !errors.As(err, &wrong) {
			t.Errorf("answered from the read-only account: %v", err)
		}
		again.SenderID = other
		if reply, err := b.editor.Answer(ctx, 1, stored.EventID, again, time.Now(), time.UTC); err != nil || reply.SenderID != other {
			t.Errorf("answered from the calendar: %+v, %v", reply, err)
		}

		// The event of the user can change, but nobody can be told.
		move := EventChange{Change: ics.Change{Times: at("2099-03-03T10:00", "2099-03-03T11:00")}}
		var ask *NotifyRequired
		if _, err := b.change(e.Event, move); !errors.As(err, &ask) || !ask.OnlySilent || len(ask.Notices) != 1 {
			t.Errorf("asks: %v, %+v", err, ask)
		}
		move.Notify = SendNotices
		if _, err := b.change(e.Event, move); !errors.As(err, &wrong) || wrong.Reason[0].Code != "organizerReadOnly" {
			t.Errorf("told the participants: %v", err)
		}
		move.Notify = StaySilent
		saved, err := b.change(e.Event, move)
		if err != nil || len(saved.Letters) != 0 || saved.Event.Unsent != 1 || saved.Event.SenderID != 1 {
			t.Fatalf("changed silently: %+v, %v", saved, err)
		}
		if _, err := b.editor.Invite(ctx, 1, saved.Event.EventID, saved.Event.ETag, false, time.Now(), time.UTC); !errors.As(err, &wrong) {
			t.Errorf("invited: %v", err)
		}
		b.Exec(`UPDATE accounts SET read_only = 0`)
		if letters, err := b.editor.Invite(ctx, 1, saved.Event.EventID, saved.Event.ETag, false, time.Now(), time.UTC); err != nil || len(letters) != 1 {
			t.Errorf("made up for after switching back: %s, %v", letterText(letters), err)
		}
	})
}

// TestWhatCannotBeMoved is about lists: who has organized something decides.
func TestWhatCannotBeMoved(t *testing.T) {
	eachEditor(t, func(b *editBench) {
		b.account()
		event := func(name string, lines ...string) string {
			return davtest.Event("fixed-"+name, "20260105T090000Z", "Edit "+name, append(lines, "DTEND:20260105T100000Z")...)
		}
		b.put("alone.ics", event("alone"))
		b.put("mine.ics", event("mine", "ORGANIZER:mailto:me@x.test", "ATTENDEE:mailto:you@x.test"))
		b.put("plus.ics", event("plus", "ORGANIZER:MAILTO:ME+work@x.test", "ATTENDEE:mailto:you@x.test"))
		b.put("theirs.ics", event("theirs", "ORGANIZER:mailto:boss@x.test", "ATTENDEE:mailto:me@x.test"))
		b.Now(1)
		b.Settle()
		p, err := b.store.Events(context.Background(), 1, time.Date(2026, 1, 5, 0, 0, 0, 0, time.UTC), time.Date(2026, 1, 6, 0, 0, 0, 0, time.UTC), time.UTC)
		if err != nil {
			b.T.Fatal(err)
		}
		got := map[string]bool{}
		for _, e := range p.Events {
			got[e.Title] = e.Fixed
		}
		for name, want := range map[string]bool{"alone": false, "mine": false, "plus": false, "theirs": true} {
			if fixed, ok := got["Edit "+name]; !ok || fixed != want {
				b.T.Errorf("%s: %v, there: %v", name, fixed, ok)
			}
		}
	})
}
