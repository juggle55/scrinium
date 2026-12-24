package ics

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

const boss = "boss@example.test"

var (
	bob, carol = Participant{Name: "Bob, \"B\"", Addr: "bob@example.test"}, Participant{Addr: "carol@example.test", Optional: true}
	inviteTime = time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	own        = ownAddress(boss)
)

func people(list ...Participant) *[]Participant { return &list }

func tell(t *testing.T, before, after string) (notices []Notice, saved string) {
	t.Helper()
	notices, err := Notices(before, after, inviteTime)
	if err != nil {
		t.Fatal(err)
	}
	if after == "" {
		return notices, ""
	}
	if saved, err = Sent(after, notices, inviteTime); err != nil {
		t.Fatal(err)
	}
	return notices, saved
}

func summary(list []Notice) string {
	var out []string
	for _, n := range list {
		name, _, _ := strings.Cut(n.Addr, "@")
		s := string(n.Kind) + " " + name
		if n.only != nil {
			s += " " + strings.Join(n.only, "+")
		}
		out = append(out, s)
	}
	return strings.Join(out, ", ")
}

func organized(t *testing.T, c Change, list ...Participant) string {
	t.Helper()
	c.Attendees, c.Organizer = &list, &Participant{Name: "Boss", Addr: boss}
	if c.Times == nil {
		c.Times = &Times{Start: "2026-03-02T10:00", End: "2026-03-02T11:00", TimeZone: "Europe/Berlin"}
	}
	if c.Title == nil {
		c.Title = ptr("Meeting")
	}
	text, err := Create("meeting", c, inviteTime)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func reorganize(t *testing.T, data, key string, c Change) string {
	t.Helper()
	out, err := Edit(data, key, key != "", c, true, inviteTime.Add(time.Hour), own)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func sequence(t *testing.T, data string) string {
	t.Helper()
	e, err := newEditor(data, inviteTime)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, c := range e.cal.Children("VEVENT") {
		out = append(out, c.Value("SEQUENCE"))
	}
	return strings.Join(out, " ")
}

func answers(t *testing.T, data string) string {
	t.Helper()
	e, err := newEditor(data, inviteTime)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, c := range e.cal.Children("VEVENT") {
		for _, p := range c.Parts {
			if p.Prop != nil && p.Prop.Name == "ATTENDEE" {
				name, _, _ := strings.Cut(mailAddress(p.Prop.Value), "@")
				out = append(out, name+" "+strings.ToLower(p.Prop.Params.Get("PARTSTAT")))
			}
		}
	}
	return strings.Join(out, ", ")
}

func TestWhoGetsWhat(t *testing.T) {
	_, known := tell(t, "", organized(t, Change{}, bob, carol))
	answered := strings.ReplaceAll(known, "PARTSTAT=NEEDS-ACTION", "PARTSTAT=ACCEPTED")
	if first, _ := tell(t, "", organized(t, Change{}, bob, carol)); summary(first) != "invite bob, invite carol" {
		t.Errorf("new: %s", summary(first))
	}
	if n, _ := tell(t, "", organized(t, Change{})); len(n) != 0 || strings.Contains(organized(t, Change{}), "ORGANIZER") {
		t.Errorf("without participants: %s", summary(n))
	}
	later := &Times{Start: "2026-03-02T12:00", End: "2026-03-02T13:00", TimeZone: "Europe/Berlin"}
	for _, c := range []struct {
		name          string
		change        Change
		want          string
		sequence      string
		wantsAnswers  bool
		sameTimestamp bool
	}{
		{"title", Change{Title: ptr("x")}, "update bob, update carol", "0", false, false},
		{"place", Change{Location: ptr("x")}, "update bob, update carol", "0", false, false},
		{"description", Change{Description: ptr("x")}, "update bob, update carol", "0", false, false},
		{"time", Change{Times: later}, "update bob, update carol", "1", true, false},
		{"end", Change{Times: &Times{Start: "2026-03-02T10:00", End: "2026-03-02T12:00", TimeZone: "Europe/Berlin"}}, "update bob, update carol", "1", true, false},
		{"repetition", Change{Repeat: &Repeat{Unit: EveryDay, Interval: 1, Count: 3}}, "update bob, update carol", "1", true, false},
		{"reminder", Change{Reminder: &ReminderChange{SecondsBefore: ptr(int64(60))}}, "", "0", false, true},
		{"the same title", Change{Title: ptr(" Meeting ")}, "", "0", false, true},
		{"the same time", Change{Times: &Times{Start: "2026-03-02T10:00", End: "2026-03-02T11:00", TimeZone: "Europe/Berlin"}}, "", "0", false, true},
		{"one more", Change{Attendees: people(bob, carol, Participant{Addr: "dan@example.test"})}, "invite dan", "0", false, true},
		{"one less", Change{Attendees: people(bob)}, "cancel carol", "1", false, false},
		{"nobody left", Change{Attendees: people()}, "cancel bob, cancel carol", "1", false, false},
		{"optional", Change{Attendees: people(Participant{Addr: "BOB@example.test", Optional: true}, carol)}, "", "0", false, true},
		{"all at once", Change{Times: later, Attendees: people(bob, Participant{Addr: "dan@example.test"})}, "update bob, invite dan, cancel carol", "1", true, false},
	} {
		after := reorganize(t, answered, "", c.change)
		n, saved := tell(t, answered, after)
		if summary(n) != c.want || sequence(t, after) != c.sequence {
			t.Errorf("%s: %q, sequence %s, want %q, %s", c.name, summary(n), sequence(t, after), c.want, c.sequence)
		}
		if strings.Contains(answers(t, after), "bob accepted") == c.wantsAnswers && c.name != "nobody left" {
			t.Errorf("%s: answers are %s", c.name, answers(t, after))
		}
		if c.name != "nobody left" && !strings.Contains(answers(t, after), "boss accepted") {
			t.Errorf("%s: the organizer does not come: %s", c.name, answers(t, after))
		}
		if strings.Contains(after, "DTSTAMP:20260203T040506Z") != c.sameTimestamp {
			t.Errorf("%s: DTSTAMP\n%s", c.name, after)
		}
		if left := Unsent(saved, inviteTime); left != 0 {
			t.Errorf("%s: %d do not know it after sending", c.name, left)
		}
		if again, _ := tell(t, saved, saved); len(again) != 0 {
			t.Errorf("%s: sent twice: %s", c.name, summary(again))
		}
	}
	if n, _ := tell(t, answered, ""); summary(n) != "cancel bob, cancel carol" {
		t.Errorf("deleted: %s", summary(n))
	}
	if n, err := Notices(answered, "", inviteTime.AddDate(1, 0, 0)); err != nil || len(n) != 0 {
		t.Errorf("deleted when it is over: %s %v", summary(n), err)
	}
}

// What was saved without sending is made up for later, and nobody is uninvited
// who was never invited.
func TestSavedWithoutSending(t *testing.T) {
	_, known := tell(t, "", organized(t, Change{}, bob))
	silent := reorganize(t, known, "", Change{Location: ptr("Room 2"), Attendees: people(bob, carol)})
	if n := Unsent(silent, inviteTime); n != 2 {
		t.Errorf("%d do not know it, want 2", n)
	}
	n, _ := tell(t, silent, reorganize(t, silent, "", Change{Reminder: &ReminderChange{SecondsBefore: ptr(int64(60))}}))
	if summary(n) != "update bob, invite carol" {
		t.Errorf("made up for: %s", summary(n))
	}
	if n, _ = tell(t, silent, reorganize(t, silent, "", Change{Attendees: people(bob)})); summary(n) != "update bob" {
		t.Errorf("carol never knew of it: %s", summary(n))
	}
	if n, _ = tell(t, silent, ""); summary(n) != "cancel bob" {
		t.Errorf("deleted: %s", summary(n))
	}
	// Back to what they know: nothing to say.
	if n, _ = tell(t, silent, reorganize(t, silent, "", Change{Location: ptr(""), Attendees: people(bob)})); len(n) != 0 {
		t.Errorf("as before: %s", summary(n))
	}

	// Another program has invited them, or lost the notes.
	lost := strings.Replace(strings.Replace(unfold(known), "X-SCRINIUM-SENT", "X-LOST", 1), "DTSTAMP:20260203T040506Z", "DTSTAMP:20260203T040507Z", 1)
	if Unsent(lost, inviteTime) != 0 {
		t.Error("complains about another program")
	}
	for want, c := range map[string]Change{"": {Reminder: &ReminderChange{SecondsBefore: ptr(int64(60))}}, "update bob": {Title: ptr("x")}, "cancel bob": {Attendees: people()}} {
		if n, _ := tell(t, lost, reorganize(t, lost, "", c)); summary(n) != want {
			t.Errorf("without notes: %q, want %q", summary(n), want)
		}
	}

	// The organizer can only change until someone knows them.
	other := &Participant{Addr: "other@example.test"}
	secret := organized(t, Change{}, bob)
	if after := reorganize(t, secret, "", Change{Attendees: people(bob), Organizer: other}); !strings.Contains(after, "mailto:other@example.test") || strings.Contains(after, boss) {
		t.Errorf("another organizer:\n%s", after)
	}
	if after := reorganize(t, known, "", Change{Attendees: people(bob), Organizer: other}); strings.Contains(after, "other@") {
		t.Errorf("bob knows the first organizer:\n%s", after)
	}
}

// participant is another calendar that gets the messages.
type participant struct {
	t    *testing.T
	addr string
	data string
}

func (p *participant) get(list []Notice, before, after string) {
	p.t.Helper()
	for _, n := range list {
		if n.Addr != p.addr {
			continue
		}
		method, text, err := n.Message(before, after, inviteTime.Add(2*time.Hour))
		if err != nil {
			p.t.Fatal(err)
		}
		for _, private := range []string{"VALARM", "X-", "SCHEDULE", "CATEGORIES", "COLOR", "secret", "LAST-MODIFIED"} {
			if strings.Contains(text, private) {
				p.t.Errorf("%s goes out:\n%s", private, text)
			}
		}
		i, err := ReadInvitation(text, method)
		if err != nil {
			p.t.Fatal(err)
		}
		if d, err := i.Compare(p.data); err != nil || (p.data != "" && d.State != StateNewer) || (p.data == "" && d.State != StateNew) {
			p.t.Errorf("%s is %+v %v for %s\n%s\nhas\n%s", method, d, err, p.addr, text, p.data)
		}
		if i.Method == MethodCancel {
			if !i.Concerns(p.addr) {
				p.t.Errorf("does not concern %s:\n%s", p.addr, text)
			}
			p.data, err = i.Drop(p.data, inviteTime, nil)
		} else {
			p.data, err = i.Merge(p.data, p.addr, "accepted", inviteTime)
		}
		if err != nil {
			p.t.Fatal(err)
		}
	}
}

func (p *participant) starts() string {
	p.t.Helper()
	if p.data == "" {
		return ""
	}
	return startsOf(p.t, p.data)
}

func startsOf(t *testing.T, data string) string {
	t.Helper()
	obj, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, o := range obj.Expand(inviteTime, inviteTime.AddDate(1, 0, 0), time.UTC, NewBudget()) {
		out = append(out, o.Start.Format("02T15 ")+o.Event.Summary())
	}
	slices.Sort(out)
	return strings.Join(out, ", ")
}

// After every step, the participants have what the organizer has.
func TestSeriesWithParticipants(t *testing.T) {
	b, c := &participant{t: t, addr: bob.Addr}, &participant{t: t, addr: carol.Addr}
	now := ""
	step := func(what, after, want string) {
		t.Helper()
		n, saved := tell(t, now, after)
		if summary(n) != want {
			t.Errorf("%s: %q, want %q", what, summary(n), want)
		}
		b.get(n, now, saved)
		c.get(n, now, saved)
		if saved != "" {
			if left := Unsent(saved, inviteTime); left != 0 {
				t.Errorf("%s: %d do not know it", what, left)
			}
			if b.starts() != startsOf(t, saved) {
				t.Errorf("%s:\nbob has %s\nboss has %s", what, b.starts(), startsOf(t, saved))
			}
		} else if b.data != "" {
			t.Errorf("%s: bob still has %s", what, b.starts())
		}
		now = saved
	}
	private := func(s string) string {
		return strings.Replace(s, "END:VEVENT", "CATEGORIES:secret\r\nCOLOR:red\r\nX-NOTE:secret\r\nEND:VEVENT", 1)
	}
	step("invited", private(organized(t, Change{Repeat: &Repeat{Unit: EveryDay, Interval: 1, Count: 4}, Reminder: &ReminderChange{SecondsBefore: ptr(int64(60))}}, bob, carol)), "invite bob, invite carol")
	third := "20260304T090000Z"
	step("one renamed", reorganize(t, now, third, Change{Title: ptr("Special")}), "update bob "+third+", update carol "+third)
	step("one moved", reorganize(t, now, "20260303T090000Z", Change{Times: &Times{Start: "2026-03-03T15:00", End: "2026-03-03T16:00", TimeZone: "Europe/Berlin"}}),
		"update bob 20260303T090000Z, update carol 20260303T090000Z")
	if got := sequence(t, now); got != "0 0 1" {
		t.Errorf("sequences %s", got)
	}
	less, err := Remove(now, "20260305T090000Z", inviteTime, own)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(answers(t, less), "bob needs") && !strings.Contains(answers(t, now), "bob needs") {
		t.Error("deleting one asks again")
	}
	step("one deleted", less, "cancel bob 20260305T090000Z, cancel carol 20260305T090000Z")
	if less, err = Remove(now, third, inviteTime, own); err != nil {
		t.Fatal(err)
	}
	step("the special one deleted", less, "cancel bob "+third+", cancel carol "+third)
	step("the title of all", reorganize(t, now, "", Change{Title: ptr("Party")}), "update bob, update carol")
	step("carol leaves", reorganize(t, now, "", Change{Attendees: people(bob)}), "cancel carol")
	if c.data != "" {
		t.Errorf("carol still has %s", c.starts())
	}
	step("carol is back", reorganize(t, now, "", Change{Attendees: people(bob, carol)}), "invite carol")
	step("moved with all", reorganize(t, now, "", Change{Times: &Times{Start: "2026-03-02T08:00", End: "2026-03-02T09:00", TimeZone: "Europe/Berlin"}}), "update bob, update carol")
	if c.starts() != b.starts() {
		t.Errorf("carol has %s", c.starts())
	}
	step("deleted", "", "cancel bob, cancel carol")
}

func TestAnswers(t *testing.T) {
	_, event := tell(t, "", organized(t, Change{Repeat: &Repeat{Unit: EveryDay, Interval: 1, Count: 3}}, bob, carol))
	reply := func(from, status, sequence, stamp, more string) *Invitation {
		t.Helper()
		text := "BEGIN:VCALENDAR\nVERSION:2.0\nMETHOD:REPLY\nBEGIN:VEVENT\nUID:meeting\nORGANIZER:mailto:" + boss + "\nATTENDEE;CN=Name;PARTSTAT=" + status + ":mailto:" + from + "\n"
		if sequence != "" {
			text += "SEQUENCE:" + sequence + "\n"
		}
		i, err := ReadInvitation(strings.ReplaceAll(text+"DTSTAMP:20260204T0000"+stamp+"Z\n"+more+"END:VEVENT\nEND:VCALENDAR\n", "\n", "\r\n"), "REPLY")
		if err != nil {
			t.Fatal(err)
		}
		return i
	}
	state := func(what string, i *Invitation, addr string, want State) {
		t.Helper()
		if got, err := i.CompareAnswer(event, addr); err != nil || got != want {
			t.Errorf("%s: %s %v, want %s", what, got, err, want)
		}
	}
	enter := func(i *Invitation, addr string) {
		t.Helper()
		before := event
		var err error
		if event, err = i.Enter(event, addr, inviteTime); err != nil {
			t.Fatal(err)
		}
		if Unsent(event, inviteTime) > Unsent(before, inviteTime)+1 || sequence(t, event) == "" || !strings.HasPrefix(sequence(t, event), sequence(t, before)[:1]) {
			t.Errorf("an answer makes a new version:\n%s", event)
		}
	}
	yes := reply(bob.Addr, "ACCEPTED", "0", "10", "COMMENT:Käse\\, \"please\"\n")
	state("first", yes, bob.Addr, StateNewer)
	enter(yes, bob.Addr)
	state("again", yes, bob.Addr, StateSame)
	no := reply(bob.Addr, "DECLINED", "0", "20", "")
	early := reply(bob.Addr, "TENTATIVE", "0", "05", "")
	state("an old one that comes late", early, bob.Addr, StateOutdated)
	state("a change of mind", no, bob.Addr, StateNewer)
	if got := answers(t, event); got != "boss accepted, bob accepted, carol needs-action" {
		t.Errorf("answers: %s", got)
	}
	obj, _ := Parse(event)
	x, _ := obj.Find("", time.UTC)
	if d := obj.Details(x); d.Attendees[1].Comment != "Käse, 'please'" || d.Attendees[1].Told != ToldCurrent {
		t.Errorf("bob is %+v", d.Attendees[1])
	}

	// For one of the series.
	one := reply(bob.Addr, "DECLINED", "0", "30", "RECURRENCE-ID:20260303T090000Z\n")
	state("one of them", one, bob.Addr, StateNewer)
	enter(one, bob.Addr)
	if got := answers(t, event); got != "boss accepted, bob accepted, carol needs-action, boss accepted, bob declined, carol needs-action" {
		t.Errorf("one of them: %s", got)
	}
	if n := Unsent(event, inviteTime); n != 0 {
		t.Errorf("an answer for one: %d do not know the event", n)
	}
	enter(reply(bob.Addr, "TENTATIVE", "0", "25", ""), bob.Addr) // for all, but earlier
	if got := answers(t, event); got != "boss accepted, bob tentative, carol needs-action, boss accepted, bob declined, carol needs-action" {
		t.Errorf("all, but earlier: %s", got)
	}
	state("one that is no more", reply(bob.Addr, "ACCEPTED", "0", "40", "RECURRENCE-ID:20260401T090000Z\n"), bob.Addr, StateOutdated)

	// Someone who was not invited.
	guest := reply("guest@x.test", "ACCEPTED", "0", "10", "")
	state("a guest", guest, "guest@x.test", StateNew)
	enter(guest, "guest@x.test")
	if n := Unsent(event, inviteTime); n != 1 || !strings.Contains(answers(t, event), "guest accepted") {
		t.Errorf("a guest: %d, %s", n, answers(t, event))
	}
	// Carol answers from another address.
	enter(reply("carol@home.test", "ACCEPTED", "0", "10", ""), carol.Addr)
	if got := answers(t, event); !strings.Contains(got, "carol accepted") || strings.Contains(got, "carol@home") {
		t.Errorf("another address: %s", got)
	}

	// The event moves. Answers to the old time do not count, others do.
	before := event
	event = reorganize(t, event, "", Change{Times: &Times{Start: "2026-03-02T14:00", End: "2026-03-02T15:00", TimeZone: "Europe/Berlin"}})
	state("moved, but not sent", reply(bob.Addr, "ACCEPTED", "0", "50", ""), bob.Addr, StateOutdated)
	_, event = tell(t, before, event)
	state("the old time", reply(bob.Addr, "ACCEPTED", "0", "50", ""), bob.Addr, StateOutdated)
	state("the new time", reply(bob.Addr, "ACCEPTED", sequence(t, event)[:1], "50", ""), bob.Addr, StateNewer)
	state("without a sequence", reply(bob.Addr, "ACCEPTED", "", "50", ""), bob.Addr, StateNewer)
}

func TestParticipantLimits(t *testing.T) {
	var many []Participant
	for i := range MaxAttendees + 1 {
		many = append(many, Participant{Addr: fmt.Sprintf("p%d@x.test", i)})
	}
	c := Change{Times: &Times{AllDay: true, Start: "2026-03-02", End: "2026-03-03"}, Attendees: &many, Organizer: &Participant{Addr: boss}}
	if _, err := Create("x", c, inviteTime); err == nil {
		t.Error("too many")
	}
	many = many[:MaxAttendees]
	if _, err := Create("x", c, inviteTime); err != nil {
		t.Error(err)
	}
	c.Organizer = nil
	if _, err := Create("x", c, inviteTime); err == nil {
		t.Error("without an organizer")
	}
	series := organized(t, Change{Repeat: &Repeat{Unit: EveryDay, Interval: 1}}, bob)
	if _, err := Edit(series, "20260303T090000Z", true, Change{Attendees: people(bob, carol)}, false, inviteTime, own); err == nil {
		t.Error("participants for one of a series")
	}
	evil := organized(t, Change{}, Participant{Name: "x\";X-A=1:mailto:y\r\nSUMMARY:evil", Addr: "bob@x.test"})
	if strings.Contains(evil, "\r\nSUMMARY:evil") || !strings.Contains(unfold(evil), `CN="x';X-A=1:mailto:y SUMMARY:evil"`) {
		t.Errorf("a name breaks out:\n%s", evil)
	}
}

func FuzzOrganize(f *testing.F) {
	for _, p := range programs {
		f.Add(p.data, "20260112T090000Z")
	}
	f.Add(invite("REQUEST", weekly+v("0", "01"), second), "20260316T090000Z")
	f.Fuzz(func(t *testing.T, data, key string) {
		catchPanics = false
		defer func() { catchPanics = true }()
		change := Change{Title: ptr("x"), Attendees: people(bob), Organizer: &Participant{Addr: boss}}
		all := func(string) bool { return true }
		var versions []string
		if after, err := Edit(data, "", false, change, true, inviteTime, all); err == nil {
			versions = append(versions, after)
		}
		if after, err := Remove(data, key, inviteTime, all); err == nil {
			versions = append(versions, after)
		}
		for _, after := range append(versions, "") {
			list, err := Notices(data, after, time.Time{})
			if err != nil {
				continue
			}
			text := after
			if after != "" {
				if text, err = Sent(after, list, inviteTime); err != nil {
					continue
				}
				if left, err := Notices(text, text, time.Time{}); err == nil && len(left) != 0 {
					t.Errorf("%s after sending:\n%s", summary(left), text)
				}
			}
			for _, n := range list {
				if method, message, err := n.Message(data, text, inviteTime); err == nil {
					if _, err := ReadInvitation(message, method); err != nil || strings.Contains(message, "X-SCRINIUM") {
						t.Errorf("%v\n%s", err, message)
					}
				}
			}
		}
	})
}
