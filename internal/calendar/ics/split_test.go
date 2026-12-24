package ics

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"time"
)

var splitNow = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

func splitText(lines string, more ...string) string {
	return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:x\r\n" + strings.ReplaceAll("BEGIN:VEVENT\nUID:old\nDTSTAMP:20260101T000000Z\nSUMMARY:Sport\nX-OTHER:kept\n"+lines+"END:VEVENT\n"+strings.Join(more, ""), "\n", "\r\n") + "END:VCALENDAR\r\n"
}

// starts lists when an object takes place, at most n times.
func starts(t *testing.T, text string, n int) string {
	t.Helper()
	if text == "" {
		return ""
	}
	obj, err := Parse(text)
	if err != nil {
		t.Fatal(err, text)
	}
	list := obj.Expand(time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2032, 1, 1, 0, 0, 0, 0, time.UTC), time.UTC, NewBudget())
	slices.SortFunc(list, func(a, b Occurrence) int { return a.Start.Compare(b.Start) })
	var out []string
	for i, o := range list {
		if i == n {
			out = append(out, "…")
			break
		}
		out = append(out, o.Start.Format("060102T15"))
	}
	return strings.Join(out, " ")
}

func rruleOf(text string) string {
	_, text, _ = strings.Cut(text, "BEGIN:VEVENT") // not that of a time zone
	for line := range strings.Lines(text) {
		if rule, ok := strings.CutPrefix(line, "RRULE:"); ok {
			return strings.TrimSpace(rule)
		}
	}
	return ""
}

func TestSplit(t *testing.T) {
	const berlin = "DTSTART;TZID=Europe/Berlin:20260325T100000\nDTEND;TZID=Europe/Berlin:20260325T110000\n"
	for _, tt := range []struct{ name, data, key, before, after, rule1, rule2 string }{
		{"endless, over the change to summer time", splitText(berlin + "RRULE:FREQ=DAILY\n"), "20260330T080000Z",
			"260325T09 260326T09 260327T09 260328T09 260329T08", "260330T08 260331T08 260401T08 …", "FREQ=DAILY;UNTIL=20260329T080000Z", "FREQ=DAILY"},
		{"count", splitText("DTSTART:20260302T090000Z\nRRULE:FREQ=WEEKLY;COUNT=5;BYDAY=MO\n"), "20260316T090000Z",
			"260302T09 260309T09", "260316T09 260323T09 260330T09", "FREQ=WEEKLY;BYDAY=MO;UNTIL=20260309T090000Z", "FREQ=WEEKLY;BYDAY=MO;COUNT=3"},
		{"the last of a count", splitText("DTSTART:20260302T090000Z\nRRULE:FREQ=DAILY;COUNT=2\n"), "20260303T090000Z",
			"260302T09", "260303T09", "FREQ=DAILY;UNTIL=20260302T090000Z", "FREQ=DAILY;COUNT=1"},
		{"until, every other week on two days", splitText("DTSTART:20260302T090000Z\nRRULE:FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TH;UNTIL=20260403T000000Z\n"), "20260305T090000Z",
			"260302T09", "260305T09 260316T09 260319T09 …", "FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TH;UNTIL=20260302T090000Z", "FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,TH;UNTIL=20260403T000000Z"},
		{"whole days", splitText("DTSTART;VALUE=DATE:20260131\nRRULE:FREQ=MONTHLY\n"), "20260531", "260131T00 260331T00", "260531T00 260731T00 260831T00 …", "FREQ=MONTHLY;UNTIL=20260331", "FREQ=MONTHLY"},
		{"local time", splitText("DTSTART:20260302T090000\nRRULE:FREQ=YEARLY\n"), "20270302T090000", "260302T09", "270302T09 280302T09 290302T09 …", "FREQ=YEARLY;UNTIL=20260302T090000", "FREQ=YEARLY"},
		{"exceptions and added dates", splitText("DTSTART:20260302T090000Z\nRRULE:FREQ=DAILY;COUNT=8\nEXDATE:20260303T090000Z,20260307T090000Z\nRDATE:20260304T150000Z\nRDATE:20260401T090000Z\n"), "20260306T090000Z",
			"260302T09 260304T09 260304T15 260305T09", "260306T09 260308T09 260309T09 …", "FREQ=DAILY;UNTIL=20260305T090000Z", "FREQ=DAILY;COUNT=4"},
		{"the first of three was deleted", splitText("DTSTART:20260302T090000Z\nRRULE:FREQ=DAILY;COUNT=3\nEXDATE:20260302T090000Z\n"), "20260303T090000Z", "", "260303T09 260304T09", "", "FREQ=DAILY;COUNT=2"},
		{"changed ones on both sides", splitText("DTSTART:20260302T090000Z\nRRULE:FREQ=DAILY;COUNT=6\n",
			"BEGIN:VEVENT\nUID:old\nRECURRENCE-ID:20260303T090000Z\nDTSTAMP:20260101T000000Z\nDTSTART:20260320T090000Z\nEND:VEVENT\n",  // moved behind the place
			"BEGIN:VEVENT\nUID:old\nRECURRENCE-ID:20260305T090000Z\nDTSTAMP:20260101T000000Z\nDTSTART:20260301T090000Z\nEND:VEVENT\n"), // and in front of it
			"20260304T090000Z", "260302T09 260320T09", "260301T09 260304T09 260306T09 …", "FREQ=DAILY;UNTIL=20260303T090000Z", "FREQ=DAILY;COUNT=4"},
		{"at one that was moved", splitText("DTSTART:20260302T090000Z\nRRULE:FREQ=DAILY;COUNT=3\n", "BEGIN:VEVENT\nUID:old\nRECURRENCE-ID:20260303T090000Z\nDTSTAMP:20260101T000000Z\nDTSTART:20260303T150000Z\nEND:VEVENT\n"),
			"20260303T090000Z", "260302T09", "260303T15 260304T09", "FREQ=DAILY;UNTIL=20260302T090000Z", "FREQ=DAILY;COUNT=2"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			before, after, err := Split(tt.data, tt.key, "new", splitNow, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got := starts(t, before, 20); got != tt.before {
				t.Errorf("before: %s, want %s", got, tt.before)
			}
			if got := starts(t, after, 3); got != tt.after && got != strings.TrimSuffix(tt.after, " …") {
				t.Errorf("after: %s, want %s", got, tt.after)
			}
			if rruleOf(before) != tt.rule1 && before != "" || rruleOf(after) != tt.rule2 {
				t.Errorf("rules %q and %q", rruleOf(before), rruleOf(after))
			}
			if strings.Contains(after, "UID:old") || strings.Contains(before, "UID:new") || !strings.Contains(after, "X-OTHER:kept") {
				t.Errorf("texts:\n%s\n%s", before, after)
			}
		})
	}
}

func TestNotSplittable(t *testing.T) {
	daily := "DTSTART:20260302T090000Z\nRRULE:FREQ=DAILY\n"
	for name, tt := range map[string][2]string{
		"the first one":          {splitText(daily), "20260302T090000Z"},
		"no such occurrence":     {splitText(daily), "20260302T100000Z"},
		"a single event":         {splitText("DTSTART:20260302T090000Z\n"), "20260302T090000Z"},
		"a rule we do not know":  {splitText("DTSTART:20260302T090000Z\nRRULE:FREQ=SECONDLY\nRDATE:20260309T090000Z\n"), "20260309T090000Z"},
		"added by hand":          {splitText("DTSTART:20260302T090000Z\nRRULE:FREQ=WEEKLY;INTERVAL=2\nRDATE:20260311T150000Z\n"), "20260311T150000Z"},
		"exceptions with a rule": {splitText(daily + "EXRULE:FREQ=WEEKLY\n"), "20260303T090000Z"},
	} {
		if before, after, err := Split(tt[0], tt[1], "new", splitNow, nil); err == nil {
			t.Errorf("%s: %s | %s", name, starts(t, before, 5), starts(t, after, 5))
		}
	}
	for key, want := range map[string]bool{"20260302T090000Z": false, "20260303T090000Z": true, "20260304T090000Z": false, "20260309T090000Z": false} {
		obj, err := Parse(splitText("DTSTART:20260302T090000Z\nRRULE:FREQ=DAILY;COUNT=3\n"))
		if err != nil {
			t.Fatal(err)
		}
		if got := obj.CanSplit(key); got != want {
			t.Errorf("CanSplit(%s) = %v", key, got)
		}
	}
}

// Any series, divided anywhere, takes place as before. The reference is
// calculated here once more, over the whole time.
func TestSplitRandomSeries(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	pick := func(list ...string) string { return list[r.Intn(len(list))] }
	done, refused := 0, 0
	for i := range 6000 {
		day := time.Date(2026, 1, 1+r.Intn(360), r.Intn(24), 0, 0, 0, time.UTC)
		dtstart, form, z := "DTSTART:", "20060102T150405", ""
		switch r.Intn(4) {
		case 0:
			dtstart, form = "DTSTART;VALUE=DATE:", "20060102"
		case 1:
			dtstart = "DTSTART;TZID=Europe/Berlin:"
		case 2:
			z = "Z"
		}
		rule := pick("FREQ=DAILY", "FREQ=DAILY;INTERVAL=3", "FREQ=WEEKLY", "FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,WE,SU", "FREQ=WEEKLY;INTERVAL=2;WKST=SU;BYDAY=SA,SU,TU", "FREQ=WEEKLY;BYDAY=TU,FR", "FREQ=MONTHLY",
			"FREQ=MONTHLY;BYDAY=-1FR", "FREQ=MONTHLY;INTERVAL=2;BYMONTHDAY=1,15,-1", "FREQ=MONTHLY;BYDAY=MO,TU,WE;BYSETPOS=2", "FREQ=YEARLY", "FREQ=YEARLY;BYMONTH=2,6;BYDAY=2SU")
		switch r.Intn(3) {
		case 0:
			rule += fmt.Sprint(";COUNT=", 1+r.Intn(30))
		case 1:
			rule += ";UNTIL=" + day.AddDate(0, 0, r.Intn(700)).Format(form) + z
			if dtstart == "DTSTART;TZID=Europe/Berlin:" {
				rule += "Z"
			}
		}
		lines := dtstart + day.Format(form) + z + "\nRRULE:" + rule + "\n"
		obj, err := Parse(splitText(lines))
		if err != nil {
			t.Fatal(err)
		}
		list := obj.Expand(day.AddDate(-1, 0, 0), day.AddDate(4, 0, 0), time.UTC, NewBudget())
		if len(list) < 2 {
			continue
		}
		var more string
		for range r.Intn(3) {
			key := list[r.Intn(len(list))].Key
			if r.Intn(2) == 0 {
				lines += strings.Replace(dtstart, "DTSTART", "EXDATE", 1) + wallKey(key, dtstart) + "\n"
			} else if !strings.Contains(more, key) && !strings.Contains(lines, "EXDATE") {
				more += "BEGIN:VEVENT\nUID:old\nDTSTAMP:20260101T000000Z\n" + strings.Replace(dtstart, "DTSTART", "RECURRENCE-ID", 1) + wallKey(key, dtstart) + "\n" + dtstart + day.AddDate(0, 0, r.Intn(200)).Format(form) + z + "\nEND:VEVENT\n"
			}
		}
		data := splitText(lines, more)
		if obj, err = Parse(data); err != nil {
			t.Fatal(err, data)
		}
		all := obj.Expand(day.AddDate(-1, 0, 0), day.AddDate(6, 0, 0), time.UTC, NewBudget())
		if len(all) == 0 {
			continue
		}
		key := all[r.Intn(len(all))].Key
		before, after, err := Split(data, key, "new", splitNow, nil)
		if err != nil {
			if obj.CanSplit(key) {
				refused++
				if refused < 4 {
					t.Logf("refused: %s at %s: %v", lines, key, err)
				}
			}
			continue
		}
		done++
		names := func(text string) (out []string) {
			if text == "" {
				return nil
			}
			obj, err := Parse(text)
			if err != nil {
				t.Fatal(err)
			}
			for _, o := range obj.Expand(day.AddDate(-1, 0, 0), day.AddDate(6, 0, 0), time.UTC, NewBudget()) {
				out = append(out, o.Key+" "+o.Start.Format(time.RFC3339)+" "+o.End.Format(time.RFC3339))
			}
			return out
		}
		first, second := names(before), names(after)
		want, got := names(data), append(slices.Clone(first), second...)
		slices.Sort(want)
		slices.Sort(got)
		if !slices.Equal(want, got) {
			t.Fatalf("%d: %sat %s\n%s\n%s", i, data, key, before, after)
		}
		if len(second) == 0 || slices.Min(second) < key || len(first) > 0 && slices.Max(first) >= key {
			t.Fatalf("%d: divided elsewhere than at %s\n%v\n%v", i, key, first, second)
		}
	}
	t.Logf("%d divided, %d refused", done, refused)
	if done < 3000 || refused > done/50 {
		t.Error("too many are refused")
	}
}

// wallKey writes a key in the way of DTSTART.
func wallKey(key, like string) string {
	if !strings.Contains(like, "Berlin") {
		return key
	}
	at, _ := time.Parse("20060102T150405Z", key)
	loc, _ := time.LoadLocation("Europe/Berlin")
	return at.In(loc).Format("20060102T150405")
}

func TestSplitParticipants(t *testing.T) {
	own := Own(func(addr string) bool { return addr == "me@x.test" })
	data := splitText("DTSTART:20260302T090000Z\nRRULE:FREQ=DAILY\nSEQUENCE:4\nORGANIZER:mailto:me@x.test\nATTENDEE;PARTSTAT=ACCEPTED:mailto:me@x.test\nATTENDEE;PARTSTAT=ACCEPTED;X-SCRINIUM-ANSWERED=4/x/y:mailto:bob@x.test\n")
	data, err := Sent(data, []Notice{{Addr: "bob@x.test"}}, splitNow)
	if err != nil {
		t.Fatal(err)
	}
	before, after, err := Split(data, "20260310T090000Z", "new", splitNow, own)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(before, "SEQUENCE:5") || strings.Contains(before, "NEEDS-ACTION") || !strings.Contains(after, "SEQUENCE:0") || strings.Contains(after, "NEEDS-ACTION") || strings.Contains(after, "ANSWERED") {
		t.Errorf("answers or versions:\n%s\n%s", before, after)
	}
	for _, tt := range []struct {
		before, after string
		want          NoticeKind
	}{{data, before, NoticeUpdate}, {"", after, NoticeInvite}} {
		list, err := Notices(tt.before, tt.after, splitNow)
		if err != nil || len(list) != 1 || list[0].Addr != "bob@x.test" || list[0].Kind != tt.want || list[0].Single() {
			t.Errorf("notices %+v %v, want %s", list, err, tt.want)
			continue
		}
		if method, text, err := list[0].Message(tt.before, tt.after, splitNow); err != nil || method != "REQUEST" || strings.Contains(text, "X-") {
			t.Errorf("message %s %v\n%s", method, err, text)
		}
	}
}
