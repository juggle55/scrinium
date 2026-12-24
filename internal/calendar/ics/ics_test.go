package ics

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// object builds a file from events, each given by its lines without UID.
func object(events ...string) string {
	out := "BEGIN:VCALENDAR\nVERSION:2.0\nPRODID:-//Test//EN\n"
	for _, e := range events {
		if strings.HasPrefix(e, "BEGIN:") {
			out += e + "\n"
			continue
		}
		out += "BEGIN:VEVENT\nUID:one\nDTSTAMP:20260101T000000Z\n" + strings.TrimSpace(e) + "\nEND:VEVENT\n"
	}
	return strings.ReplaceAll(out+"END:VCALENDAR\n", "\n", "\r\n")
}

func parse(t *testing.T, data string) *Object {
	t.Helper()
	o, err := Parse(data)
	if err != nil {
		t.Fatalf("%v in\n%s", err, data)
	}
	return o
}

func zoneOf(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// expand returns the occurrences as "start/end title", in the zone of the
// user. from and to are days there.
func expand(t *testing.T, o *Object, user, from, to string) []string {
	t.Helper()
	loc := zoneOf(t, user)
	at := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02", s, loc)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	b := NewBudget()
	list := o.Expand(at(from), at(to), loc, b)
	if b.Exceeded {
		t.Error("budget exceeded")
	}
	slices.SortStableFunc(list, func(a, b Occurrence) int { return a.Start.Compare(b.Start) })
	var out []string
	for _, x := range list {
		format := "01-02 15:04"
		if x.AllDay {
			format = "01-02"
		}
		s := x.Start.In(loc).Format(format) + "/" + x.End.In(loc).Format(format)
		if title := x.Event.Summary(); title != "" {
			s += " " + title
		}
		if x.Event.Cancelled() {
			s += " cancelled"
		}
		if x.Incomplete {
			s += " incomplete"
		}
		out = append(out, s)

		// Each occurrence is found again by its key.
		if found, ok := o.Find(x.Key, loc); !ok || !found.Start.Equal(x.Start) || !found.End.Equal(x.End) || found.Event != x.Event {
			t.Errorf("Find(%q) = %+v %v, want %+v", x.Key, found, ok, x)
		}
		first, last := o.Bounds()
		if x.Start.Before(first) || (!last.IsZero() && x.End.After(last)) {
			t.Errorf("%s is outside of the bounds %s to %s", s, first, last)
		}
	}
	return out
}

const berlin = "Europe/Berlin"

func TestExpand(t *testing.T) {
	outlook := `BEGIN:VTIMEZONE
TZID:Custom
BEGIN:STANDARD
DTSTART:16010101T030000
TZOFFSETFROM:+0200
TZOFFSETTO:+0100
RRULE:FREQ=YEARLY;BYDAY=-1SU;BYMONTH=10
END:STANDARD
BEGIN:DAYLIGHT
DTSTART:16010101T020000
TZOFFSETFROM:+0100
TZOFFSETTO:+0200
RRULE:FREQ=YEARLY;BYDAY=-1SU;BYMONTH=3
END:DAYLIGHT
END:VTIMEZONE`
	for _, tt := range []struct {
		name           string
		events         []string
		user, from, to string
		want           []string
	}{
		{"UTC", []string{"DTSTART:20260702T090000Z\nDTEND:20260702T100000Z"}, berlin, "2026-07-02", "2026-07-03",
			[]string{"07-02 11:00/07-02 12:00"}},
		{"other zone", []string{"DTSTART;TZID=America/New_York:20260102T200000\nDURATION:PT1H30M"}, berlin, "2026-01-03", "2026-01-04",
			[]string{"01-03 02:00/01-03 03:30"}},
		{"no length", []string{"DTSTART:20260102T000000Z"}, "UTC", "2026-01-02", "2026-01-03", []string{"01-02 00:00/01-02 00:00"}},
		{"ends before it starts", []string{"DTSTART:20260102T100000Z\nDTEND:20260102T090000Z"}, "UTC", "2026-01-02", "2026-01-03", []string{"01-02 10:00/01-02 10:00"}},
		{"ends when the range starts", []string{"DTSTART:20260101T220000Z\nDTEND:20260102T000000Z"}, "UTC", "2026-01-02", "2026-01-03", nil},
		{"longer than the range", []string{"DTSTART:20251201T000000Z\nDTEND:20260301T000000Z"}, "UTC", "2026-01-02", "2026-01-03", []string{"12-01 00:00/03-01 00:00"}},
		{"flight", []string{"DTSTART;TZID=Europe/Berlin:20260102T100000\nDTEND;TZID=America/New_York:20260102T130000"}, berlin, "2026-01-02", "2026-01-03",
			[]string{"01-02 10:00/01-02 19:00"}},

		{"summer time", []string{"DTSTART;TZID=Europe/Berlin:20260327T090000\nDTEND;TZID=Europe/Berlin:20260327T100000\nRRULE:FREQ=DAILY"}, berlin, "2026-03-28", "2026-03-31",
			[]string{"03-28 09:00/03-28 10:00", "03-29 09:00/03-29 10:00", "03-30 09:00/03-30 10:00"}},
		{"winter time", []string{"DTSTART;TZID=Europe/Berlin:20261023T090000\nDURATION:PT1H\nRRULE:FREQ=DAILY"}, "America/New_York", "2026-10-24", "2026-10-27",
			[]string{"10-24 03:00/10-24 04:00", "10-25 04:00/10-25 05:00", "10-26 04:00/10-26 05:00"}},
		{"skipped and repeated hour", []string{"DTSTART;TZID=Europe/Berlin:20260328T023000\nRRULE:FREQ=DAILY;COUNT=3", "RECURRENCE-ID;TZID=Europe/Berlin:20260330T023000\nDTSTART;TZID=Europe/Berlin:20261025T023000"},
			"UTC", "2026-03-01", "2026-11-01", []string{"03-28 01:30/03-28 01:30", "03-29 01:30/03-29 01:30", "10-25 00:30/10-25 00:30"}},
		{"a day is not 24 hours", []string{"DTSTART;TZID=Europe/Berlin:20260328T120000\nDURATION:P1D", "RECURRENCE-ID:20200101T000000Z\nDTSTART;TZID=Europe/Berlin:20260328T120000\nDURATION:PT24H"}, berlin, "2026-03-28", "2026-03-31",
			[]string{"03-28 12:00/03-29 12:00", "03-28 12:00/03-29 13:00"}},

		{"until as date", []string{"DTSTART;TZID=Europe/Berlin:20260102T090000\nRRULE:FREQ=DAILY;UNTIL=20260104"}, berlin, "2026-01-01", "2026-02-01",
			[]string{"01-02 09:00/01-02 09:00", "01-03 09:00/01-03 09:00", "01-04 09:00/01-04 09:00"}},
		{"until in UTC", []string{"DTSTART;TZID=Europe/Berlin:20260102T090000\nRRULE:FREQ=DAILY;UNTIL=20260103T080000Z"}, berlin, "2026-01-01", "2026-02-01",
			[]string{"01-02 09:00/01-02 09:00", "01-03 09:00/01-03 09:00"}},
		{"count", []string{"DTSTART;VALUE=DATE:20260130\nRRULE:FREQ=MONTHLY;COUNT=2;BYMONTHDAY=30"}, berlin, "2026-01-01", "2027-01-01",
			[]string{"01-30/01-31", "03-30/03-31"}},
		{"last Friday", []string{"DTSTART:20260130T090000Z\nRRULE:FREQ=MONTHLY;BYDAY=-1FR;UNTIL=20260331T000000Z"}, "UTC", "2026-01-01", "2027-01-01",
			[]string{"01-30 09:00/01-30 09:00", "02-27 09:00/02-27 09:00", "03-27 09:00/03-27 09:00"}},
		{"start outside of the rule", []string{"DTSTART:20260101T090000Z\nRRULE:FREQ=WEEKLY;BYDAY=FR;UNTIL=20260103T000000Z"}, "UTC", "2026-01-01", "2026-02-01",
			[]string{"01-01 09:00/01-01 09:00", "01-02 09:00/01-02 09:00"}},

		{"exceptions in all forms", []string{"DTSTART;TZID=Europe/Berlin:20260101T090000\nRRULE:FREQ=DAILY;COUNT=6\nEXDATE;TZID=Europe/Berlin:20260102T090000,20260103T090000\nEXDATE:20260104T080000Z\nEXDATE;VALUE=DATE:20260105"},
			berlin, "2026-01-01", "2026-02-01", []string{"01-01 09:00/01-01 09:00", "01-06 09:00/01-06 09:00"}},
		{"extra dates without a rule", []string{"DTSTART:20260101T090000Z\nDURATION:PT1H\nRDATE:20260103T090000Z,20260105T100000Z\nRDATE;VALUE=PERIOD:20260106T090000Z/PT5H\nRDATE:20260101T090000Z"},
			"UTC", "2026-01-01", "2026-02-01", []string{"01-01 09:00/01-01 10:00", "01-03 09:00/01-03 10:00", "01-05 10:00/01-05 11:00", "01-06 09:00/01-06 10:00"}},

		{"changed occurrence", []string{"DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=3\nSUMMARY:a", "RECURRENCE-ID:20260102T090000Z\nDTSTART:20260102T110000Z\nSUMMARY:b"},
			"UTC", "2026-01-01", "2026-02-01", []string{"01-01 09:00/01-01 09:00 a", "01-02 11:00/01-02 11:00 b", "01-03 09:00/01-03 09:00 a"}},
		{"moved into the range", []string{"DTSTART:20260101T090000Z\nRRULE:FREQ=MONTHLY\nSUMMARY:a", "RECURRENCE-ID:20260301T090000Z\nDTSTART:20260115T090000Z\nSUMMARY:b"},
			"UTC", "2026-01-10", "2026-01-20", []string{"01-15 09:00/01-15 09:00 b"}},
		{"moved out of the range", []string{"DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY\nSUMMARY:a", "RECURRENCE-ID:20260102T090000Z\nDTSTART:20270115T090000Z\nSUMMARY:b"},
			"UTC", "2026-01-02", "2026-01-04", []string{"01-03 09:00/01-03 09:00 a"}},
		{"cancelled occurrence", []string{"DTSTART:20260101T090000Z\nRRULE:FREQ=DAILY;COUNT=2", "RECURRENCE-ID:20260102T090000Z\nDTSTART:20260102T090000Z\nSTATUS:CANCELLED"},
			"UTC", "2026-01-01", "2026-02-01", []string{"01-01 09:00/01-01 09:00", "01-02 09:00/01-02 09:00 cancelled"}},
		{"changed occurrences only", []string{"RECURRENCE-ID:20260102T090000Z\nDTSTART:20260102T110000Z\nSUMMARY:b", "RECURRENCE-ID:20260103T090000Z\nDTSTART:20260103T110000Z\nSUMMARY:c"},
			"UTC", "2026-01-01", "2026-02-01", []string{"01-02 11:00/01-02 11:00 b", "01-03 11:00/01-03 11:00 c"}},

		{"whole days east", []string{"DTSTART;VALUE=DATE:20260102\nDTEND;VALUE=DATE:20260104"}, "Pacific/Kiritimati", "2026-01-03", "2026-01-04", []string{"01-02/01-04"}},
		{"whole days west", []string{"DTSTART;VALUE=DATE:20260102\nDTEND;VALUE=DATE:20260104"}, "America/New_York", "2026-01-01", "2026-01-02", nil},
		{"the end is not included", []string{"DTSTART;VALUE=DATE:20260102\nDTEND;VALUE=DATE:20260104"}, "America/New_York", "2026-01-04", "2026-01-05", nil},
		{"whole day without VALUE", []string{"DTSTART:20260102\nDTEND:20260102"}, berlin, "2026-01-01", "2026-02-01", []string{"01-02/01-03"}},
		{"whole days in summer time", []string{"DTSTART;VALUE=DATE:20260328\nRRULE:FREQ=DAILY;COUNT=3"}, berlin, "2026-03-28", "2026-04-28",
			[]string{"03-28/03-29", "03-29/03-30", "03-30/03-31"}},
		{"local time east", []string{"DTSTART:20260102T090000\nRRULE:FREQ=DAILY;COUNT=2"}, "Pacific/Kiritimati", "2026-01-02", "2026-01-04",
			[]string{"01-02 09:00/01-02 09:00", "01-03 09:00/01-03 09:00"}},
		{"local time west", []string{"DTSTART:20260102T090000"}, "America/New_York", "2026-01-02", "2026-01-03", []string{"01-02 09:00/01-02 09:00"}},

		{"Windows zone", []string{"DTSTART;TZID=W. Europe Standard Time:20260702T090000"}, "UTC", "2026-07-02", "2026-07-03", []string{"07-02 07:00/07-02 07:00"}},
		{"zone with a prefix", []string{"DTSTART;TZID=/mozilla.org/20050126_1/America/Argentina/Buenos_Aires:20260702T090000"}, "UTC", "2026-07-02", "2026-07-03", []string{"07-02 12:00/07-02 12:00"}},
		{"own zone in summer", []string{outlook, "DTSTART;TZID=Custom:20260327T090000\nDTEND;TZID=Custom:20260327T100000\nRRULE:FREQ=DAILY;UNTIL=20260329T070000Z"}, "UTC", "2026-03-01", "2026-04-01",
			[]string{"03-27 08:00/03-27 09:00", "03-28 08:00/03-28 09:00", "03-29 07:00/03-29 08:00"}},
		{"own zone in winter", []string{outlook, "DTSTART;TZID=Custom:20261024T090000\nRRULE:FREQ=DAILY;COUNT=2"}, "UTC", "2026-10-01", "2026-11-01",
			[]string{"10-24 07:00/10-24 07:00", "10-25 08:00/10-25 08:00"}},
		{"unknown zone", []string{"DTSTART;TZID=Nowhere:20260102T090000"}, "America/New_York", "2026-01-02", "2026-01-03", []string{"01-02 09:00/01-02 09:00"}},

		{"every second", []string{"DTSTART:20260102T090000Z\nRRULE:FREQ=SECONDLY"}, "UTC", "2026-01-01", "2027-01-01", []string{"01-02 09:00/01-02 09:00 incomplete"}},
		{"unknown rule", []string{"DTSTART:20260102T090000Z\nRRULE:FREQ=SOMETIMES"}, "UTC", "2026-01-01", "2027-01-01", []string{"01-02 09:00/01-02 09:00 incomplete"}},
		{"lower case rule", []string{"DTSTART:20260102T090000Z\nRRULE:freq=daily;count=2;"}, "UTC", "2026-01-01", "2027-01-01", []string{"01-02 09:00/01-02 09:00", "01-03 09:00/01-03 09:00"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got := expand(t, parse(t, object(tt.events...)), tt.user, tt.from, tt.to)
			if !slices.Equal(got, tt.want) {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}
}

// The own description of a zone must give the same times as the real zone.
func TestOwnZone(t *testing.T) {
	data := object(`BEGIN:VTIMEZONE
TZID:Mine
BEGIN:DAYLIGHT
DTSTART:19810329T020000
TZOFFSETFROM:+0100
TZOFFSETTO:+0200
RRULE:FREQ=YEARLY;BYMONTH=3;BYDAY=-1SU
END:DAYLIGHT
BEGIN:STANDARD
DTSTART:19961027T030000
TZOFFSETFROM:+0200
TZOFFSETTO:+0100
RRULE:FREQ=YEARLY;BYMONTH=10;BYDAY=-1SU
END:STANDARD
END:VTIMEZONE`, "DTSTART;TZID=Mine:20260101T000000")
	own := parse(t, data).events[0].start.zone
	real := ianaZone{zoneOf(t, berlin)}
	if own == nil {
		t.Fatal("no zone")
	}
	for wall := time.Date(2026, 1, 1, 0, 30, 0, 0, time.UTC); wall.Year() < 2028; wall = wall.Add(time.Hour) {
		if a, b := own.toUTC(wall), real.toUTC(wall); !a.Equal(b) {
			t.Errorf("toUTC(%s) = %s, want %s", wall, a, b)
		}
		if a, b := own.toWall(wall), real.toWall(wall); !a.Equal(b) {
			t.Errorf("toWall(%s) = %s, want %s", wall, a, b)
		}
	}
}

func TestWindowsZonesExist(t *testing.T) {
	for windows, name := range windowsZones {
		if location(name) == nil {
			t.Errorf("%s: %s does not exist", windows, name)
		}
	}
}

func TestUnreadable(t *testing.T) {
	for _, data := range []string{"", "x", object("SUMMARY:secret"), object("DTSTART:secret"), object("DTSTART:20261301T000000"),
		"BEGIN:VCALENDAR\r\nsecret\r\nEND:VCALENDAR\r\n"} {
		if _, err := Parse(data); err == nil || strings.Contains(err.Error(), "secret") {
			t.Errorf("%q: %v", data, err)
		}
	}
	task := "BEGIN:VCALENDAR\r\nBEGIN:VTODO\r\nUID:1\r\nEND:VTODO\r\nEND:VCALENDAR\r\n"
	if o := parse(t, task); o.HasEvents() {
		t.Error("a task counts as an event")
	}
}

func TestDetails(t *testing.T) {
	o := parse(t, object("DTSTART;TZID=W. Europe Standard Time:20260102T090000\nDTEND;TZID=W. Europe Standard Time:20260102T100000\nRRULE:FREQ=WEEKLY\n"+
		"SUMMARY:Lunch\\, late\\n<b>x</b>\nLOCATION:Berlin, Room 1\nDESCRIPTION:a\\nb\\; c \\x\nURL:javascript:alert(1)\n"+
		"ORGANIZER;CN=\"Doe, Jane\":MAILTO:jane@example.test\nATTENDEE;PARTSTAT=ACCEPTED;ROLE=OPT-PARTICIPANT:mailto:bob@example.test\nATTENDEE:urn:x\n"+
		"BEGIN:VALARM\nACTION:DISPLAY\nTRIGGER:-PT15M\nEND:VALARM\nBEGIN:VALARM\nTRIGGER;RELATED=END:PT0S\nEND:VALARM\nBEGIN:VALARM\nTRIGGER;VALUE=DATE-TIME:20260101T090000Z\nEND:VALARM",
		"RECURRENCE-ID:20260109T080000Z\nDTSTART:20260109T090000Z\nURL:https://example.test/x"))
	e := o.events[0]
	if e.Summary() != "Lunch, late <b>x</b>" || e.Location() != "Berlin, Room 1" {
		t.Errorf("%q %q", e.Summary(), e.Location())
	}
	d := o.Details(Occurrence{Event: e, start: e.start})
	want := Details{Description: "a\nb; c \\x", TimeZone: berlin, Recurrence: "FREQ=WEEKLY", Organizer: d.Organizer,
		Attendees: []Person{{"", "bob@example.test", "accepted", true, "", ""}, {"", "", "needs-action", false, "", ""}},
		Reminders: []Reminder{{900, ""}, {-3600, ""}, {0, "2026-01-01T09:00:00Z"}},
		Times:     Times{Start: "2026-01-02T09:00", End: "2026-01-02T10:00", TimeZone: berlin}}
	if fmt.Sprintf("%+v", d) != fmt.Sprintf("%+v", want) || d.Organizer == nil || *d.Organizer != (Person{"Doe, Jane", "jane@example.test", "needs-action", false, "", ""}) {
		t.Errorf("got  %+v\nwant %+v", d, want)
	}
	if d := o.Details(Occurrence{Event: o.changed[0], start: o.changed[0].start}); d.Recurrence != "FREQ=WEEKLY" || d.URL != "https://example.test/x" {
		t.Errorf("changed occurrence: %+v", d)
	}
}

// harmful rules keep a naive program busy for long or forever.
var harmful = []string{
	"FREQ=SECONDLY", "FREQ=MINUTELY;INTERVAL=1", "FREQ=HOURLY", "FREQ=HOURLY;INTERVAL=2;BYHOUR=10", "FREQ=HOURLY;BYMONTH=2;BYMONTHDAY=30",
	"FREQ=DAILY;BYMONTH=2;BYMONTHDAY=30", "FREQ=DAILY;INTERVAL=9000000000000000000", "FREQ=DAILY;INTERVAL=9999", "FREQ=DAILY;COUNT=2000000000",
	"FREQ=DAILY;BYSETPOS=5", "FREQ=YEARLY;BYWEEKNO=53;BYMONTH=6", "FREQ=DAILY;BYSECOND=" + strings.Repeat("0,", 50_000) + "0",
	"FREQ=DAILY;BYHOUR=0,1,2,3,4,5,6,7,8,9;BYMINUTE=0,1,2,3,4,5,6,7,8,9", "FREQ=YEARLY;UNTIL=99991231T235959Z", "FREQ=DAILY;COUNT=-1", "FREQ=DAILY;COUNT=0",
}

func TestHarmfulRules(t *testing.T) {
	loc := zoneOf(t, berlin)
	start := time.Now()
	for _, rule := range harmful {
		for _, begin := range []string{"DTSTART:19000101T090000Z", "DTSTART:00010101T090000Z", "DTSTART;VALUE=DATE:99991231"} {
			one := time.Now()
			o := parse(t, object(begin+"\nRRULE:"+rule))
			o.Bounds()
			b := NewBudget()
			o.Expand(time.Date(2026, 1, 1, 0, 0, 0, 0, loc), time.Date(2027, 1, 1, 0, 0, 0, 0, loc), loc, b)
			if d := time.Since(one); d > 2*time.Second {
				t.Errorf("%.60s from %s took %s", rule, begin, d)
			}
		}
	}
	t.Log(len(harmful), "rules in", time.Since(start))

	// Many of them together are limited, too.
	o := parse(t, object("DTSTART:19990101T090000Z\nRRULE:FREQ=HOURLY"))
	b, one := NewBudget(), time.Now()
	for range 1000 {
		o.Expand(time.Date(2026, 1, 1, 0, 0, 0, 0, loc), time.Date(2027, 1, 1, 0, 0, 0, 0, loc), loc, b)
	}
	if !b.Exceeded || time.Since(one) > 5*time.Second {
		t.Errorf("exceeded %v after %s", b.Exceeded, time.Since(one))
	}
}

func FuzzParse(f *testing.F) {
	for _, rule := range harmful {
		if len(rule) < 200 {
			f.Add(object("DTSTART:20260101T090000Z\nRRULE:" + rule))
		}
	}
	f.Add(object("DTSTART;TZID=X:20260101T090000\nDURATION:P1DT2H\nEXDATE:20260102T090000Z\nRDATE;VALUE=PERIOD:20260103T090000Z/PT1H\nATTENDEE;CN=a:mailto:b\nBEGIN:VALARM\nTRIGGER:-PT5M\nEND:VALARM",
		"RECURRENCE-ID;VALUE=DATE:20260104\nDTSTART:20260105"))
	catchPanics = false
	defer func() { catchPanics = true }()
	f.Fuzz(func(t *testing.T, data string) {
		start := time.Now()
		o, err := Parse(data)
		if err != nil {
			return
		}
		o.Bounds()
		b := NewBudget()
		from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		for _, x := range o.Expand(from, from.AddDate(1, 0, 0), time.UTC, b) {
			if x.End.Before(x.Start) {
				t.Errorf("ends %s before it starts %s", x.End, x.Start)
			}
			o.Details(x)
			o.Find(x.Key, time.UTC)
			break
		}
		if d := time.Since(start); d > 3*time.Second {
			t.Errorf("took %s", d)
		}
	})
}

func BenchmarkSixWeeks(b *testing.B) {
	var objects []string
	for i := range 1000 {
		objects = append(objects, object(fmt.Sprintf("DTSTART;TZID=Europe/Berlin:20160104T%02d0000\nDURATION:PT1H\nRRULE:FREQ=WEEKLY;BYDAY=MO,WE\nEXDATE;TZID=Europe/Berlin:20260107T090000\nSUMMARY:x", i%24)))
	}
	loc, _ := time.LoadLocation(berlin)
	for b.Loop() {
		budget := NewBudget()
		for _, data := range objects {
			o, _ := Parse(data)
			o.Expand(time.Date(2026, 1, 1, 0, 0, 0, 0, loc), time.Date(2026, 2, 12, 0, 0, 0, 0, loc), loc, budget)
		}
	}
}
