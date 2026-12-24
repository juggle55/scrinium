package calendar

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/invalid"
)

var inviteNow = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

// message is a mail from the organizer unless the test says something else.
func message(method, lines string) InvitationMail {
	text := "BEGIN:VCALENDAR\nVERSION:2.0\nPRODID:x\nMETHOD:" + method + "\nBEGIN:VEVENT\nUID:meeting\nORGANIZER:mailto:boss@x.test\n" +
		"ATTENDEE;PARTSTAT=ACCEPTED:mailto:boss@x.test\nATTENDEE;PARTSTAT=NEEDS-ACTION;RSVP=TRUE:mailto:me+work@x.test\n" + lines + "END:VEVENT\nEND:VCALENDAR\n"
	return InvitationMail{Data: strings.ReplaceAll(text, "\n", "\r\n"), Method: method, From: "Boss@x.test"}
}

func meeting(day, sequence string) string {
	return "SUMMARY:Edit meeting\nDTSTART:202601" + day + "T090000Z\nDTEND:202601" + day + "T100000Z\nSEQUENCE:" + sequence + "\nDTSTAMP:20260101T00000" + sequence + "Z\n"
}

func (b *bench) account() {
	b.Exec(`INSERT INTO accounts (id, user_id, display_name, email, imap_host, smtp_host, username) VALUES (1, 1, 'a', 'me@x.test', 'x', 'x', 'a'), (2, 2, 'b', 'other@x.test', 'x', 'x', 'b')`)
}

func (b *bench) invitation(mail InvitationMail) *Invitation {
	b.T.Helper()
	v, err := b.store.Invitation(context.Background(), 1, mail, inviteNow, time.UTC)
	if err != nil {
		b.T.Fatal(err)
	}
	return v
}

// answer decides about a message as the page shows it.
func (b *editBench) answer(mail InvitationMail, a InvitationAnswer) (*ReplyMail, error) {
	b.T.Helper()
	a.Version, a.CalendarID = b.invitation(mail).Version, b.calendar
	reply, _, err := b.editor.AnswerInvitation(context.Background(), 1, mail, a, inviteNow, time.UTC)
	return reply, err
}

func TestInvitations(t *testing.T) {
	eachEditor(t, func(b *editBench) {
		b.account()
		must := func(reply *ReplyMail, err error) *ReplyMail {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
			return reply
		}
		first := message("REQUEST", meeting("05", "1"))
		if v := b.invitation(first); v.State != InvitationNew || v.Mine == nil || v.Mine.Address != "me+work@x.test" || v.Mine.SenderID != 1 || !v.CanAnswer || v.Doubt != NoDoubt {
			t.Errorf("new: %+v %+v", v, v.Mine)
		}
		b.check("")
		reply := must(b.answer(first, InvitationAnswer{Decision: Accept, Comment: " Fine "}))
		if reply.To != "boss@x.test" || reply.SenderID != 1 || reply.Comment != "Fine" || !strings.Contains(reply.Calendar, "ATTENDEE;PARTSTAT=ACCEPTED:mailto:me+work@x.test") {
			t.Errorf("reply %+v", reply)
		}
		b.check("Edit meeting")
		v := b.invitation(first)
		if v.State != InvitationSame || v.Mine.Status != "accepted" || v.Stored == nil || v.CalendarID != b.calendar {
			t.Errorf("accepted: %+v", v)
		}

		// Another decision about the same message, and from the calendar.
		must(b.answer(first, InvitationAnswer{Decision: Maybe}))
		e, err := b.store.Event(context.Background(), 1, v.Stored.EventID, "", time.UTC)
		if err != nil || e.Mine == nil || e.Mine.Status != "tentative" || e.Declined {
			t.Fatalf("%+v %v", e.Mine, err)
		}
		reply = must(b.editor.Answer(context.Background(), 1, e.EventID, EventAnswer{Decision: Decline, ETag: e.ETag, Key: e.Key, Keep: true}, inviteNow, time.UTC))
		if !strings.Contains(reply.Calendar, "PARTSTAT=DECLINED") || !strings.Contains(reply.Calendar, "SEQUENCE:1") {
			t.Errorf("declined from the calendar: %s", reply.Calendar)
		}
		b.check("Edit meeting")

		// The user adds a reminder. The organizer moves the event.
		e, _ = b.store.Event(context.Background(), 1, e.EventID, "", time.UTC)
		if !e.Declined {
			t.Error("does not look declined")
		}
		if _, err := b.change(e, EventChange{Change: ics.Change{Reminder: &ics.ReminderChange{SecondsBefore: ptr(int64(900))}}}); err != nil {
			t.Fatal(err)
		}
		moved := message("REQUEST", meeting("06", "2"))
		if v = b.invitation(moved); v.State != InvitationNewer || !v.Rescheduled || !slices.Equal(v.Changes, []ChangedField{ChangedTime}) || v.Stored.Start != "2026-01-05T09:00:00Z" {
			t.Errorf("moved: %+v", v)
		}
		if _, err := b.answer(moved, InvitationAnswer{Decision: StoreChange}); !errors.Is(err, ErrInvitationChanged) {
			t.Errorf("a new time needs an answer: %v", err)
		}
		must(b.answer(moved, InvitationAnswer{Decision: Accept}))
		e, _ = b.store.Event(context.Background(), 1, e.EventID, "", time.UTC)
		if e.Start != "2026-01-06T09:00:00Z" || len(e.Reminders) != 1 || e.Mine.Status != "accepted" {
			t.Errorf("after moving: %+v", e)
		}
		if v = b.invitation(first); v.State != InvitationOutdated {
			t.Errorf("the first message is %s", v.State)
		}
		if _, err := b.answer(first, InvitationAnswer{Decision: Accept}); !errors.Is(err, ErrInvitationChanged) {
			t.Errorf("an outdated message: %v", err)
		}

		// Only the place is new: no answer needed.
		room := message("REQUEST", "LOCATION:Room\n"+meeting("06", "3"))
		if reply := must(b.answer(room, InvitationAnswer{Decision: StoreChange})); reply != nil {
			t.Errorf("answers %+v", reply)
		}
		if e, _ = b.store.Event(context.Background(), 1, e.EventID, "", time.UTC); e.Location != "Room" || e.Mine.Status != "accepted" {
			t.Errorf("new place: %+v", e)
		}
		b.check("Edit meeting")

		// Cancelled.
		cancel := message("CANCEL", "STATUS:CANCELLED\nSEQUENCE:4\nDTSTAMP:20260101T000004Z\n")
		if v = b.invitation(cancel); v.State != InvitationNewer || v.Event.Title != "Edit meeting" || v.NoTime {
			t.Errorf("cancelled: %+v", v)
		}
		_, undo, err := b.editor.AnswerInvitation(context.Background(), 1, cancel, InvitationAnswer{Decision: RemoveEvent, Version: v.Version}, inviteNow, time.UTC)
		if err != nil || undo == "" {
			t.Fatalf("remove: %q %v", undo, err)
		}
		b.check("")
		if v = b.invitation(cancel); v.State != InvitationGone {
			t.Errorf("afterwards: %s", v.State)
		}

		// Declined and left out, before and after storing.
		must(b.answer(first, InvitationAnswer{Decision: Decline}))
		b.check("")
		must(b.answer(first, InvitationAnswer{Decision: Accept}))
		reply = must(b.answer(first, InvitationAnswer{Decision: Decline}))
		if !strings.Contains(reply.Calendar, "PARTSTAT=DECLINED") {
			t.Errorf("declined: %s", reply.Calendar)
		}
		b.check("")
	})
}

func TestInvitedToASeries(t *testing.T) {
	eachEditor(t, func(b *editBench) {
		b.account()
		series := message("REQUEST", strings.Replace(meeting("05", "1"), "SEQUENCE", "RRULE:FREQ=DAILY;COUNT=3\nSEQUENCE", 1))
		if _, err := b.answer(series, InvitationAnswer{Decision: Accept}); err != nil {
			t.Fatal(err)
		}
		one := message("REQUEST", "RECURRENCE-ID:20260106T090000Z\n"+strings.Replace(meeting("08", "2"), "meeting", "moved", 1))
		if v := b.invitation(one); v.State != InvitationNewer || v.Count != 1 || v.Stored == nil || v.Stored.Start != "2026-01-06T09:00:00Z" {
			t.Errorf("one of them: %+v", v)
		}
		if _, err := b.answer(one, InvitationAnswer{Decision: Maybe}); err != nil {
			t.Fatal(err)
		}
		b.check("Edit meeting,Edit meeting,Edit moved")
		if _, err := b.answer(message("CANCEL", "RECURRENCE-ID:20260107T090000Z\nSTATUS:CANCELLED\nSEQUENCE:3\n"), InvitationAnswer{Decision: RemoveEvent}); err != nil {
			t.Fatal(err)
		}
		b.check("Edit meeting,Edit moved")
		e := b.invitation(series).Stored
		reply, err := b.editor.Answer(context.Background(), 1, e.EventID, EventAnswer{Decision: Decline, ETag: e.ETag, Key: "20260106T090000Z", Only: true}, inviteNow, time.UTC)
		if err != nil || !strings.Contains(reply.Calendar, "RECURRENCE-ID:20260106T090000Z") {
			t.Fatalf("%+v %v", reply, err)
		}
		b.check("Edit meeting")
	})
}

// If the calendar does not have it, there is nothing to send.
func TestAnswerWithoutTheServer(t *testing.T) {
	eachEditor(t, func(b *editBench) {
		b.account()
		first := message("REQUEST", meeting("05", "1"))
		b.server.Break("*", "")
		if reply, err := b.answer(first, InvitationAnswer{Decision: Accept}); err == nil || reply != nil {
			t.Errorf("answers %+v, %v", reply, err)
		}
		b.server.Break("", "PUT") // it arrives, but nobody says so
		if reply, err := b.answer(first, InvitationAnswer{Decision: Accept}); err != nil || reply == nil {
			t.Errorf("answers %+v, %v", reply, err)
		}
		b.server.Break("", "")
		b.Settle()
		b.check("Edit meeting")

		// Someone else is faster: the user has to look again.
		v := b.invitation(first)
		current, err := b.store.Event(context.Background(), 1, v.Stored.EventID, "", time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := b.change(current, EventChange{Change: ics.Change{Reminder: &ics.ReminderChange{SecondsBefore: ptr(int64(60))}}}); err != nil {
			t.Fatal(err)
		}
		if reply, _, err := b.editor.AnswerInvitation(context.Background(), 1, first, InvitationAnswer{Decision: Decline, Version: v.Version}, inviteNow, time.UTC); !errors.Is(err, ErrInvitationChanged) || reply != nil {
			t.Errorf("an old version: %+v %v", reply, err)
		}
		b.Settle()

		// The event is on the server, but not in the copy yet.
		other := InvitationMail{Data: strings.Replace(first.Data, "UID:meeting", "UID:other", 1), Method: "REQUEST", From: first.From}
		b.put("other.ics", strings.Replace(other.Data, "METHOD:REQUEST\r\n", "", 1))
		if reply, err := b.answer(other, InvitationAnswer{Decision: Accept}); !errors.Is(err, ErrAlreadyThere) || reply != nil {
			t.Errorf("already there: %+v %v", reply, err)
		}
		b.Settle()
		if v := b.invitation(other); v.State != InvitationSame {
			t.Errorf("after the sync: %s", v.State)
		}
	})
}

func TestWhomToBelieve(t *testing.T) {
	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "A")
	sim.Set("alice", "r", "Read")
	sim.SetReadOnly("alice", "r")
	sim.Set("alice", "h", "Hidden")
	stored := message("REQUEST", meeting("05", "1")).Data
	stored = strings.Replace(strings.Replace(stored, "METHOD:REQUEST\r\n", "", 1), "ORGANIZER:", "ORGANIZER;SENT-BY=\"mailto:office@x.test\":", 1)
	sim.Put("alice", "a", "m", stored)
	sim.Put("alice", "r", "n", strings.Replace(stored, "UID:meeting", "UID:readonly", 1))
	sim.Put("alice", "a", "busy", davtest.Event("busy", "20260106T093000Z", "Busy", "DTEND:20260106T094000Z"))
	sim.Put("alice", "a", "after", davtest.Event("after", "20260106T100000Z", "After", "DTEND:20260106T110000Z"))
	sim.Put("alice", "h", "hidden", davtest.Event("hidden", "20260106T093000Z", "Hidden", "DTEND:20260106T094000Z"))
	b := &editBench{bench: newBench(t, sim.URL)}
	b.Login(1, "alice", davtest.SimPassword)
	b.Wait("events", func() bool { return b.Count(`SELECT COUNT(*) FROM events`) == 5 })
	b.Settle()
	b.Exec(`UPDATE dav_collections SET hidden = 1 WHERE name = 'Hidden'`)
	b.account()
	b.editor, b.calendar = NewEditor(b.store, b.Sync), b.CollectionID("A")

	moved := message("REQUEST", meeting("06", "2"))
	with := func(m InvitationMail, from string, replace ...string) InvitationMail {
		m.From, m.Data = from, strings.NewReplacer(replace...).Replace(m.Data)
		return m
	}
	const organizer = "ORGANIZER:mailto:boss@x.test"
	for _, c := range []struct {
		name  string
		mail  InvitationMail
		state InvitationState
		doubt Doubt
	}{
		{"the organizer", moved, InvitationNewer, NoDoubt},
		{"their office, as stored", with(moved, "office@x.test"), InvitationNewer, NoDoubt},
		{"someone else", with(moved, "evil@x.test"), InvitationNewer, OtherOrganizer},
		{"someone who claims to be the office", with(moved, "evil@x.test", organizer, `ORGANIZER;SENT-BY="mailto:evil@x.test":mailto:boss@x.test`), InvitationNewer, OtherOrganizer},
		{"another organizer", with(moved, "evil@x.test", organizer, "ORGANIZER:mailto:evil@x.test"), InvitationNewer, OtherOrganizer},
		{"a forged cancellation", with(message("CANCEL", "STATUS:CANCELLED\nSEQUENCE:2\n"), "evil@x.test"), InvitationNewer, OtherOrganizer},
		{"new, from a service", with(moved, "service@x.test", "UID:meeting", "UID:new"), InvitationNew, OtherSender},
		{"new, from the office", with(moved, "office@x.test", "UID:meeting", "UID:new", organizer, `ORGANIZER;SENT-BY="mailto:office@x.test":mailto:boss@x.test`), InvitationNew, NoDoubt},
		{"my own", with(moved, "me@x.test", organizer, "ORGANIZER:mailto:me@x.test"), InvitationOwn, NoDoubt},
		{"cancelled for others", with(message("CANCEL", "SEQUENCE:2\n"), "boss@x.test", "me+work@x.test", "carol@x.test"), InvitationOthers, NoDoubt},
		{"cancelled, but unknown", with(message("CANCEL", "STATUS:CANCELLED\n"), "boss@x.test", "UID:meeting", "UID:new"), InvitationGone, NoDoubt},
		{"over", with(moved, "boss@x.test", "UID:meeting", "UID:new", "20260106T", "20251206T"), InvitationOver, NoDoubt},
		{"an answer", message("REPLY", meeting("05", "1")), InvitationNothing, NoDoubt},
		{"something else", message("COUNTER", meeting("05", "1")), InvitationNothing, NoDoubt},
		{"broken", InvitationMail{Data: "x", Method: "REQUEST"}, InvitationNothing, NoDoubt},
	} {
		if v := b.invitation(c.mail); v.State != c.state || v.Doubt != c.doubt {
			t.Errorf("%s: %s %q, want %s %q", c.name, v.State, v.Doubt, c.state, c.doubt)
		}
	}
	if v := b.invitation(with(moved, "boss@x.test", "UID:meeting", "UID:readonly")); !v.ReadOnly {
		t.Error("the calendar is read-only")
	}
	if v := b.invitation(moved); len(v.Meanwhile) != 1 || v.Meanwhile[0].Title != "Busy" {
		t.Errorf("meanwhile: %+v", v.Meanwhile)
	}

	forged := with(moved, "evil@x.test")
	if _, err := b.answer(forged, InvitationAnswer{Decision: Accept}); !errors.Is(err, ErrInvitationChanged) {
		t.Errorf("stored without a look at the doubt: %v", err)
	}
	if _, err := b.answer(forged, InvitationAnswer{Decision: Accept, Despite: true}); err != nil {
		t.Errorf("the user may go on: %v", err)
	}

	// Not invited: the user chooses the address, but only one of their own.
	guest := with(moved, "boss@x.test", "UID:meeting", "UID:guest", "me+work@x.test", "team@x.test")
	if v := b.invitation(guest); v.Mine != nil || !v.CanAnswer {
		t.Errorf("not invited: %+v", v)
	}
	var wrong *invalid.Error
	for _, sender := range []int64{0, 2} { // 2 is Bob's
		if _, err := b.answer(guest, InvitationAnswer{Decision: Accept, SenderID: sender}); !errors.As(err, &wrong) {
			t.Errorf("sender %d: %v", sender, err)
		}
	}
	if reply, err := b.answer(guest, InvitationAnswer{Decision: Accept, SenderID: 1}); err != nil || !strings.Contains(reply.Calendar, "ATTENDEE;PARTSTAT=ACCEPTED:mailto:me@x.test") {
		t.Errorf("%+v %v", reply, err)
	}
	// The organizer cannot be reached.
	if v := b.invitation(with(moved, "boss@x.test", "UID:meeting", "UID:x", organizer, "ORGANIZER:urn:uuid:1")); v.CanAnswer {
		t.Error("answers to nobody")
	}
	// Bob has nothing of it.
	if v, err := b.store.Invitation(context.Background(), 2, moved, inviteNow, time.UTC); err != nil || v.Stored != nil || v.Mine != nil {
		t.Errorf("bob: %+v %v", v, err)
	}
}
