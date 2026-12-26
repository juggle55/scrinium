package ics

import (
	"strings"
	"testing"
)

func TestForOthers(t *testing.T) {
	event := func(lines string) string {
		return "BEGIN:VEVENT\r\nUID:1\r\nDTSTAMP:20260101T000000Z\r\nDTSTART:20260105T090000Z\r\n" + lines + "END:VEVENT\r\n"
	}
	for _, test := range []struct {
		name, events string
		open, alone  bool
	}{
		{"plain", event(""), true, true},
		{"public", event("CLASS:public\r\n"), true, true},
		{"private", event("CLASS:PRIVATE\r\n"), false, true},
		{"confidential", event("class:Confidential\r\n"), false, true},
		{"a class that nobody knows", event("CLASS:X-FAMILY\r\n"), false, true},
		{"private and public", event("CLASS:PUBLIC\r\nCLASS:PRIVATE\r\n"), false, true},
		{"one private occurrence", event("RRULE:FREQ=DAILY\r\n") + event("RECURRENCE-ID:20260106T090000Z\r\nCLASS:PRIVATE\r\n"), false, true},
		{"a participant", event("ATTENDEE:mailto:x@x.test\r\n"), true, false},
		{"one occurrence with a participant", event("RRULE:FREQ=DAILY\r\n") + event("RECURRENCE-ID:20260106T090000Z\r\nATTENDEE:mailto:x@x.test\r\n"), true, false},
		{"an organizer", event("ORGANIZER:mailto:x@x.test\r\n"), true, false},
		{"no event", "", false, false},
		{"how Apple's calendar server says it", "X-CALENDARSERVER-ACCESS:CONFIDENTIAL\r\n" + event(""), false, true},
		{"the same for everyone", "X-CALENDARSERVER-ACCESS:PUBLIC\r\n" + event(""), true, true},
	} {
		open, alone := ForOthers("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:x\r\n" + test.events + "END:VCALENDAR\r\n")
		if open != test.open || alone != test.alone {
			t.Errorf("%s: open %v, alone %v", test.name, open, alone)
		}
	}
	for _, broken := range []string{"", "x", "BEGIN:VCALENDAR", strings.Repeat("BEGIN:VEVENT\r\n", 3)} {
		if open, alone := ForOthers(broken); open || alone {
			t.Errorf("%q: open %v, alone %v", broken, open, alone)
		}
	}
}
