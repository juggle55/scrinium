package ics

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/invalid"
)

func aTask(lines ...string) string {
	return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:x\r\nBEGIN:VTODO\r\nUID:t\r\nDTSTAMP:20260101T000000Z\r\n" + strings.Join(lines, "\r\n") + "\r\nEND:VTODO\r\nEND:VCALENDAR\r\n"
}

// more puts another VTODO of the same series behind the first one.
func more(data string, lines ...string) string {
	return strings.Replace(data, "END:VCALENDAR", "BEGIN:VTODO\r\nUID:t\r\nDTSTAMP:20260101T000000Z\r\n"+strings.Join(lines, "\r\n")+"\r\nEND:VTODO\r\nEND:VCALENDAR", 1)
}

func inBerlin(t *testing.T) *time.Location {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// say is what a task is, in short.
func say(t *testing.T, data string) string {
	t.Helper()
	x, err := ParseTask(data)
	if err != nil || x == nil {
		t.Fatalf("%v\n%s", err, data)
	}
	now := x.Now(inBerlin(t))
	out := now.Title
	if !now.Due.IsZero() {
		format := "2006-01-02 15:04"
		if now.AllDay {
			format = "2006-01-02"
		}
		out += " " + now.Due.In(inBerlin(t)).Format(format)
	}
	if now.Repeats {
		out += " again"
	}
	if now.Done {
		out += " done " + now.DoneAt.Format("2006-01-02")
	}
	if now.Priority != "" {
		out += " " + string(now.Priority)
	}
	if now.Parent != "" {
		out += " of " + now.Parent
	}
	return out
}

func TestReadingTasks(t *testing.T) {
	weekly := aTask("SUMMARY:Bins", "DTSTART;VALUE=DATE:20260105", "DUE;VALUE=DATE:20260105", "RRULE:FREQ=WEEKLY")
	for name, tt := range map[string][2]string{
		"no date":                 {aTask("SUMMARY:Milk"), "Milk"},
		"a day":                   {aTask("SUMMARY:Milk", "DUE;VALUE=DATE:20260110", "PRIORITY:1"), "Milk 2026-01-10 high"},
		"a time in a zone":        {aTask("SUMMARY:Call", "DUE;TZID=America/New_York:20260110T100000", "PRIORITY:5"), "Call 2026-01-10 16:00 medium"},
		"a time anywhere":         {aTask("SUMMARY:Call", "DUE:20260110T100000", "PRIORITY:9"), "Call 2026-01-10 10:00 low"},
		"a duration":              {aTask("SUMMARY:Work", "DTSTART:20260110T080000Z", "DURATION:PT2H"), "Work 2026-01-10 11:00"},
		"only a start":            {aTask("SUMMARY:Work", "DTSTART:20260110T080000Z"), "Work"},
		"done":                    {aTask("SUMMARY:Milk", "STATUS:COMPLETED", "COMPLETED:20260108T100000Z"), "Milk done 2026-01-08"},
		"done without a status":   {aTask("SUMMARY:Milk", "COMPLETED:20260108T100000Z"), "Milk done 2026-01-08"},
		"all of it":               {aTask("SUMMARY:Milk", "PERCENT-COMPLETE:100", "LAST-MODIFIED:20260107T100000Z"), "Milk done 2026-01-07"},
		"in process at 100":       {aTask("SUMMARY:Milk", "PERCENT-COMPLETE:100", "STATUS:IN-PROCESS"), "Milk"},
		"cancelled":               {aTask("SUMMARY:Milk", "STATUS:CANCELLED"), "Milk done 0001-01-01"},
		"below another":           {aTask("SUMMARY:Milk", "RELATED-TO;RELTYPE=SIBLING:s", "RELATED-TO:p"), "Milk of p"},
		"with a parent":           {aTask("SUMMARY:Milk", "RELATED-TO;RELTYPE=PARENT:p"), "Milk of p"},
		"with a child":            {aTask("SUMMARY:Milk", "RELATED-TO;RELTYPE=CHILD:c"), "Milk"},
		"a rule without a date":   {aTask("SUMMARY:Milk", "RRULE:FREQ=DAILY"), "Milk"},
		"every week":              {weekly, "Bins 2026-01-05 again"},
		"every week, only due":    {aTask("SUMMARY:Bins", "DUE;VALUE=DATE:20260105", "RRULE:FREQ=WEEKLY"), "Bins 2026-01-05 again"},
		"an exception":            {aTask("SUMMARY:Bins", "DUE;VALUE=DATE:20260105", "RRULE:FREQ=WEEKLY", "EXDATE;VALUE=DATE:20260105"), "Bins 2026-01-12 again"},
		"dates that were added":   {aTask("SUMMARY:Bins", "DUE;VALUE=DATE:20260105", "RDATE;VALUE=DATE:20260301,20260201", "EXDATE;VALUE=DATE:20260105", "RRULE:FREQ=MONTHLY"), "Bins 2026-02-01 again"},
		"as jtx Board stores it":  {more(weekly, "RECURRENCE-ID;VALUE=DATE:20260105", "SUMMARY:Bins", "DUE;VALUE=DATE:20260105", "STATUS:COMPLETED"), "Bins 2026-01-12 again"},
		"the second is done":      {more(weekly, "RECURRENCE-ID;VALUE=DATE:20260112", "SUMMARY:Bins", "STATUS:COMPLETED"), "Bins 2026-01-05 again"},
		"one is another day":      {more(weekly, "RECURRENCE-ID;VALUE=DATE:20260105", "SUMMARY:Bins and glass", "DTSTART;VALUE=DATE:20260106", "DUE;VALUE=DATE:20260106"), "Bins and glass 2026-01-06 again"},
		"as Thunderbird stores":   {aTask("SUMMARY:Bins", "DUE;VALUE=DATE:20260105", "RRULE:FREQ=WEEKLY", "STATUS:COMPLETED", "COMPLETED:20260105T100000Z"), "Bins 2026-01-05 done 2026-01-05"},
		"the last one is done":    {more(aTask("SUMMARY:Bins", "DUE;VALUE=DATE:20260105", "RRULE:FREQ=WEEKLY;COUNT=1"), "RECURRENCE-ID;VALUE=DATE:20260105", "SUMMARY:Bins", "STATUS:COMPLETED", "COMPLETED:20260106T100000Z"), "Bins 2026-01-05 done 2026-01-06"},
		"only an occurrence":      {aTask("RECURRENCE-ID;VALUE=DATE:20260105", "SUMMARY:Bins", "DUE;VALUE=DATE:20260105"), "Bins 2026-01-05 again"},
		"a due date and a start":  {aTask("SUMMARY:Tax", "DTSTART;VALUE=DATE:20260101", "DUE;VALUE=DATE:20260531", "RRULE:FREQ=YEARLY"), "Tax 2026-05-31 again"},
		"something of its author": {aTask(`SUMMARY:A\, b\nc`), "A, b c"},
	} {
		if got := say(t, tt[0]); got != tt[1] {
			t.Errorf("%s: %q, want %q", name, got, tt[1])
		}
	}
	for name, data := range map[string]string{"an event": object("DTSTART:20260101T000000Z", "SUMMARY:VTODO"), "nothing": "", "a journal": strings.ReplaceAll(aTask("SUMMARY:x"), "VTODO", "VJOURNAL")} {
		if x, err := ParseTask(data); x != nil || err != nil && data != "" && name != "an event" {
			t.Errorf("%s: %+v %v", name, x, err)
		}
	}
	if _, err := ParseTask(aTask("DUE:tomorrow")); err == nil {
		t.Error("an invalid date is read")
	}
}

func text(s string) *string { return &s }
func yes(b bool) *bool      { return &b }

var saturday = time.Date(2026, 1, 10, 13, 0, 0, 0, time.UTC)

func editTask(t *testing.T, data string, c TaskChange) string {
	t.Helper()
	out, err := EditTask(data, c, saturday, inBerlin(t))
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	return out
}

func TestDoingTasks(t *testing.T) {
	done, open := TaskChange{Done: yes(true)}, TaskChange{Done: yes(false)}
	once := editTask(t, aTask("SUMMARY:Milk", "PERCENT-COMPLETE:30", "X-OTHER:kept"), done)
	if got := say(t, once); got != "Milk done 2026-01-10" || !strings.Contains(once, "X-OTHER:kept\r\n") || !strings.Contains(once, "PERCENT-COMPLETE:100\r\n") || !strings.Contains(once, "STATUS:COMPLETED\r\n") {
		t.Errorf("%s\n%s", got, once)
	}
	if again := editTask(t, once, open); say(t, again) != "Milk" || strings.Contains(again, "COMPLETE") {
		t.Errorf("open again:\n%s", again)
	}

	// Today is Saturday, the 10th of January.
	for name, tt := range map[string]struct{ lines, want string }{
		"the next week":           {"DTSTART;VALUE=DATE:20260110|DUE;VALUE=DATE:20260110|RRULE:FREQ=WEEKLY", "2026-01-17 again"},
		"only due":                {"DUE;VALUE=DATE:20260110|RRULE:FREQ=WEEKLY", "2026-01-17 again"},
		"earlier than it had to":  {"DUE;VALUE=DATE:20260112|RRULE:FREQ=WEEKLY", "2026-01-19 again"},
		"days that have gone by":  {"DUE;VALUE=DATE:20251220|RRULE:FREQ=DAILY", "2026-01-10 again"},
		"yesterday's":             {"DUE;VALUE=DATE:20260109|RRULE:FREQ=DAILY", "2026-01-10 again"},
		"a time that has gone by": {"DUE;TZID=Europe/Berlin:20260109T090000|RRULE:FREQ=DAILY", "2026-01-10 09:00 again"},
		"over the clocks":         {"DUE;TZID=Europe/Berlin:20260328T090000|RRULE:FREQ=DAILY", "2026-03-29 09:00 again"},
		"every second week":       {"DUE;VALUE=DATE:20260105|RRULE:FREQ=WEEKLY;INTERVAL=2", "2026-01-19 again"},
		"two days of a week":      {"DUE;VALUE=DATE:20260108|RRULE:FREQ=WEEKLY;BYDAY=MO,TH", "2026-01-12 again"},
		"the last of a month":     {"DUE;VALUE=DATE:20260131|RRULE:FREQ=MONTHLY;BYMONTHDAY=-1", "2026-02-28 again"},
		"put off by a day":        {"DUE;VALUE=DATE:20260113|RRULE:FREQ=WEEKLY;BYDAY=MO", "2026-01-19 again"},
		"the last but one":        {"DUE;VALUE=DATE:20260110|RRULE:FREQ=WEEKLY;COUNT=2", "2026-01-17 again"},
		"the last by number":      {"DUE;VALUE=DATE:20260110|RRULE:FREQ=WEEKLY;COUNT=1", "2026-01-10 done 2026-01-10"},
		"the last by date":        {"DUE;VALUE=DATE:20260110|RRULE:FREQ=WEEKLY;UNTIL=20260115", "2026-01-10 done 2026-01-10"},
		"a longer time to do it":  {"DTSTART;VALUE=DATE:20260101|DUE;VALUE=DATE:20260131|RRULE:FREQ=MONTHLY", "2026-03-03 again"},
		"not one that was left":   {"DUE;VALUE=DATE:20260110|RRULE:FREQ=WEEKLY|EXDATE;VALUE=DATE:20260117", "2026-01-24 again"},
	} {
		out := editTask(t, aTask(append([]string{"SUMMARY:x"}, strings.Split(tt.lines, "|")...)...), done)
		if got := strings.TrimPrefix(say(t, out), "x "); got != tt.want {
			t.Errorf("%s: %s, want %s\n%s", name, got, tt.want, out)
		}
	}

	// COUNT goes down by those that are over, also by those that were skipped.
	out := editTask(t, aTask("SUMMARY:x", "DUE;VALUE=DATE:20260108", "RRULE:FREQ=DAILY;COUNT=5"), done)
	if !strings.Contains(out, "RRULE:FREQ=DAILY;COUNT=3\r\n") || say(t, out) != "x 2026-01-10 again" {
		t.Errorf("a number of times:\n%s", out)
	}
	for range 2 {
		out = editTask(t, out, done)
	}
	if out = editTask(t, out, done); say(t, out) != "x 2026-01-12 done 2026-01-10" {
		t.Errorf("the end: %s", say(t, out))
	}
	// A reminder at a time of its own goes along, and nobody has seen the next one.
	out = editTask(t, aTask("SUMMARY:x", "DUE:20260110T090000Z", "RRULE:FREQ=DAILY", "BEGIN:VALARM", "ACTION:DISPLAY", "TRIGGER;VALUE=DATE-TIME:20260110T080000Z", "ACKNOWLEDGED:20260110T080100Z", "END:VALARM"), done)
	if !strings.Contains(out, "TRIGGER;VALUE=DATE-TIME:20260111T080000Z\r\n") || strings.Contains(out, "ACKNOWLEDGED") {
		t.Errorf("the reminder stays:\n%s", out)
	}

	// Series as other programs store them.
	weekly := aTask("SUMMARY:Bins", "DTSTART;VALUE=DATE:20260105", "DUE;VALUE=DATE:20260105", "RRULE:FREQ=WEEKLY")
	jtx := more(weekly, "RECURRENCE-ID;VALUE=DATE:20260105", "SUMMARY:Bins", "DUE;VALUE=DATE:20260105", "STATUS:COMPLETED")
	if got := say(t, editTask(t, jtx, done)); got != "Bins 2026-01-19 again" {
		t.Errorf("a series with one that is done: %s", got)
	}
	moved := more(weekly, "RECURRENCE-ID;VALUE=DATE:20260105", "SUMMARY:Glass", "DTSTART;VALUE=DATE:20260110", "DUE;VALUE=DATE:20260110")
	if got := say(t, editTask(t, moved, done)); got != "Bins 2026-01-12 again" {
		t.Errorf("one that was moved: %s", got)
	}
	thunderbird := aTask("SUMMARY:Bins", "DUE;VALUE=DATE:20260105", "RRULE:FREQ=WEEKLY", "STATUS:COMPLETED")
	if got := say(t, editTask(t, thunderbird, open)); got != "Bins 2026-01-05 again" {
		t.Errorf("a series that was done as a whole: %s", got)
	}
}

func TestChangingTasks(t *testing.T) {
	plain := aTask("SUMMARY:Milk", "X-OTHER:kept")
	high, none, wrong := High, NoPriority, Priority("x")
	minutes := int64(900)
	daily := &Repeat{Unit: EveryDay, Interval: 1}
	day := &TaskDue{At: "2026-01-12", AllDay: true}
	at := &TaskDue{At: "2026-01-12T18:00", TimeZone: "Europe/Berlin"}

	for name, tt := range map[string]struct {
		data     string
		change   TaskChange
		say      string
		has, not string
	}{
		"title":               {plain, TaskChange{Title: text(" Two\nlines ")}, "Two lines", "X-OTHER:kept", ""},
		"notes":               {plain, TaskChange{Notes: text("a\nb; c")}, "Milk", `DESCRIPTION:a\nb\; c`, ""},
		"no notes":            {aTask("SUMMARY:Milk", "DESCRIPTION:x", "X-ALT-DESC:y"), TaskChange{Notes: text("")}, "Milk", "", "DESC"},
		"priority":            {plain, TaskChange{Priority: &high}, "Milk high", "PRIORITY:1", ""},
		"the same priority":   {aTask("SUMMARY:Milk", "PRIORITY:3"), TaskChange{Priority: &high}, "Milk high", "PRIORITY:3", ""},
		"no priority":         {aTask("SUMMARY:Milk", "PRIORITY:3"), TaskChange{Priority: &none}, "Milk", "", "PRIORITY"},
		"a day":               {plain, TaskChange{Due: day}, "Milk 2026-01-12", "DUE;VALUE=DATE:20260112", "DTSTART"},
		"a time":              {plain, TaskChange{Due: at}, "Milk 2026-01-12 18:00", "BEGIN:VTIMEZONE", ""},
		"a time instead":      {aTask("SUMMARY:Milk", "DTSTART;VALUE=DATE:20260105", "DUE;VALUE=DATE:20260106"), TaskChange{Due: at}, "Milk 2026-01-12 18:00", "DTSTART;TZID=Europe/Berlin:20260112T180000", ""},
		"the start goes, too": {aTask("SUMMARY:Milk", "DTSTART;VALUE=DATE:20260105", "DUE;VALUE=DATE:20260108"), TaskChange{Due: day}, "Milk 2026-01-12", "DTSTART;VALUE=DATE:20260109", ""},
		"no date":             {aTask("SUMMARY:Milk", "DTSTART;VALUE=DATE:20260105", "DUE;VALUE=DATE:20260105", "BEGIN:VALARM", "ACTION:DISPLAY", "TRIGGER:-PT1H", "END:VALARM"), TaskChange{Due: &TaskDue{}}, "Milk", "", "DTSTART"},
		"repeated":            {plain, TaskChange{Due: day, Repeat: daily}, "Milk 2026-01-12 again", "DTSTART;VALUE=DATE:20260112", ""},
		"repeated from a day that fits": {plain, TaskChange{Due: day, Repeat: &Repeat{Unit: EveryWeek, Interval: 1, Weekdays: []int{2}}},
			"Milk 2026-01-14 again", "RRULE:FREQ=WEEKLY;BYDAY=WE", ""},
		"not repeated any more": {aTask("SUMMARY:Milk", "DTSTART;VALUE=DATE:20260105", "DUE;VALUE=DATE:20260105", "RRULE:FREQ=DAILY"), TaskChange{Repeat: &Repeat{}}, "Milk 2026-01-05", "", "DTSTART"},
		"put off":               {aTask("SUMMARY:Milk", "DUE;VALUE=DATE:20260105", "RRULE:FREQ=WEEKLY;BYDAY=MO"), TaskChange{Due: day}, "Milk 2026-01-12 again", "RRULE:FREQ=WEEKLY;BYDAY=MO", ""},
		"reminder":              {aTask("SUMMARY:Milk", "DUE:20260105T100000Z"), TaskChange{Reminder: &ReminderChange{&minutes}}, "Milk 2026-01-05 11:00", "TRIGGER;RELATED=END:-PT15M", ""},
		"an address":            {plain, TaskChange{URL: text("https://x.test/message/a%40b")}, "Milk", "URL:https://x.test/message/a%40b", ""},
		"no address":            {aTask("SUMMARY:Milk", "URL:https://x.test/"), TaskChange{URL: text("")}, "Milk", "", "URL"},
		"below another":         {plain, TaskChange{Parent: text("p,q")}, "Milk of p,q", `RELATED-TO:p\,q`, ""},
		"below no other":        {aTask("SUMMARY:Milk", "RELATED-TO:p", "RELATED-TO;RELTYPE=SIBLING:s"), TaskChange{Parent: text("")}, "Milk", "RELTYPE=SIBLING", "RELATED-TO:p"},
	} {
		out := editTask(t, tt.data, tt.change)
		if got := say(t, out); got != tt.say || !strings.Contains(out, tt.has) || tt.not != "" && strings.Contains(out, tt.not) {
			t.Errorf("%s: %s, want %s\n%s", name, got, tt.say, out)
		}
		if !strings.Contains(out, "LAST-MODIFIED:20260110T130000Z") {
			t.Errorf("%s: it does not say when\n%s", name, out)
		}
		if again := editTask(t, out, tt.change); say(t, again) != tt.say {
			t.Errorf("%s: twice is something else: %s", name, say(t, again))
		}
	}
	// A later date of a series whose first ones another program has stored as done.
	jtx := more(aTask("SUMMARY:Bins", "DTSTART;VALUE=DATE:20260105", "DUE;VALUE=DATE:20260105", "RRULE:FREQ=WEEKLY;COUNT=4"),
		"RECURRENCE-ID;VALUE=DATE:20260105", "SUMMARY:Bins", "DUE;VALUE=DATE:20260105", "STATUS:COMPLETED")
	if out := editTask(t, jtx, TaskChange{Title: text("Paper"), Due: &TaskDue{At: "2026-01-13", AllDay: true}}); say(t, out) != "Paper 2026-01-13 again" || !strings.Contains(out, "COUNT=3") {
		t.Errorf("a later date:\n%s", out)
	}

	for name, tt := range map[string]struct {
		data   string
		change TaskChange
	}{
		"no title": {plain, TaskChange{Title: text(" ")}}, "a long title": {plain, TaskChange{Title: text(strings.Repeat("x", 1001))}},
		"a wrong day": {plain, TaskChange{Due: &TaskDue{At: "2026-02-30", AllDay: true}}}, "a wrong zone": {plain, TaskChange{Due: &TaskDue{At: "2026-01-12T10:00", TimeZone: "Mars/Base"}}},
		"a rule without a date": {plain, TaskChange{Repeat: daily}}, "a reminder without a date": {plain, TaskChange{Reminder: &ReminderChange{&minutes}}},
		"no date for a rule": {aTask("SUMMARY:x", "DUE:20260105T100000Z", "RRULE:FREQ=DAILY"), TaskChange{Due: &TaskDue{}}}, "a priority": {plain, TaskChange{Priority: &wrong}}, "a script as an address": {plain, TaskChange{URL: text("javascript:alert(1)")}},
	} {
		_, err := EditTask(tt.data, tt.change, saturday, time.UTC)
		var said *invalid.Error
		if !errors.As(err, &said) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := EditTask(object("DTSTART:20260101T000000Z"), TaskChange{Done: yes(true)}, saturday, time.UTC); !errors.Is(err, ErrNotEditable) {
		t.Errorf("an event: %v", err)
	}

	created, err := CreateTask("new", TaskChange{Title: text("Bins"), Due: at, Repeat: daily, Parent: text("p"), Reminder: &ReminderChange{&minutes}, Priority: &high}, saturday)
	if err != nil || say(t, created) != "Bins 2026-01-12 18:00 again high of p" {
		t.Errorf("%v %s\n%s", err, say(t, created), created)
	}
	if _, err := CreateTask("new", TaskChange{}, saturday); err == nil {
		t.Error("a task without a title")
	}
}

func TestTaskReminders(t *testing.T) {
	alarm := func(trigger string) []string {
		return []string{"BEGIN:VALARM", "ACTION:DISPLAY", trigger, "END:VALARM"}
	}
	for name, tt := range map[string]struct {
		lines []string
		want  string
	}{
		"before the due date": {append([]string{"DUE:20260110T100000Z"}, alarm("TRIGGER;RELATED=END:-PT15M")...), "09:45"},
		"as others write it":  {append([]string{"DUE:20260110T100000Z"}, alarm("TRIGGER:-PT15M")...), "09:45"},
		"before the start":    {append([]string{"DTSTART:20260110T080000Z", "DUE:20260110T100000Z"}, alarm("TRIGGER:-PT15M")...), "07:45"},
		"on the day":          {append([]string{"DUE;VALUE=DATE:20260110"}, alarm("TRIGGER;RELATED=END:PT9H")...), "08:00"}, // in Berlin
		"at a time":           {alarm("TRIGGER;VALUE=DATE-TIME:20260110T120000Z"), "12:00"},
		"before nothing":      {alarm("TRIGGER:-PT15M"), ""},
		"done":                {append([]string{"DUE:20260110T100000Z", "STATUS:COMPLETED"}, alarm("TRIGGER:-PT15M")...), ""},
		"seen elsewhere":      {append([]string{"DUE:20260110T100000Z"}, alarm("TRIGGER:-PT15M\r\nACKNOWLEDGED:20260110T094500Z")...), ""},
		"only the next one":   {append([]string{"DUE:20260110T100000Z", "RRULE:FREQ=HOURLY"}, alarm("TRIGGER:-PT15M")...), "09:45"},
	} {
		x, err := ParseTask(aTask(tt.lines...))
		if err != nil {
			t.Fatal(name, err)
		}
		day := time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)
		got := ""
		for _, r := range x.Reminders(day, day.AddDate(0, 0, 1), inBerlin(t)) {
			got += r.At.UTC().Format("15:04")
		}
		if got != tt.want {
			t.Errorf("%s: %q, want %q", name, got, tt.want)
		}
	}
	x, _ := ParseTask(aTask(append([]string{"DTSTART:20260110T080000Z", "DUE:20260110T100000Z", "RRULE:FREQ=DAILY", "URL:https://x.test/a", "DESCRIPTION:n"}, alarm("TRIGGER:-PT15M")...)...))
	d := x.Details(x.Now(time.UTC))
	if len(d.Reminders) != 1 || d.Reminders[0].SecondsBefore != 2*3600+900 || d.URL != "https://x.test/a" || d.Notes != "n" || d.Recurrence != "FREQ=DAILY" || d.When != (TaskDue{"2026-01-10T10:00", false, "UTC"}) {
		t.Errorf("%+v", d)
	}
}

// Whatever other programs write: nothing crashes, and what was changed can be read.
func FuzzTask(f *testing.F) {
	f.Add(aTask("SUMMARY:x", "DUE;VALUE=DATE:20260105", "RRULE:FREQ=WEEKLY;COUNT=3"))
	f.Add(more(aTask("DTSTART:20260105T100000Z", "DURATION:PT1H", "RRULE:FREQ=MONTHLY;BYDAY=-1FR"), "RECURRENCE-ID:20260130T100000Z", "STATUS:COMPLETED"))
	f.Add(aTask("DUE;TZID=X:20260105T100000", "RDATE:20260106T100000", "EXDATE:20260105T100000"))
	f.Add(aTask("DTSTART:20260105T100000Z", "RRULE:FREQ=MONTHLY;BYDAY=10FR"))
	f.Add(aTask("DTSTART:20261205T100000Z", "RRULE:FREQ=YEARLY;BYMONTH=12;BYDAY=-9FR,1MO"))
	f.Add(aTask("DTSTART:00000101T000000Z", "RRULE:FREQ=MONTHLY;BYDAY=00FR"))
	f.Add(aTask("RRULE:FREQ=YEARLY;BYMONTH=1;BYDAY=-7MO"))
	catchPanics = false
	defer func() { catchPanics = true }()
	f.Fuzz(func(t *testing.T, data string) {
		x, err := ParseTask(data)
		if err != nil || x == nil {
			return
		}
		now := x.Now(time.UTC)
		x.Details(now)
		x.Reminders(time.Time{}, time.Now(), time.UTC)
		for _, c := range []TaskChange{{Done: yes(true)}, {Done: yes(false)}, {Title: text("t"), Due: &TaskDue{At: "2026-01-12", AllDay: true}}} {
			if out, err := EditTask(data, c, saturday, time.UTC); err == nil {
				if y, err := ParseTask(out); err != nil || y == nil {
					t.Errorf("cannot be read again: %v\n%s", err, out)
				}
			}
		}
	})
}
