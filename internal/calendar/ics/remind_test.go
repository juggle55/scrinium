package ics

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func alarmText(trigger string, more ...string) string {
	return "BEGIN:VALARM\nACTION:DISPLAY\nDESCRIPTION:x\nTRIGGER" + trigger + "\n" + strings.Join(append(more, ""), "\n") + "END:VALARM\n"
}

func remindObject(events ...string) string {
	return "BEGIN:VCALENDAR\nVERSION:2.0\nPRODID:x\n" + strings.Join(events, "") + "END:VCALENDAR\n"
}

func remindEvent(lines string) string {
	return "BEGIN:VEVENT\nUID:u\nDTSTAMP:20260101T000000Z\nSUMMARY:x\n" + lines + "END:VEVENT\n"
}

func TestReminders(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	const meeting = "DTSTART;TZID=Europe/Berlin:20260325T100000\nDTEND;TZID=Europe/Berlin:20260325T113000\n"
	const daily = meeting + "RRULE:FREQ=DAILY\n"
	for _, tt := range []struct{ name, data, want string }{
		{"before the start", remindEvent(meeting + alarmText(":-PT15M")), "25 09:45"},
		{"at the start", remindEvent(meeting + alarmText(":PT0S")), "25 10:00"},
		{"several", remindEvent(meeting + alarmText(":-P1D") + alarmText(":-PT15M")), "24 10:00, 25 09:45"},
		{"after the start", remindEvent(meeting + alarmText(";RELATED=START:PT10M")), "25 10:10"},
		{"before the end", remindEvent(meeting + alarmText(";RELATED=END:-PT5M")), "25 11:25"},
		{"fixed", remindEvent(meeting + alarmText(";VALUE=DATE-TIME:20260324T170000Z")), "24 18:00"},
		{"by mail", remindEvent(meeting + strings.Replace(alarmText(":-PT15M"), "DISPLAY", "EMAIL", 1)), ""},
		{"none, as Apple writes it", remindEvent(meeting + strings.Replace(alarmText(";VALUE=DATE-TIME:20260324T170000Z"), "DISPLAY", "NONE", 1)), ""},
		{"cancelled", remindEvent(meeting + "STATUS:CANCELLED\n" + alarmText(":-PT15M")), ""},
		{"nonsense", remindEvent(meeting + alarmText(":soon") + alarmText(":-P9999D") + alarmText(":-PT15M")), "25 09:45"},
		{"seen elsewhere", remindEvent(meeting + alarmText(":-PT15M", "ACKNOWLEDGED:20260325T084501Z")), ""},
		{"seen the time before", remindEvent(meeting + "RRULE:FREQ=DAILY;COUNT=2\n" + alarmText(":-PT15M", "ACKNOWLEDGED:20260325T084501Z")), "26 09:45"},
		{"whole day", remindEvent("DTSTART;VALUE=DATE:20260326\n" + alarmText(":-PT15H")), "25 09:00"},
		{"on the whole day", remindEvent("DTSTART;VALUE=DATE:20260326\n" + alarmText(":PT9H")), "26 09:00"},
		// Summer time starts on the 29th.
		{"a day before, 23 hours", remindEvent("DTSTART;TZID=Europe/Berlin:20260329T100000\n" + alarmText(":-P1D")), "28 10:00"},
		{"24 hours before", remindEvent("DTSTART;TZID=Europe/Berlin:20260329T100000\n" + alarmText(":-PT24H")), "28 09:00"},
		{"weeks", remindEvent("DTSTART;TZID=Europe/Berlin:20260407T100000\n" + alarmText(":-P2W")), "24 10:00"},
		{"wall time", remindEvent("DTSTART:20260325T100000\n" + alarmText(":-PT15M")), "25 09:45"},
		{"series", remindEvent(daily + alarmText(":-PT15M")), "24 -, 25 09:45, 26 09:45, 27 09:45, 28 09:45, 29 09:45, 30 09:45"},
		{"moved and deleted", remindEvent(daily+"EXDATE;TZID=Europe/Berlin:20260327T100000\n"+alarmText(":-PT15M")) +
			remindEvent("RECURRENCE-ID;TZID=Europe/Berlin:20260326T100000\nDTSTART;TZID=Europe/Berlin:20260326T150000\n"+alarmText(":-PT15M")) +
			remindEvent("RECURRENCE-ID;TZID=Europe/Berlin:20260328T100000\nDTSTART;TZID=Europe/Berlin:20260328T100000\n"),
			"25 09:45, 26 14:45, 29 09:45, 30 09:45"},
		{"fixed in a series", remindEvent(daily + alarmText(";VALUE=DATE-TIME:20260327T170000Z")), "27 18:00"},
	} {
		obj, err := Parse(remindObject(tt.data))
		if err != nil {
			t.Fatal(tt.name, err)
		}
		from := time.Date(2026, 3, 23, 0, 0, 0, 0, berlin)
		to := time.Date(2026, 3, 30, 23, 0, 0, 0, berlin)
		var got []string
		list := obj.Reminders(from, to, berlin, RemindBudget())
		slices.SortFunc(list, func(a, b Due) int { return a.At.Compare(b.At) })
		names := map[string]bool{}
		for _, d := range list {
			got = append(got, d.At.In(berlin).Format("02 15:04"))
			if names[d.Name] {
				t.Errorf("%s: %q twice", tt.name, d.Name)
			}
			names[d.Name] = true
		}
		// Both limits: nothing is there twice or missing if one period follows another.
		n := 0
		for at := from; at.Before(to); at = at.Add(15 * time.Minute) {
			n += len(obj.Reminders(at, at.Add(15*time.Minute), berlin, RemindBudget()))
		}
		if n != len(got) {
			t.Errorf("%s: %d in pieces, %d at once", tt.name, n, len(got))
		}
		if want := strings.Replace(tt.want, "24 -, ", "", 1); strings.Join(got, ", ") != want {
			t.Errorf("%s: got %s, want %s", tt.name, strings.Join(got, ", "), want)
		}
	}
}

// The name is what keeps a reminder from being shown twice.
func TestReminderNames(t *testing.T) {
	names := func(lines string, zone string) string {
		t.Helper()
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		obj, err := Parse(remindObject(remindEvent(lines)))
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, d := range obj.Reminders(time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC), loc, RemindBudget()) {
			out = append(out, d.Name)
		}
		return strings.Join(out, "|")
	}
	event := func(start, title, trigger string) string {
		return fmt.Sprintf("DTSTART;VALUE=DATE:%s\nLOCATION:%s\n%s", start, title, alarmText(trigger))
	}
	base := names(event("20260326", "a", ":-PT15H"), "Europe/Berlin")
	if base == "" || base != names(event("20260326", "b", ":-PT15H"), "America/New_York") {
		t.Error("another text or time zone is another reminder")
	}
	if base == names(event("20260327", "a", ":-PT15H"), "Europe/Berlin") || base == names(event("20260326", "a", ":-PT10H"), "Europe/Berlin") {
		t.Error("a new time is the same reminder")
	}
}

func TestEndlessReminders(t *testing.T) {
	obj, err := Parse(remindObject(remindEvent("DTSTART:19700101T000000Z\nRRULE:FREQ=SECONDLY\n" + alarmText(":-P366D"))))
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if n := len(obj.Reminders(start, start.Add(time.Hour), time.UTC, RemindBudget())); n > 1000 {
		t.Errorf("%d reminders", n)
	}
	if took := time.Since(start); took > time.Second {
		t.Errorf("took %v", took)
	}
}

func FuzzReminders(f *testing.F) {
	f.Add("DTSTART:20260325T100000Z\nRRULE:FREQ=DAILY\n", ":-PT15M")
	f.Add("DTSTART;VALUE=DATE:20260325\n", ";RELATED=END:-P1DT2H")
	f.Fuzz(func(t *testing.T, lines, trigger string) {
		obj, err := Parse(remindObject(remindEvent(lines + alarmText(trigger))))
		if err != nil {
			return
		}
		from := time.Date(2026, 3, 23, 0, 0, 0, 0, time.UTC)
		for _, d := range obj.Reminders(from, from.Add(48*time.Hour), time.UTC, RemindBudget()) {
			if !d.At.After(from) || d.At.After(from.Add(48*time.Hour)) {
				t.Errorf("due at %v", d.At)
			}
		}
	})
}
