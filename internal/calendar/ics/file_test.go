package ics

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

var fileNow = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

const oddZone = "BEGIN:VTIMEZONE\r\nTZID:Office\r\nBEGIN:STANDARD\r\nDTSTART:19700101T000000\r\nTZOFFSETFROM:%[1]s\r\nTZOFFSETTO:%[1]s\r\nEND:STANDARD\r\nEND:VTIMEZONE\r\n"

func fileOf(parts ...string) string {
	return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Google Inc//Google Calendar 70.9054//EN\r\nMETHOD:PUBLISH\r\nX-WR-CALNAME:Work\\, mostly\r\n" + strings.Join(parts, "") + "END:VCALENDAR\r\n"
}

func vevent(lines ...string) string {
	return "BEGIN:VEVENT\r\n" + strings.Join(lines, "\r\n") + "\r\nEND:VEVENT\r\n"
}

func TestReadFile(t *testing.T) {
	c := ReadFile(fileOf(
		fmt.Sprintf(oddZone, "+0400"),
		vevent("UID:a", "DTSTAMP:20260101T000000Z", "DTSTART;TZID=Office:20260105T090000", "RRULE:FREQ=DAILY", "SUMMARY:Series", "X-OTHER;X-A=1:kept",
			"BEGIN:VALARM", "ACTION:DISPLAY", "TRIGGER:-PT5M", "END:VALARM"),
		"BEGIN:VTODO\r\nUID:t\r\nEND:VTODO\r\n",
		vevent("UID:b", "DTSTART;TZID=Europe/Berlin:20260105T090000", "SUMMARY:No stamp and no zone"),
		vevent("UID:a", "DTSTAMP:20260101T000000Z", "RECURRENCE-ID;TZID=Office:20260106T090000", "DTSTART;TZID=Office:20260106T100000", "SUMMARY:Changed"),
		"BEGIN:VEVENT\r\nUID:broken\r\nSUMMARY:No end\r\n", // the next one is fine
		vevent("DTSTART:20260107T090000Z", "SUMMARY:No UID"),
		vevent("UID:c", "SUMMARY:No start"),
		vevent("UID:d", "DTSTART:20260107T090000Z", "SUMMARY:Two"), vevent("UID:d", "DTSTART:20260107T090000Z", "SUMMARY:Two"),
		vevent("UID:e", "DTSTART:20260107T090000Z", "SUMMARY:First"), vevent("UID:e", "DTSTART:20260108T090000Z", "SUMMARY:Second"),
	), fileNow)
	var titles, problems []string
	texts := map[string]string{}
	for _, e := range c.Entries {
		titles = append(titles, e.Title)
		texts[e.Title] = e.Text
	}
	for _, p := range c.Problems {
		problems = append(problems, fmt.Sprintf("%s@%d", p.Title, p.Line))
	}
	if got := strings.Join(titles, ","); got != "Series,No stamp and no zone,No UID,Two,First" {
		t.Errorf("entries %s", got)
	}
	if got := strings.Join(problems, ","); !strings.HasPrefix(got, "No end@") || !strings.Contains(got, "No start@") || !strings.Contains(got, "Second@") || len(problems) != 3 {
		t.Errorf("problems %s", got)
	}
	if c.Name != "Work, mostly" || c.Others != 1 {
		t.Errorf("name %q, %d others", c.Name, c.Others)
	}
	series := texts["Series"]
	for _, want := range []string{"TZID:Office", "X-OTHER;X-A=1:kept", "TRIGGER:-PT5M", "SUMMARY:Changed", "PRODID:-//Google"} {
		if !strings.Contains(series, want) {
			t.Errorf("%q is missing in\n%s", want, series)
		}
	}
	if strings.Contains(series, "METHOD") || strings.Count(series, "BEGIN:VEVENT") != 2 {
		t.Error(series)
	}
	if other := texts["No stamp and no zone"]; !strings.Contains(other, "DTSTAMP:20260102T030405Z") || !strings.Contains(other, "TZID:Europe/Berlin\r\n") || strings.Contains(other, "Office") {
		t.Error(other)
	}
	again := ReadFile(fileOf(vevent("DTSTART:20260107T090000Z", "SUMMARY:No UID")), fileNow.AddDate(0, 1, 0)).Entries[0]
	if !again.Invented || !strings.Contains(texts["No UID"], again.UID) {
		t.Error("another UID for the same event")
	}
}

// TestNobodyIsTold makes sure that neither Scrinium nor a server sees a reason to
// write to participants.
func TestNobodyIsTold(t *testing.T) {
	file := fileOf(vevent("UID:a", "DTSTART:20260107T090000Z", "SUMMARY:x", "ORGANIZER:mailto:me@example.org",
		"ATTENDEE;X-SCRINIUM-SENT=NO;PARTSTAT=NEEDS-ACTION:mailto:a@example.org", "ATTENDEE;SCHEDULE-AGENT=SERVER:mailto:b@example.org"))
	text := ReadFile(file, fileNow).Entries[0].Text
	if n := strings.Count(strings.ReplaceAll(text, "\r\n ", ""), "SCHEDULE-AGENT=CLIENT"); n != 3 || strings.Contains(text, "SCRINIUM-SENT") {
		t.Error(text)
	}
	if n := Unsent(text, fileNow); n != 0 {
		t.Errorf("%d have not been told", n)
	}
	if notices, err := Notices("", text, fileNow); err != nil || len(notices) > 0 {
		t.Errorf("%v %v", notices, err)
	}
}

func TestPrint(t *testing.T) {
	one := fileOf(vevent("UID:a", "DTSTAMP:20260101T000000Z", "DTSTART:20260107T090000Z", "SUMMARY:a\\, b", "LOCATION:", "ATTENDEE;CN=\"B, C\";ROLE=req-participant:mailto:a@example.org"))
	same := fileOf(vevent("DTSTART:20260107T090000Z", "ATTENDEE;ROLE=REQ-PARTICIPANT;CN=\"B, C\";SCHEDULE-AGENT=CLIENT:mailto:a@example.org", "UID:a", "DTSTAMP:20260301T000000Z", "SUMMARY:a, b"))
	other := strings.Replace(one, "a\\, b", "a\\, c", 1)
	a, _ := Print(one)
	b, _ := Print(same)
	c, _ := Print(other)
	if a != b || a == c {
		t.Errorf("same %v, different %v", a == b, a != c)
	}
}

func export(objects ...string) string {
	f := File{Name: "Work; and more", Color: "#aabbcc", Now: fileNow}
	for _, o := range objects {
		f.Look(o)
	}
	var b strings.Builder
	f.Begin(&b) //nolint:errcheck
	for _, o := range objects {
		f.Add(&b, o) //nolint:errcheck
	}
	f.End(&b) //nolint:errcheck
	return b.String()
}

func TestWriteFile(t *testing.T) {
	object := func(uid, zones, zone string) string {
		return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\n" + zones + vevent("UID:"+uid, "DTSTAMP:20260101T000000Z", "DTSTART;TZID="+zone+":20260107T090000", "SUMMARY:"+uid,
			"ATTENDEE;X-SCRINIUM-SENT=NO:mailto:a@example.org") + "END:VCALENDAR\r\n"
	}
	berlin := func(from int) string {
		c, err := writeZone(location("Europe/Berlin"), time.Date(from, 1, 1, 0, 0, 0, 0, time.UTC), fileNow)
		if err != nil {
			t.Fatal(err)
		}
		return c.String()
	}
	objects := []string{
		object("one", fmt.Sprintf(oddZone, "+0400"), "Office"), object("two", fmt.Sprintf(oddZone, "+0500"), "Office"), object("three", fmt.Sprintf(oddZone, "+0400"), "Office"),
		object("four", berlin(2026), "Europe/Berlin"), object("five", berlin(1990), "Europe/Berlin"),
		"BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VTODO\r\nUID:task\r\nEND:VTODO\r\nEND:VCALENDAR\r\n", "damaged",
	}
	file := export(objects...)
	if n := strings.Count(file, "BEGIN:VTIMEZONE"); n != 3 {
		t.Errorf("%d time zones in\n%s", n, file)
	}
	if strings.Contains(file, "X-SCRINIUM") || !strings.Contains(file, "UID:task") || strings.Contains(file, "damaged") {
		t.Error(file)
	}
	c := ReadFile(file, fileNow)
	if c.Name != "Work; and more" || c.Color != "#aabbcc" || len(c.Entries) != 5 || len(c.Problems) > 0 {
		t.Fatalf("%q %q %d %v", c.Name, c.Color, len(c.Entries), c.Problems)
	}
	for i, e := range c.Entries {
		before, err := Parse(objects[i])
		if err != nil {
			t.Fatal(err)
		}
		after, err := Parse(e.Text)
		if err != nil {
			t.Fatal(err)
		}
		a, _ := before.Bounds()
		b, _ := after.Bounds()
		if !a.Equal(b) || before.UID != after.UID {
			t.Errorf("%s was at %s, is at %s", e.UID, a, b)
		}
	}
}

func FuzzReadFile(f *testing.F) {
	f.Add(fileOf(fmt.Sprintf(oddZone, "+0400"), vevent("UID:a", "DTSTART;TZID=Office:20260105T090000", "RRULE:FREQ=DAILY"), vevent("UID:a", "RECURRENCE-ID:20260106T090000Z", "DTSTART:20260106T100000Z")))
	f.Add("BEGIN:VCALENDAR\nBEGIN:VEVENT\nBEGIN:VEVENT\nEND:VCALENDAR\nEND:VEVENT\n")
	f.Fuzz(func(t *testing.T, data string) {
		catchPanics = false
		c := ReadFile(data, fileNow)
		var texts []string
		for _, e := range c.Entries {
			if e.UID == "" {
				t.Fatal("an entry without a UID")
			}
			texts = append(texts, e.Text)
		}
		if len(texts) == 0 {
			return
		}
		again := ReadFile(export(texts...), fileNow)
		if len(again.Entries) == 0 {
			t.Fatal("the export has nothing")
		}
	})
}
