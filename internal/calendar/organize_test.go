package calendar

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/invalid"
)

func invited(addrs ...string) *[]ics.Participant {
	out := []ics.Participant{}
	for _, a := range addrs {
		out = append(out, ics.Participant{Addr: a})
	}
	return &out
}

func letterText(list []Letter) string {
	var out []string
	for _, l := range list {
		out = append(out, fmt.Sprintf("%s %s", l.Kind, l.To.Addr))
	}
	return strings.Join(out, ", ")
}

func TestInviting(t *testing.T) {
	eachEditor(t, func(b *editBench) {
		b.account()
		b.Exec(`UPDATE senders SET name = 'Me' WHERE id = 1`)
		ctx := context.Background()
		year := fmt.Sprint(time.Now().Year() + 1)
		change := ics.Change{Title: ptr("Edit party"), Times: at(year+"-03-02T10:00", year+"-03-02T11:00"), Attendees: invited("bob@x.test", "BOB@x.test", "me@x.test", "carol@x.test"),
			Reminder: &ics.ReminderChange{SecondsBefore: ptr(int64(600))}}
		create := func(notify Notify, sender int64) (Saved, error) {
			return b.editor.Create(ctx, 1, NewEvent{CalendarID: b.calendar, Change: change, SenderID: sender, Notify: notify}, time.UTC)
		}
		count := func() int { return b.Count(`SELECT COUNT(*) FROM events`) }
		before := count()
		var ask *NotifyRequired
		var wrong *invalid.Error
		if _, err := create(AskFirst, 1); !errors.As(err, &ask) || len(ask.Notices) != 2 || count() != before {
			t.Fatalf("asks first: %v", err)
		}
		for _, sender := range []int64{0, 2} { // 2 is Bob's
			if _, err := create(SendNotices, sender); !errors.As(err, &wrong) {
				t.Errorf("from sender %d: %v", sender, err)
			}
		}
		b.server.Break("*", "")
		if saved, err := create(SendNotices, 1); err == nil || len(saved.Letters) != 0 {
			t.Errorf("without the server: %v, %s", err, letterText(saved.Letters))
		}
		b.server.Break("", "")

		saved, err := create(SendNotices, 1)
		if err != nil || letterText(saved.Letters) != "invite bob@x.test, invite carol@x.test" || saved.Letters[0].SenderID != 1 || saved.Letters[0].Event.Title != "Edit party" {
			t.Fatalf("%v, %s", err, letterText(saved.Letters))
		}
		e := saved.Event
		if e.SenderID != 1 || e.Unsent != 0 || e.Mine != nil || e.Organizer.Name != "Me" || len(e.Attendees) != 3 || e.Attendees[1].Told != ics.ToldCurrent {
			t.Errorf("created %+v", e)
		}
		b.Settle()

		// Only the reminder: nobody hears of it. Moved: everyone, or nobody.
		if saved, err = b.change(e, EventChange{Change: ics.Change{Reminder: &ics.ReminderChange{}}}); err != nil || len(saved.Letters) != 0 {
			t.Fatalf("reminder: %v, %s", err, letterText(saved.Letters))
		}
		move := ics.Change{Times: at(year+"-03-03T10:00", year+"-03-03T11:00")}
		if _, err = b.change(saved.Event, EventChange{Change: move}); !errors.As(err, &ask) || len(ask.Notices) != 2 {
			t.Fatalf("moving asks: %v", err)
		}
		if saved, err = b.change(saved.Event, EventChange{Change: move, Notify: StaySilent}); err != nil || len(saved.Letters) != 0 || saved.Event.Unsent != 2 || saved.Event.Attendees[1].Told != ics.ToldOld {
			t.Fatalf("moved in silence: %v %+v", err, saved.Event)
		}
		letters, err := b.editor.Invite(ctx, 1, e.EventID, saved.Event.ETag, false, time.Now(), time.UTC)
		if err != nil || letterText(letters) != "update bob@x.test, update carol@x.test" {
			t.Fatalf("made up for: %v, %s", err, letterText(letters))
		}
		event := func() EventDetails {
			t.Helper()
			e, err := b.store.Event(ctx, 1, e.EventID, "", time.UTC)
			if err != nil {
				t.Fatal(err)
			}
			return e
		}
		if letters, err = b.editor.Invite(ctx, 1, e.EventID, event().ETag, false, time.Now(), time.UTC); err != nil || len(letters) != 0 {
			t.Errorf("nothing left: %v, %s", err, letterText(letters))
		}
		if letters, err = b.editor.Invite(ctx, 1, e.EventID, event().ETag, true, time.Now(), time.UTC); err != nil || len(letters) != 2 {
			t.Errorf("once more: %v, %s", err, letterText(letters))
		}

		// Bob answers. Meanwhile, something else has changed on the server.
		uid := strings.Split(strings.Split(letters[0].Calendar, "UID:")[1], "\r\n")[0]
		reply := func(from, named, status string, minute int) InvitationMail {
			return InvitationMail{Method: "REPLY", From: from, Data: strings.ReplaceAll(fmt.Sprintf("BEGIN:VCALENDAR\nVERSION:2.0\nMETHOD:REPLY\nBEGIN:VEVENT\nUID:%s\nORGANIZER:mailto:me@x.test\n"+
				"ATTENDEE;PARTSTAT=%s:mailto:%s\nSEQUENCE:1\nDTSTAMP:20270101T00%02d00Z\nCOMMENT:Fine\nEND:VEVENT\nEND:VCALENDAR\n", uid, status, named, minute), "\n", "\r\n")}
		}
		enter := func(mail InvitationMail, participant string) error {
			_, _, err := b.editor.AnswerInvitation(ctx, 1, mail, InvitationAnswer{Decision: EnterAnswer, Participant: participant}, time.Now(), time.UTC)
			return err
		}
		yes := reply("bob@x.test", "bob@x.test", "ACCEPTED", 1)
		if v := b.invitation(yes); v.State != InvitationNewer || v.Answerer == nil || v.Answerer.Participant != "bob@x.test" || v.Doubt != NoDoubt || v.Event.Title != "Edit party" || v.Comment != "Fine" {
			t.Fatalf("bob answers: %+v %+v", v, v.Answerer)
		}
		var data, path string
		if err := b.DB.QueryRow(`SELECT data, path FROM dav_objects WHERE id = ?`, e.EventID).Scan(&data, &path); err != nil {
			t.Fatal(err)
		}
		if status := b.server.Do(t, "PUT", path, strings.Replace(data, "SUMMARY:Edit party", "SUMMARY:Edit feast", 1)); status >= 300 {
			t.Fatalf("PUT: %d", status)
		}
		if err := enter(yes, "bob@x.test"); err != nil {
			t.Fatal(err)
		}
		if e := event(); e.Title != "Edit feast" || e.Attendees[1].Status != "accepted" || e.Attendees[1].Comment != "Fine" {
			t.Errorf("bob's answer: %+v", e)
		}
		if v := b.invitation(yes); v.State != InvitationSame {
			t.Errorf("entered: %s", v.State)
		}
		if err := enter(yes, "bob@x.test"); !errors.Is(err, ErrInvitationChanged) {
			t.Errorf("twice: %v", err)
		}
		if err := enter(reply("bob@x.test", "bob@x.test", "DECLINED", 0), "bob@x.test"); !errors.Is(err, ErrInvitationChanged) {
			t.Errorf("an older one: %v", err)
		}
		// Carol answers from home, a friend without an invitation.
		home := reply("carol@x.test", "carol@home.test", "DECLINED", 1)
		if v := b.invitation(home); v.Answerer.Participant != "carol@x.test" || v.Doubt != OtherSender {
			t.Errorf("carol: %+v", v.Answerer)
		}
		if err := enter(home, "carol@x.test"); err != nil {
			t.Error(err)
		}
		if err := enter(reply("private@home.test", "private@home.test", "TENTATIVE", 2), "carol@x.test"); err != nil {
			t.Error(err)
		}
		if v := b.invitation(reply("private@home.test", "private@home.test", "TENTATIVE", 2)); v.State != InvitationSame || v.Answerer.Participant != "carol@x.test" {
			t.Errorf("carol from home, once more: %s %+v", v.State, v.Answerer)
		}
		if err := enter(reply("carol@x.test", "carol@x.test", "DECLINED", 3), "carol@x.test"); err != nil {
			t.Error(err)
		}
		friend := reply("friend@x.test", "friend@x.test", "ACCEPTED", 1)
		if v := b.invitation(friend); v.State != InvitationNew || v.Answerer.Participant != "" {
			t.Errorf("a friend: %+v %+v", v, v.Answerer)
		}
		if err := enter(friend, "stranger@x.test"); !errors.Is(err, ErrInvitationChanged) {
			t.Errorf("for nobody: %v", err)
		}
		if err := enter(friend, ""); err != nil {
			t.Error(err)
		}
		if e := event(); len(e.Attendees) != 4 || e.Attendees[2].Status != "declined" || e.Attendees[3].Told != ics.ToldNothing {
			t.Errorf("all answers: %+v", e.Attendees)
		}

		// Deleted: with cancellations there is no way back.
		remove := func(notify Notify) (string, []Letter, error) {
			now := event()
			return b.editor.Delete(ctx, 1, e.EventID, EventRemoval{ETag: now.ETag, Notify: notify}, time.UTC)
		}
		if _, _, err := remove(AskFirst); !errors.As(err, &ask) || len(ask.Notices) != 2 {
			t.Errorf("deleting asks: %v", err)
		}
		undo, letters, err := remove(StaySilent)
		if err != nil || undo == "" || len(letters) != 0 {
			t.Fatalf("deleted in silence: %v", err)
		}
		back, err := b.editor.Undo(ctx, 1, undo, time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		e.EventID = back.Event.EventID
		if undo, letters, err = remove(SendNotices); err != nil || undo != "" || letterText(letters) != "cancel bob@x.test, cancel carol@x.test" {
			t.Errorf("deleted: %q %v %s", undo, err, letterText(letters))
		}
		if v := b.invitation(yes); v.State != InvitationGone {
			t.Errorf("an answer to nothing: %s", v.State)
		}
	})
}

// Events of someone else can only be changed where it concerns nobody else.
func TestEventsOfOthers(t *testing.T) {
	eachEditor(t, func(b *editBench) {
		b.account()
		if _, err := b.answer(message("REQUEST", meeting("05", "1")), InvitationAnswer{Decision: Accept}); err != nil {
			t.Fatal(err)
		}
		e := *b.invitation(message("REQUEST", meeting("05", "1"))).Stored
		var wrong *invalid.Error
		for name, c := range map[string]ics.Change{"title": title("x"), "time": {Times: at("2026-01-06T10:00", "2026-01-06T11:00")}, "people": {Attendees: invited("a@x.test")}} {
			if _, err := b.change(e, EventChange{Change: c, SenderID: 1, Notify: SendNotices}); !errors.As(err, &wrong) {
				t.Errorf("%s: %v", name, err)
			}
		}
		saved, err := b.change(e, EventChange{Change: ics.Change{Reminder: &ics.ReminderChange{SecondsBefore: ptr(int64(60))}}})
		if err != nil || len(saved.Letters) != 0 || len(saved.Event.Reminders) != 1 || saved.Event.SenderID != 0 {
			t.Errorf("reminder: %v %+v", err, saved)
		}
		if _, err := b.editor.Invite(context.Background(), 1, e.EventID, saved.Event.ETag, true, time.Now(), time.UTC); !errors.As(err, &wrong) {
			t.Errorf("invites to it: %v", err)
		}
		if undo, letters, err := b.editor.Delete(context.Background(), 1, e.EventID, EventRemoval{ETag: saved.Event.ETag}, time.UTC); err != nil || undo == "" || len(letters) != 0 {
			t.Errorf("deleted: %v", err)
		}
		if b.titles(1) != "" {
			t.Errorf("left: %s", b.titles(1))
		}
	})
}
