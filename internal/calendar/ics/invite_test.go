package ics

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/contentline"
)

const me = "me@example.test"

// invite writes a message. Each event is a list of lines.
func invite(method string, events ...string) string {
	out := "BEGIN:VCALENDAR\nVERSION:2.0\nPRODID:-//Test//EN\nMETHOD:" + method + "\nBEGIN:VTIMEZONE\nTZID:Berlin time\nX-LIC-LOCATION:Europe/Berlin\n" +
		"BEGIN:STANDARD\nDTSTART:19701025T030000\nTZOFFSETFROM:+0200\nTZOFFSETTO:+0100\nEND:STANDARD\nEND:VTIMEZONE\n"
	for _, e := range events {
		out += "BEGIN:VEVENT\nUID:meeting\nORGANIZER;CN=Boss:mailto:boss@example.test\nATTENDEE;CN=Boss;PARTSTAT=ACCEPTED:mailto:boss@example.test\n" +
			"ATTENDEE;CN=\"Me, myself\";ROLE=OPT-PARTICIPANT;PARTSTAT=NEEDS-ACTION;RSVP=TRUE;X-NUM-GUESTS=0:MAILTO:Me@example.test\n" + strings.TrimSpace(e) + "\nEND:VEVENT\n"
	}
	return strings.ReplaceAll(out+"END:VCALENDAR\n", "\n", "\r\n")
}

const (
	single = "SUMMARY:Meeting\nLOCATION:Room 1\nDTSTART;TZID=Berlin time:20260302T100000\nDTEND;TZID=Berlin time:20260302T110000\n"
	weekly = "SUMMARY:Meeting\nDTSTART;TZID=Berlin time:20260302T100000\nDTEND;TZID=Berlin time:20260302T110000\nRRULE:FREQ=WEEKLY;COUNT=5\n"
	second = "RECURRENCE-ID;TZID=Berlin time:20260309T100000\nSUMMARY:Meeting\nDTSTART;TZID=Berlin time:20260309T140000\nDTEND;TZID=Berlin time:20260309T150000\n"
	thirdZ = "RECURRENCE-ID:20260316T090000Z\nSUMMARY:Third\nDTSTART:20260316T090000Z\nDTEND:20260316T100000Z\n"
)

func v(sequence, stamp string) string {
	return "SEQUENCE:" + sequence + "\nDTSTAMP:202601" + stamp + "T000000Z\n"
}

func readInvite(t *testing.T, text string) *Invitation {
	t.Helper()
	_, method, _ := strings.Cut(text, "METHOD:")
	method, _, _ = strings.Cut(method, "\r\n")
	i, err := ReadInvitation(text, strings.ToLower(method))
	if err != nil {
		t.Fatalf("%v\n%s", err, text)
	}
	return i
}

func merge(t *testing.T, stored, message, status string) string {
	t.Helper()
	out, err := readInvite(t, message).Merge(stored, me, status, editTime)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestReadInvitation(t *testing.T) {
	good := invite("REQUEST", single+v("0", "01"))
	for name, c := range map[string][2]string{
		"another method":   {good, "CANCEL"},
		"no parameter":     {good, ""},
		"none in the text": {strings.Replace(good, "METHOD:REQUEST\r\n", "", 1), "REQUEST"},
		"no UID":           {strings.Replace(good, "UID:meeting\r\n", "", 1), "REQUEST"},
		"no event":         {invite("REQUEST"), "REQUEST"},
		"cut off":          {good[:len(good)/2], "REQUEST"},
		"two events":       {strings.Replace(invite("REQUEST", single, single), "UID:meeting", "UID:other", 1), "REQUEST"},
		"empty":            {"", "REQUEST"},
	} {
		if _, err := ReadInvitation(c[0], c[1]); !errors.Is(err, ErrNoInvitation) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for method, want := range map[string]Method{"REQUEST": MethodRequest, "CANCEL": MethodCancel, "REPLY": MethodReply, "COUNTER": MethodCounter, "PUBLISH": MethodOther, "ADD": MethodOther} {
		if i := readInvite(t, invite(method, single)); i.Method != want {
			t.Errorf("%s is %s", method, i.Method)
		}
	}
	if i := readInvite(t, invite("REQUEST", strings.Replace(second, "RECURRENCE-ID", "RECURRENCE-ID;RANGE=THISANDFUTURE", 1))); i.Method != MethodOther {
		t.Error("this and all following is not supported, but looks so")
	}
	if i := readInvite(t, invite("CANCEL", "SEQUENCE:1\n")); !i.NoTime || !i.Whole() {
		t.Error("a cancellation without a time")
	}
	addr, sentBy := readInvite(t, strings.Replace(good, "ORGANIZER;CN=Boss", `ORGANIZER;CN=Boss;SENT-BY="mailto:office@example.test"`, 1)).Organizer()
	if addr != "boss@example.test" || sentBy != "office@example.test" {
		t.Errorf("organizer %q, sent by %q", addr, sentBy)
	}
}

func TestCompare(t *testing.T) {
	stored := merge(t, "", invite("REQUEST", single+v("2", "05")), "accepted")
	series := merge(t, "", invite("REQUEST", weekly+v("2", "05")), "accepted")
	changed := merge(t, series, invite("REQUEST", second+v("3", "06")), "accepted")
	moved := strings.ReplaceAll(single, "20260302T1", "20260303T1")
	for _, c := range []struct {
		name, stored, message string
		want                  Difference
	}{
		{"unknown", "", invite("REQUEST", single+v("0", "01")), Difference{State: StateNew}},
		{"the same", stored, invite("REQUEST", single+v("2", "05")), Difference{State: StateSame}},
		{"older sequence", stored, invite("REQUEST", moved+v("1", "09")), Difference{State: StateOutdated, Time: true}},
		{"older stamp", stored, invite("REQUEST", single+v("2", "04")), Difference{State: StateOutdated}},
		{"later stamp", stored, invite("REQUEST", strings.Replace(single, "Room 1", "Room 2", 1)+v("2", "06")), Difference{State: StateNewer, Location: true}},
		{"higher sequence, older stamp", stored, invite("REQUEST", moved+v("3", "01")), Difference{State: StateNewer, Time: true}},
		{"other clock, same time", stored, invite("REQUEST", "SUMMARY:Meeting\nLOCATION:Room 1\nDTSTART:20260302T090000Z\nDURATION:PT1H\n"+v("3", "06")), Difference{State: StateNewer}},
		{"longer", stored, invite("REQUEST", strings.Replace(single, "T110000", "T113000", 1)+v("3", "06")), Difference{State: StateNewer, Time: true}},
		{"title and text", stored, invite("REQUEST", strings.Replace(single, "Meeting", "Party", 1)+"DESCRIPTION:Hi\n"+v("3", "06")), Difference{State: StateNewer, Title: true, Description: true}},
		{"without a stamp", stored, invite("REQUEST", single+"SEQUENCE:2\n"), Difference{State: StateSame}},
		{"cancellation", stored, invite("CANCEL", "STATUS:CANCELLED\nDTSTART:20260302T090000Z\n"+v("3", "06")), Difference{State: StateNewer, Time: true, Title: true, Location: true}},
		{"rule in another order", series, invite("REQUEST", strings.Replace(weekly, "FREQ=WEEKLY;COUNT=5", "COUNT=5;INTERVAL=1;WKST=MO;FREQ=WEEKLY", 1)+v("2", "06")), Difference{State: StateNewer}},
		{"another rule", series, invite("REQUEST", strings.Replace(weekly, "COUNT=5", "COUNT=6", 1)+v("3", "06")), Difference{State: StateNewer, Repeat: true}},
		{"moved series", changed, invite("REQUEST", strings.ReplaceAll(weekly, "20260302T1", "20260303T1")+v("4", "07")), Difference{State: StateNewer, Time: true, Dropped: 1}},
		{"moved series that says it again", changed, invite("REQUEST", strings.Replace(weekly, "COUNT=5", "COUNT=6", 1)+v("4", "07"), second+v("4", "07")), Difference{State: StateNewer, Repeat: true}},
		{"new title of a series", changed, invite("REQUEST", strings.Replace(weekly, "Meeting", "Party", 1)+v("4", "07")), Difference{State: StateNewer, Title: true}},
		{"one of a series", series, invite("REQUEST", second+v("3", "06")), Difference{State: StateNewer, Time: true, Key: "20260309T090000Z"}},
		{"one, but older than the series", series, invite("REQUEST", second+v("1", "06")), Difference{State: StateOutdated, Time: true, Key: "20260309T090000Z"}},
		{"one, written in UTC", series, invite("REQUEST", thirdZ+v("2", "06")), Difference{State: StateNewer, Title: true, Key: "20260316T090000Z"}},
		{"the same one again", changed, invite("REQUEST", second+v("3", "06")), Difference{State: StateSame, Key: "20260309T090000Z"}},
		{"one that the series has not", series, invite("REQUEST", strings.Replace(second, "20260309T100000", "20260310T100000", 1)+v("3", "06")), Difference{State: StateNew}},
	} {
		got, err := readInvite(t, c.message).Compare(c.stored)
		if err != nil || got != c.want {
			t.Errorf("%s:\ngot  %+v %v\nwant %+v", c.name, got, err, c.want)
		}
	}
}

func TestMerge(t *testing.T) {
	alarm := func(action string) string {
		return "BEGIN:VALARM\nACTION:" + action + "\nTRIGGER:-PT15M\nDESCRIPTION:x\nEND:VALARM\n"
	}
	stored := merge(t, "", invite("REQUEST", single+v("2", "05")+alarm("DISPLAY")+alarm("EMAIL")+alarm("AUDIO")), "accepted")
	for _, want := range []string{"SEQUENCE:2\r\n", "DTSTAMP:20260105T000000Z\r\n", "ORGANIZER;CN=Boss;SCHEDULE-AGENT=CLIENT:mailto:boss@example.test\r\n", "ACTION:DISPLAY\r\n",
		`ATTENDEE;CN="Me, myself";PARTSTAT=ACCEPTED;ROLE=OPT-PARTICIPANT;X-NUM-GUESTS=0:MAILTO:Me@example.test`} {
		if !strings.Contains(unfold(stored), want) {
			t.Errorf("%q is missing in\n%s", want, stored)
		}
	}
	for _, not := range []string{"METHOD", "RSVP", "EMAIL", "AUDIO"} {
		if strings.Contains(stored, not) {
			t.Errorf("%s is stored:\n%s", not, stored)
		}
	}

	// The user adds things of their own. The organizer's next version keeps them.
	own, err := Edit(stored, "", false, Change{Reminder: &ReminderChange{SecondsBefore: ptr(int64(3600))}}, false, editTime, ownAddress(me))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(own, "SEQUENCE:2\r\n") || !strings.Contains(own, "DTSTAMP:20260105T000000Z") {
		t.Errorf("a reminder makes a new version:\n%s", own)
	}
	mine, err := Edit(stored, "", false, Change{Times: &Times{Start: "2026-03-05T10:00", End: "2026-03-05T11:00", TimeZone: "Europe/Berlin"}}, false, editTime, ownAddress("BOSS@example.test"))
	if err != nil || !strings.Contains(mine, "SEQUENCE:3\r\n") {
		t.Errorf("the organizer's own change is no new version: %v\n%s", err, mine)
	}
	own = strings.Replace(own, "SEQUENCE:2", "CATEGORIES:Work\r\nCOLOR:red\r\nSEQUENCE:2", 1)
	next := merge(t, own, invite("REQUEST", strings.Replace(single, "Room 1", "Room 2", 1)+"CATEGORIES:Boss\n"+v("3", "06")+alarm("DISPLAY")), "")
	for _, want := range []string{"LOCATION:Room 2", "CATEGORIES:Work", "COLOR:red", "TRIGGER:-PT1H", "PARTSTAT=ACCEPTED;ROLE", "SEQUENCE:3"} {
		if !strings.Contains(unfold(next), want) {
			t.Errorf("%q is missing in\n%s", want, next)
		}
	}
	if strings.Contains(next, "Boss\r\nCATEGORIES") || strings.Count(next, "BEGIN:VALARM") != 1 || strings.Count(next, "CATEGORIES") != 1 {
		t.Errorf("mixed up:\n%s", next)
	}
	if Stamp(own) == Stamp(merge(t, own, invite("REQUEST", single+v("2", "05")), "declined")) {
		t.Error("two versions within a second look the same")
	}

	// Someone who was not invited is added.
	guest, err := readInvite(t, invite("REQUEST", single)).Merge("", "guest@x.test", "tentative", editTime)
	if err != nil || !strings.Contains(guest, "ATTENDEE;PARTSTAT=TENTATIVE:mailto:guest@x.test") {
		t.Errorf("%v\n%s", err, guest)
	}
}

func TestMergeSeries(t *testing.T) {
	starts := func(data string) string {
		t.Helper()
		obj, err := Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, o := range obj.Expand(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), time.UTC, NewBudget()) {
			out = append(out, o.Start.Format("01-02T15"))
		}
		slices.Sort(out)
		return strings.Join(out, " ")
	}
	series := merge(t, "", invite("REQUEST", weekly+v("0", "01")), "accepted")
	one := merge(t, series, invite("REQUEST", second+v("1", "02")), "tentative")
	if got := starts(one); got != "03-02T09 03-09T13 03-16T09 03-23T09 03-30T08" {
		t.Errorf("one moved: %s", got)
	}
	if strings.Count(one, "PARTSTAT=TENTATIVE") != 1 || strings.Count(unfold(one), "PARTSTAT=ACCEPTED;ROLE") != 1 {
		t.Errorf("the answer is for one:\n%s", one)
	}
	// The user has left one out. That stays, as well as the moved one, if the
	// organizer only changes the title.
	less, err := Remove(one, "20260316T090000Z", editTime, ownAddress(me))
	if err != nil {
		t.Fatal(err)
	}
	renamed := merge(t, less, invite("REQUEST", strings.Replace(weekly, "Meeting", "Party", 1)+v("2", "03")), "")
	if got := starts(renamed); got != "03-02T09 03-09T13 03-23T09 03-30T08" || !strings.Contains(renamed, "Party") {
		t.Errorf("new title: %s", got)
	}
	if moved := merge(t, less, invite("REQUEST", strings.ReplaceAll(weekly, "T100000", "T080000")+v("3", "04")), "accepted"); starts(moved) != "03-02T07 03-09T07 03-16T07 03-23T07 03-30T06" {
		t.Errorf("moved: %s", starts(moved))
	}

	// Invited to one only, then to all.
	only := merge(t, "", invite("REQUEST", second+v("1", "02")), "accepted")
	if got := starts(only); got != "03-09T13" {
		t.Errorf("only one: %s", got)
	}
	if got := starts(merge(t, only, invite("REQUEST", weekly+v("1", "02")), "accepted")); got != "03-02T09 03-09T13 03-16T09 03-23T09 03-30T08" {
		t.Errorf("then all: %s", got)
	}
	two := merge(t, only, invite("REQUEST", thirdZ+v("1", "02")), "accepted")
	if got := starts(two); got != "03-09T13 03-16T09" {
		t.Errorf("another one: %s", got)
	}

	drop := func(stored, message string) string {
		t.Helper()
		out, err := readInvite(t, message).Drop(stored, editTime, nil)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if out := drop(one, invite("CANCEL", "STATUS:CANCELLED\n"+second+v("2", "03"), "STATUS:CANCELLED\n"+thirdZ+v("2", "03"))); starts(out) != "03-02T09 03-23T09 03-30T08" {
		t.Errorf("two cancelled: %s", starts(out))
	}
	if out := drop(only, invite("CANCEL", "STATUS:CANCELLED\n"+second)); out != "" {
		t.Errorf("the only one cancelled: %s", out)
	}
	if out := drop(series, invite("CANCEL", "STATUS:CANCELLED\n")); out != "" {
		t.Errorf("all cancelled: %s", out)
	}
}

func TestConcerns(t *testing.T) {
	removed := strings.Replace(invite("CANCEL", "SEQUENCE:1\n"), "mailto:boss@example.test\r\nATTENDEE;CN=\"Me", "mailto:bob@example.test\r\nX-NOT;CN=\"Me", 1)
	for name, c := range map[string]struct {
		text string
		want bool
	}{
		"cancelled for all": {invite("CANCEL", "STATUS:CANCELLED\n"), true},
		"I am removed":      {invite("CANCEL", "SEQUENCE:1\n"), true},
		"others are":        {removed, false},
	} {
		if got := readInvite(t, c.text).Concerns(me); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// The answer has what RFC 5546, 3.2.3, asks for, and nothing else.
func TestReply(t *testing.T) {
	reply := func(message string) string {
		t.Helper()
		out, err := readInvite(t, message).Reply(me, "accepted", "See you;\nthere", editTime)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	out := reply(invite("REQUEST", weekly+v("4", "05")+"DESCRIPTION:secret\nBEGIN:VALARM\nACTION:DISPLAY\nTRIGGER:-PT5M\nEND:VALARM\n", second+v("4", "05")))
	cal, err := contentline.Read(out, "VCALENDAR")
	if err != nil {
		t.Fatal(err)
	}
	event := cal.Children("VEVENT")
	if len(event) != 1 || len(cal.Children("VTIMEZONE")) != 1 || cal.Value("METHOD") != "REPLY" {
		t.Fatalf("%s", out)
	}
	var names []string
	for _, p := range event[0].Parts {
		if p.Prop == nil {
			t.Errorf("has a component inside")
			continue
		}
		names = append(names, p.Prop.Name)
	}
	slices.Sort(names)
	if got, want := strings.Join(names, " "), "ATTENDEE COMMENT DTEND DTSTAMP DTSTART ORGANIZER SEQUENCE SUMMARY UID"; got != want {
		t.Errorf("has %s, want %s", got, want)
	}
	for _, want := range []string{"SEQUENCE:4\r\n", "DTSTAMP:20260203T040506Z\r\n", `ATTENDEE;CN="Me, myself";PARTSTAT=ACCEPTED;ROLE=OPT-PARTICIPANT:MAILTO:Me@example.test` + "\r\n",
		"ORGANIZER;CN=Boss:mailto:boss@example.test\r\n", `COMMENT:See you\;\nthere` + "\r\n"} {
		if !strings.Contains(unfold(out), want) {
			t.Errorf("%q is missing in\n%s", want, out)
		}
	}
	if out := reply(invite("REQUEST", second+v("1", "02"))); !strings.Contains(out, "RECURRENCE-ID;TZID=Berlin time:20260309T100000\r\n") {
		t.Errorf("one of a series:\n%s", out)
	}
	if out := reply(invite("REQUEST", single)); strings.Contains(out, "SEQUENCE") || !strings.Contains(out, "METHOD:REPLY") {
		t.Errorf("without a sequence:\n%s", out)
	}

	if out := reply(invite("REQUEST", strings.ReplaceAll(single, "Berlin time", "Europe/Berlin"))); strings.Count(out, "BEGIN:VTIMEZONE\r\nTZID:Europe/Berlin\r\n") != 1 {
		t.Errorf("without the time zone:\n%s", out)
	}

	// From the event in the calendar, for one of a series.
	stored := merge(t, "", invite("REQUEST", weekly+v("4", "05")), "accepted")
	text, about, err := Answer(stored, "20260316T090000Z", true, me, "declined", editTime)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(text, "PARTSTAT=DECLINED") != 1 || strings.Count(text, "BEGIN:VEVENT") != 2 {
		t.Errorf("stored:\n%s", text)
	}
	out, err = about.Reply(me, "declined", "", editTime)
	if err != nil || !strings.Contains(out, "RECURRENCE-ID;TZID=Berlin time:20260316T100000") || strings.Contains(out, "SCHEDULE-AGENT") || !strings.Contains(out, "SEQUENCE:4") {
		t.Errorf("%v\n%s", err, out)
	}
	if text, about, err = Answer(text, "", false, me, "tentative", editTime); err != nil || strings.Count(text, "PARTSTAT=TENTATIVE") != 2 {
		t.Errorf("all of them: %v\n%s", err, text)
	}
	if out, err = about.Reply(me, "tentative", "", editTime); err != nil || strings.Contains(out, "RECURRENCE-ID") || strings.Count(out, "BEGIN:VEVENT") != 1 {
		t.Errorf("%v\n%s", err, out)
	}
}

func FuzzInvitation(f *testing.F) {
	for _, method := range []string{"REQUEST", "CANCEL", "REPLY"} {
		f.Add(invite(method, single+v("1", "02")), invite("REQUEST", weekly+v("0", "01")))
		f.Add(invite(method, second+v("1", "02")), invite("REQUEST", weekly+v("0", "01"), second))
		f.Add(invite(method, "SEQUENCE:1\n"), invite("REQUEST", second+v("0", "01")))
	}
	for _, p := range programs {
		f.Add(strings.Replace(p.data, "VERSION:2.0", "VERSION:2.0\nMETHOD:REQUEST", 1), p.data)
	}
	f.Fuzz(func(t *testing.T, message, stored string) {
		catchPanics = false
		defer func() { catchPanics = true }()
		for _, method := range []string{"REQUEST", "CANCEL", "REPLY"} {
			i, err := ReadInvitation(message, method)
			if err != nil {
				continue
			}
			i.Concerns(me)
			i.Comment()
			i.Organizer()
			for _, old := range []string{"", stored} {
				if _, err := i.Compare(old); err != nil {
					continue
				}
				if out, err := i.Merge(old, me, "accepted", editTime); err == nil {
					if strings.Contains(out, "\r\nMETHOD:") {
						t.Errorf("METHOD is stored:\n%s", out)
					}
					Answer(out, "", false, me, "declined", editTime) //nolint:errcheck
				}
				if old != "" {
					i.Drop(old, editTime, nil) //nolint:errcheck
				}
			}
			if out, err := i.Reply(me, "accepted", "x", editTime); err == nil {
				if _, err := ReadInvitation(out, "REPLY"); err != nil {
					t.Errorf("the answer cannot be read: %v\n%s", err, out)
				}
			}
		}
	})
}

func unfold(s string) string { return strings.ReplaceAll(s, "\r\n ", "") }

func ownAddress(addr string) Own { return func(a string) bool { return strings.EqualFold(a, addr) } }
