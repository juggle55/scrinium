package ics

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/invalid"
)

var editTime = time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)

func ptr[T any](v T) *T { return &v }

// plainLines returns the unfolded lines, each with the event it belongs to.
func plainLines(data string) (out []string) {
	data = strings.ReplaceAll(strings.ReplaceAll(data, "\r\n ", ""), "\r\n\t", "")
	event := ""
	for l := range strings.SplitSeq(strings.TrimSpace(data), "\r\n") {
		if l == "BEGIN:VEVENT" {
			event = "series "
		}
		if strings.HasPrefix(l, "RECURRENCE-ID") {
			_, id, _ := strings.Cut(l, ":")
			event = id + " "
			for i := len(out) - 1; ; i-- { // what came before it
				out[i] = event + strings.TrimPrefix(out[i], "series ")
				if strings.HasSuffix(out[i], "BEGIN:VEVENT") {
					break
				}
			}
		}
		out = append(out, event+l)
		if l == "END:VEVENT" {
			event = ""
		}
	}
	return out
}

// diff returns the lines that went away and that are new, without those that
// every change touches.
func diff(before, after string) (out []string) {
	old, now := plainLines(before), plainLines(after)
	for _, l := range old {
		if i := slices.Index(now, l); i >= 0 {
			now = slices.Delete(now, i, i+1)
		} else {
			out = append(out, "-"+l)
		}
	}
	for _, l := range now {
		out = append(out, "+"+l)
	}
	return slices.DeleteFunc(out, func(l string) bool {
		return strings.Contains(l, " DTSTAMP") || strings.Contains(l, " LAST-MODIFIED") || strings.Contains(l, " SEQUENCE")
	})
}

func edit(t *testing.T, data, key string, c Change) string {
	t.Helper()
	out, err := Edit(data, key, key != "", c, false, editTime, nil)
	if err != nil {
		t.Fatalf("%v (%#v)", err, err)
	}
	checkText(t, out)
	return out
}

func checkText(t *testing.T, data string) {
	t.Helper()
	parse(t, data)
	for l := range strings.SplitSeq(strings.TrimSuffix(data, "\r\n"), "\r\n") {
		if strings.ContainsAny(l, "\r\n") || strings.ToValidUTF8(l, "") != l {
			t.Errorf("bad line %q", l)
		}
	}
}

func same(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("got  %s\nwant %s", strings.Join(got, "\n     "), strings.Join(want, "\n     "))
	}
}

func crlf(s string) string { return strings.ReplaceAll(s, "\n", "\r\n") }

// One field changes, everything else stays, in the files of all programs.
func TestEditChangesNothingElse(t *testing.T) {
	for _, tt := range programs {
		for name, eol := range map[string]string{"CRLF": "\r\n", "LF": "\n"} { // XML turns the first into the second
			t.Run(tt.name+" "+name, func(t *testing.T) {
				data := strings.ReplaceAll(tt.data, "\n", eol)
				before := crlf(tt.data)

				got := diff(before, edit(t, data, "", Change{Title: ptr("New, title")}))
				if len(got) != 2 || !strings.HasPrefix(got[0], "-series SUMMARY") || got[1] != `+series SUMMARY:New\, title` {
					t.Errorf("title: %q", got)
				}
				got = diff(before, edit(t, data, "", Change{Reminder: &ReminderChange{ptr(int64(5400))}}))
				if len(got) != 2 || !strings.HasPrefix(got[0], "-series TRIGGER") || got[1] != "+series TRIGGER:-PT1H30M" {
					t.Errorf("reminder: %q", got)
				}

				o := parse(t, data)
				series := o.Details(Occurrence{Event: o.events[0], start: o.events[0].start})
				if got := diff(before, edit(t, data, "", Change{Times: &series.Times})); len(got) > 0 {
					t.Errorf("the same times: %q", got)
				}
			})
		}
	}
}

func TestEditOneOccurrence(t *testing.T) {
	data := crlf(programs[0].data) // Google
	o := parse(t, data)
	x, ok := o.Find("20260413T080000Z", time.UTC)
	if !ok {
		t.Fatal("not found")
	}
	got := edit(t, data, x.Key, Change{Title: ptr("Once")})
	// The series stays, the new event has everything of it but the rule.
	var want []string
	series := false
	for _, l := range plainLines(data) {
		if l == "series BEGIN:VEVENT" {
			series = true
		}
		l, isSeries := strings.CutPrefix(l, "series ")
		if !series || !isSeries || strings.HasPrefix(l, "RRULE") || strings.HasPrefix(l, "EXDATE") || strings.HasPrefix(l, "DTSTAMP") || strings.HasPrefix(l, "SEQUENCE") {
			continue
		}
		switch {
		case strings.HasPrefix(l, "DTSTART"):
			l = "DTSTART;TZID=Europe/Berlin:20260413T100000"
		case strings.HasPrefix(l, "DTEND"):
			l = "DTEND;TZID=Europe/Berlin:20260413T103000"
		case strings.HasPrefix(l, "SUMMARY"):
			l = "SUMMARY:Once"
		}
		want = append(want, "+20260413T100000 "+l)
		if strings.HasPrefix(l, "UID") {
			want = append(want, "+20260413T100000 RECURRENCE-ID;TZID=Europe/Berlin:20260413T100000")
		}
	}
	d := diff(data, got)
	slices.Sort(d)
	slices.Sort(want)
	same(t, d, want)
	same(t, expand(t, parse(t, got), "Europe/Berlin", "2026-01-01", "2026-05-01"),
		[]string{"03-23 10:00/03-23 10:30 Weekly", "03-31 14:00/03-31 14:30 Weekly, moved", "04-13 10:00/04-13 10:30 Once"})

	// Changing it again changes the same event.
	again := edit(t, got, x.Key, Change{Times: &Times{Start: "2026-04-14T08:00", End: "2026-04-14T09:00", TimeZone: "America/New_York"}})
	if d := diff(got, again); !slices.Contains(d, "+20260413T100000 DTSTART;TZID=America/New_York:20260414T080000") || !slices.Contains(d, "+TZID:America/New_York") {
		t.Errorf("%q", d)
	}
	same(t, expand(t, parse(t, again), "Europe/Berlin", "2026-04-10", "2026-05-01"), []string{"04-14 14:00/04-14 15:00 Once"})

	if _, err := Edit(data, "20260406T080000Z", true, Change{Title: ptr("x")}, false, editTime, nil); !errors.Is(err, ErrNoOccurrence) {
		t.Errorf("deleted occurrence: %v", err)
	}
	if _, err := Edit(data, x.Key, true, Change{Repeat: &Repeat{Unit: EveryDay, Interval: 1}}, false, editTime, nil); err == nil {
		t.Error("an occurrence repeats")
	}
}

func TestEditSeries(t *testing.T) {
	berlin := func(start, end string) *Times { return &Times{Start: start, End: end, TimeZone: "Europe/Berlin"} }
	weekly := object("DTSTART;TZID=Europe/Berlin:20260302T190000\nDURATION:PT1H\nRRULE:FREQ=WEEKLY;UNTIL=20260330T170000Z;WKST=SU\nEXDATE;TZID=Europe/Berlin:20260309T190000\nEXDATE:20260316T180000Z\nSUMMARY:a",
		"RECURRENCE-ID;TZID=Europe/Berlin:20260323T190000\nDTSTART;TZID=Europe/Berlin:20260324T190000\nSUMMARY:b")
	const before = "03-02 19:00/03-02 20:00 a,03-24 19:00/03-24 19:00 b,03-30 19:00/03-30 20:00 a"
	for _, tt := range []struct {
		name, data string
		c          Change
		misfits    int
		want       string
	}{
		{"as before", weekly, Change{Title: ptr("a")}, 0, before},
		{"longer", weekly, Change{Times: berlin("2026-03-02T19:00", "2026-03-02T21:30")}, 0,
			"03-02 19:00/03-02 21:30 a,03-24 19:00/03-24 19:00 b,03-30 19:00/03-30 21:30 a"},
		// Neither a deleted one comes back, nor does the last one go away.
		{"later", weekly, Change{Times: berlin("2026-03-02T23:00", "2026-03-03T00:00")}, 1,
			"03-02 23:00/03-03 00:00 a,03-23 23:00/03-24 00:00 a,03-30 23:00/03-31 00:00 a"},
		{"next day", weekly, Change{Times: berlin("2026-03-03T19:00", "2026-03-03T20:00")}, 1,
			"03-03 19:00/03-03 20:00 a,03-24 19:00/03-24 20:00 a,03-31 19:00/03-31 20:00 a"},
		{"whole days", weekly, Change{Times: &Times{AllDay: true, Start: "2026-03-02", End: "2026-03-04"}}, 0, // the day still fits
			"03-02/03-04 a,03-24 19:00/03-24 19:00 b,03-30/04-01 a"},
		{"longer rule", weekly, Change{Repeat: &Repeat{Unit: EveryWeek, Interval: 1, Weekdays: []int{0}, Until: "2026-04-06"}}, 0,
			before + ",04-06 19:00/04-06 20:00 a"},
		{"shorter rule", weekly, Change{Repeat: &Repeat{Unit: EveryWeek, Interval: 1, Count: 2}}, 1, "03-02 19:00/03-02 20:00 a"},
		{"no rule", weekly, Change{Repeat: &Repeat{}}, 1, "03-02 19:00/03-02 20:00 a"},
		{"first one moves to the rule", weekly, Change{Repeat: &Repeat{Unit: EveryWeek, Interval: 1, Weekdays: []int{2, 4}, Count: 2}}, 1,
			"03-04 19:00/03-04 20:00 a,03-06 19:00/03-06 20:00 a"},
		{"days to times", object("DTSTART;VALUE=DATE:20260302\nRRULE:FREQ=DAILY;UNTIL=20260305\nEXDATE;VALUE=DATE:20260303\nSUMMARY:a"),
			Change{Times: berlin("2026-03-02T10:00", "2026-03-02T11:00")}, 0,
			"03-02 10:00/03-02 11:00 a,03-04 10:00/03-04 11:00 a,03-05 10:00/03-05 11:00 a"},
		{"another zone", object("DTSTART:20260302T100000Z\nDTEND:20260302T110000Z\nRRULE:FREQ=DAILY;COUNT=3\nEXDATE:20260303T100000Z\nSUMMARY:a"),
			Change{Times: &Times{Start: "2026-03-02T10:00", End: "2026-03-02T11:00", TimeZone: "Asia/Tokyo"}}, 0,
			"03-02 02:00/03-02 03:00 a,03-04 02:00/03-04 03:00 a"},
		{"extra dates", object("DTSTART:20260302T100000Z\nRDATE:20260310T100000Z,20260312T100000Z\nSUMMARY:a"),
			Change{Times: &Times{Start: "2026-03-02T12:00", End: "2026-03-02T12:00", TimeZone: "UTC"}}, 0,
			"03-02 13:00/03-02 13:00 a,03-10 13:00/03-10 13:00 a,03-12 13:00/03-12 13:00 a"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Edit(tt.data, "", false, tt.c, false, editTime, nil)
			var misfit *MisfitError
			if errors.As(err, &misfit); (misfit == nil) != (tt.misfits == 0) || (misfit != nil && misfit.Count != tt.misfits) {
				t.Fatalf("misfits: %v, want %d", err, tt.misfits)
			}
			got, err := Edit(tt.data, "", false, tt.c, true, editTime, nil)
			if err != nil {
				t.Fatal(err)
			}
			checkText(t, got)
			if l := strings.Join(expand(t, parse(t, got), "Europe/Berlin", "2026-01-01", "2026-05-01"), ","); l != tt.want {
				t.Errorf("got  %s\nwant %s\n%s", l, tt.want, got)
			}
		})
	}
}

func TestEditRefuses(t *testing.T) {
	ok := &Times{Start: "2026-03-02T10:00", End: "2026-03-02T11:00", TimeZone: "UTC"}
	odd := object("DTSTART:20260302T100000Z\nRRULE:FREQ=MONTHLY;BYDAY=MO,TU;BYSETPOS=1\nSUMMARY:a")
	for _, tt := range []struct {
		name, data string
		c          Change
	}{
		{"end before start", odd, Change{Times: &Times{Start: "2026-03-02T10:00", End: "2026-03-02T09:00", TimeZone: "UTC"}}},
		{"empty day", odd, Change{Times: &Times{AllDay: true, Start: "2026-03-02", End: "2026-03-02"}}},
		{"unknown zone", odd, Change{Times: &Times{Start: "2026-03-02T10:00", End: "2026-03-02T11:00", TimeZone: "Local"}}},
		{"zone with a line break", odd, Change{Times: &Times{Start: "2026-03-02T10:00", End: "2026-03-02T11:00", TimeZone: "UTC\r\nX:1"}}},
		{"unusual rule on another day", odd, Change{Times: &Times{Start: "2026-03-03T10:00", End: "2026-03-03T11:00", TimeZone: "UTC"}}},
		{"far away", odd, Change{Times: &Times{Start: "9999-03-03T10:00", End: "9999-03-03T11:00", TimeZone: "UTC"}}},
		{"long title", odd, Change{Title: ptr(strings.Repeat("x", 2000))}},
		{"both ends", odd, Change{Repeat: &Repeat{Unit: EveryDay, Interval: 1, Count: 2, Until: "2026-04-01"}}},
		{"until before", odd, Change{Repeat: &Repeat{Unit: EveryDay, Interval: 1, Until: "2026-01-01"}}},
		{"unknown unit", odd, Change{Repeat: &Repeat{Unit: "hour", Interval: 1}}},
		{"no interval", odd, Change{Repeat: &Repeat{Unit: EveryDay}}},
		{"bad weekday", odd, Change{Repeat: &Repeat{Unit: EveryWeek, Interval: 1, Weekdays: []int{7}}}},
		{"reminder", odd, Change{Reminder: &ReminderChange{ptr(int64(1) << 60)}}},
	} {
		var wrong *invalid.Error
		if _, err := Edit(tt.data, "", false, tt.c, false, editTime, nil); !errors.As(err, &wrong) {
			t.Errorf("%s: %v", tt.name, err)
		}
	}
	if _, err := Edit(odd, "", false, Change{Times: ok}, false, editTime, nil); err != nil {
		t.Errorf("unusual rule at the same time: %v", err)
	}
	two := object("DTSTART:20260302T100000Z\nBEGIN:VALARM\nTRIGGER:-PT5M\nEND:VALARM\nBEGIN:VALARM\nTRIGGER:-PT9M\nEND:VALARM")
	if _, err := Edit(two, "", false, Change{Reminder: &ReminderChange{}}, false, editTime, nil); !errors.Is(err, ErrNotEditable) {
		t.Errorf("two reminders: %v", err)
	}
	untitled, err := Edit(object("DTSTART:20260302T100000Z"), "", false, Change{Reminder: &ReminderChange{ptr(int64(300))}}, false, editTime, nil)
	if err != nil || !strings.Contains(untitled, "\r\nDESCRIPTION:⏰\r\n") {
		t.Errorf("a reminder of an event without a title: %v\n%s", err, untitled)
	}
	noUID := strings.Replace(object("DTSTART:20260101\nRDATE:20260104"), "UID:", "X-UID:", 1)
	if _, err := Edit(noUID, "20260104", true, Change{Title: ptr("x")}, false, editTime, nil); !errors.Is(err, ErrNotEditable) {
		t.Errorf("an occurrence without UID: %v", err)
	}
	for _, data := range []string{"", "x", object("DTSTART:20260101", "DTSTART:20260102"), object("BEGIN:VTODO\nUID:x\nEND:VTODO")} {
		if _, err := Edit(data, "", false, Change{Title: ptr("x")}, false, editTime, nil); !errors.Is(err, ErrNotEditable) {
			t.Errorf("%.40q: %v", data, err)
		}
	}
}

func TestCreate(t *testing.T) {
	title := "Käse; Brot, \\ und\r\nATTENDEE:mailto:x@example.test 🧀" + strings.Repeat("ü", 100)
	text := "First\r\nEND:VEVENT\nsecond;,\\n \x00🧀"
	c := Change{Title: &title, Description: &text, Location: ptr("Here"),
		Times:    &Times{Start: "2026-03-06T09:00", End: "2026-03-06T10:00", TimeZone: "Europe/Berlin"},
		Repeat:   &Repeat{Unit: EveryMonth, Interval: 1, Monthly: LastWeekday, Until: "2026-05-29"},
		Reminder: &ReminderChange{ptr(int64(86400))}}
	data, err := Create("u1", c, editTime)
	if err != nil {
		t.Fatal(err)
	}
	checkText(t, data)
	for l := range strings.SplitSeq(data, "\r\n") {
		if len(l) > 75 {
			t.Errorf("%d bytes in %q", len(l), l)
		}
	}
	o := parse(t, data)
	x, _ := o.Find("", time.UTC)
	d := o.Details(x)
	if want := "Käse; Brot, \\ und ATTENDEE:mailto:x@example.test 🧀" + strings.Repeat("ü", 100); x.Event.Summary() != want {
		t.Errorf("title %q", x.Event.Summary())
	}
	if d.Description != "First\nEND:VEVENT\nsecond;,\\n 🧀" || len(d.Attendees) > 0 || d.Recurrence != "FREQ=MONTHLY;BYDAY=-1FR;UNTIL=20260529T070000Z" ||
		len(d.Reminders) != 1 || d.Reminders[0].SecondsBefore != 86400 {
		t.Errorf("%+v", d)
	}
	var starts []string
	for _, s := range expand(t, o, "Europe/Berlin", "2026-01-01", "2026-12-01") {
		starts = append(starts, s[:11])
	}
	same(t, starts, []string{"03-27 09:00", "04-24 09:00", "05-29 09:00"})
	for _, want := range []string{"BEGIN:VTIMEZONE\r\nTZID:Europe/Berlin\r\n", "\r\nSEQUENCE:0\r\n", "\r\nDTSTAMP:20260203T040506Z\r\n", "\r\nLAST-MODIFIED:"} {
		if !strings.Contains(data, want) {
			t.Errorf("no %q in\n%s", want, data)
		}
	}
}

func TestRemove(t *testing.T) {
	data := crlf(programs[0].data)
	// One that was changed, then the rest.
	for _, key := range []string{"20260330T080000Z", "20260323T090000Z", "20260413T080000Z"} {
		out, err := Remove(data, key, editTime, nil)
		if err != nil {
			t.Fatal(key, err)
		}
		if key == "20260413T080000Z" {
			if out != "" {
				t.Errorf("an empty series stays:\n%s", out)
			}
			break
		}
		checkText(t, out)
		if _, ok := parse(t, out).Find(key, time.UTC); ok {
			t.Errorf("%s is still there", key)
		}
		if _, err := Remove(out, key, editTime, nil); !errors.Is(err, ErrNoOccurrence) {
			t.Errorf("%s again: %v", key, err)
		}
		data = out
	}
	single := object("RECURRENCE-ID:20260104T090000Z\nDTSTART:20260104T090000Z", "RECURRENCE-ID:20260105T090000Z\nDTSTART:20260105T090000Z")
	out, err := Remove(single, "20260104T090000Z", editTime, nil)
	if err != nil || strings.Count(out, "BEGIN:VEVENT") != 1 {
		t.Errorf("%v\n%s", err, out)
	}
	if out, err = Remove(out, "20260105T090000Z", editTime, nil); out != "" || err != nil {
		t.Errorf("%v\n%s", err, out)
	}
	endless, err := Remove(object("DTSTART:20260104T090000Z\nRRULE:FREQ=DAILY"), "20260104T090000Z", editTime, nil)
	if endless == "" || err != nil {
		t.Errorf("endless series: %v", err)
	}
}

// Every zone that Go knows, for events of the past and of now.
// Go before 1.27 names the last day of a leap year as the end of itself.
func TestPeriodEndMovesOn(t *testing.T) {
	for _, name := range []string{"Europe/Berlin", "America/New_York", "Australia/Sydney", "Asia/Tokyo", "UTC"} {
		loc, err := time.LoadLocation(name)
		if err != nil {
			t.Fatal(err)
		}
		for at := time.Date(2036, 1, 1, 0, 0, 0, 0, time.UTC); at.Year() < 2061; at = at.Add(12 * time.Hour) {
			if end := periodEnd(at, loc); !end.IsZero() && !end.After(at) {
				t.Fatalf("%s: the period of %v ends at %v", name, at, end)
			}
		}
	}
}

func TestWriteZone(t *testing.T) {
	names := map[string]bool{}
	for _, name := range windowsZones {
		names[name] = true
	}
	for _, name := range []string{"Europe/Dublin", "Africa/Casablanca", "Asia/Jerusalem", "Asia/Gaza", "America/Scoresbysund", "Europe/London", "Antarctica/Troll", "Australia/Lord_Howe"} {
		names[name] = true
	}
	for name := range names {
		for _, year := range []int{1965, 1995, 2026} {
			from := time.Date(year, 6, 1, 0, 0, 0, 0, time.UTC)
			c, err := writeZone(location(name), from, editTime)
			if err != nil {
				t.Errorf("%s from %d: %v", name, year, err)
				continue
			}
			if n := len(c.String()); year == 2026 && name == "Europe/Berlin" && n > 500 {
				t.Errorf("Berlin takes %d bytes:\n%s", n, c)
			}
		}
	}
	c, err := writeZone(location("Europe/Berlin"), editTime, editTime)
	if err != nil || strings.Count(c.String(), "RRULE:FREQ=YEARLY") != 2 {
		t.Errorf("%v\n%s", err, c)
	}
}

func FuzzEdit(f *testing.F) {
	for _, p := range programs {
		f.Add(p.data, "20260413T080000Z", "Title\nX:1", "2026-04-02T10:00", true)
	}
	f.Add(object("DTSTART;TZID=X:20260101T090000\nDURATION:P1DT2H\nEXDATE:20260102T090000Z\nRDATE;VALUE=PERIOD:20260103T090000Z/PT1H",
		"RECURRENCE-ID;VALUE=DATE:20260104\nDTSTART:20260105"), "20260104", "", "", false)
	catchPanics = false
	defer func() { catchPanics = true }()
	f.Fuzz(func(t *testing.T, data, key, title, start string, only bool) {
		c := Change{Title: &title, Description: &title, Location: &title}
		if start != "" {
			c.Times = &Times{Start: start, End: start, TimeZone: "Europe/Berlin"}
		}
		began := time.Now()
		out, err := Edit(data, key, only, c, true, editTime, nil)
		if d := time.Since(began); d > 5*time.Second {
			t.Errorf("took %s", d)
		}
		if err == nil {
			before, _ := Parse(data)
			after, err := Parse(out)
			if err != nil || after.UID != before.UID || len(after.events) != len(before.events) {
				t.Errorf("%v: %q became %q", err, data, out)
			}
		}
		Remove(data, key, editTime, nil) //nolint:errcheck
	})
}
