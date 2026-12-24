package ics

import (
	"testing"
	"time"
)

// Leaving out the years before must not change any occurrence.
func TestRulesFromTheMiddle(t *testing.T) {
	from := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	for _, start := range []string{"20150131T093000", "20160229T230000", "20260225T080000", "20260310T080000", "20151229"} {
		for _, r := range []string{
			"FREQ=DAILY", "FREQ=DAILY;INTERVAL=3", "FREQ=DAILY;BYDAY=MO,FR", "FREQ=DAILY;INTERVAL=2;BYMONTH=3,4", "FREQ=DAILY;BYHOUR=9,17", "FREQ=DAILY;BYSETPOS=-1;BYHOUR=9,17",
			"FREQ=WEEKLY", "FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,SU", "FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,SU;WKST=SU", "FREQ=WEEKLY;INTERVAL=5;BYDAY=TU,TH,SA", "FREQ=WEEKLY;INTERVAL=3;BYDAY=WE,SU;BYSETPOS=2",
			"FREQ=HOURLY;INTERVAL=7", "FREQ=MONTHLY;BYMONTHDAY=31", "FREQ=YEARLY", "FREQ=DAILY;COUNT=4000", "FREQ=DAILY;UNTIL=20260320T000000Z",
		} {
			o, err := Parse(object("DTSTART:" + start + "\nRRULE:" + r))
			if err != nil {
				t.Fatal(err)
			}
			rule := o.events[0].rule
			var want, got []time.Time
			all, some := rule.iterator(), rule.iteratorFrom(from)
			for wall, ok := all(); ok && len(want) < 50; wall, ok = all() {
				if !wall.Before(from) {
					want = append(want, wall)
				}
			}
			for wall, ok := some(); ok && len(got) < len(want); wall, ok = some() {
				if !wall.Before(from) {
					got = append(got, wall)
				}
			}
			if len(got) != len(want) {
				t.Errorf("%s %s: %d dates, want %d", start, r, len(got), len(want))
				continue
			}
			for i := range want {
				if !got[i].Equal(want[i]) {
					t.Errorf("%s %s: number %d is %v, want %v", start, r, i, got[i], want[i])
					break
				}
			}
		}
	}
}

func TestNear(t *testing.T) {
	today := time.Date(2026, 6, 15, 0, 0, 0, 0, time.UTC)
	day := func(s string) time.Time {
		if s == "" {
			return time.Time{}
		}
		d, err := time.Parse(time.DateOnly, s)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	for _, tt := range []struct{ lines, from, to, want string }{
		{"DTSTART:20260620T080000Z", "", "", "2026-06-20"},
		{"DTSTART:20250101T080000Z", "", "", "2025-01-01"},
		{"DTSTART:20200101T080000Z\nRRULE:FREQ=YEARLY", "", "", "2027-01-01"},
		{"DTSTART:20200101T080000Z\nRRULE:FREQ=DAILY", "", "", "2026-06-15"},
		{"DTSTART:20200101T080000Z\nRRULE:FREQ=DAILY\nEXDATE:20260615T080000Z,20260616T080000Z", "", "", "2026-06-17"},
		{"DTSTART:20200101T080000Z\nRRULE:FREQ=DAILY;UNTIL=20200301T080000Z\nEXDATE:20200301T080000Z", "", "", "2020-02-29"},
		{"DTSTART:20200101T080000Z\nRRULE:FREQ=DAILY;COUNT=5", "", "", "2020-01-05"},
		{"DTSTART:20000229T080000Z\nRRULE:FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=29;UNTIL=20150101T000000Z", "", "", "2012-02-29"},
		{"DTSTART:20260101T080000Z\nRDATE:20260801T080000Z,20260701T080000Z,20260301T080000Z", "", "", "2026-07-01"},
		{"DTSTART:20260101T080000Z\nRRULE:FREQ=MONTHLY\nRDATE:20260720T080000Z", "", "", "2026-07-01"},
		{"DTSTART:20260614T080000Z\nDTEND:20260616T080000Z", "", "", "2026-06-14"},
		{"DTSTART:20200101\nRRULE:FREQ=WEEKLY", "2027-01-01", "", "2027-01-06"},
		{"DTSTART:20200101T080000Z\nRRULE:FREQ=WEEKLY", "", "2021-01-01", "2020-12-30"},
		{"DTSTART:20200101T080000Z\nRRULE:FREQ=WEEKLY", "2020-02-01", "2020-02-10", "2020-02-05"},
		{"DTSTART:20200101T080000Z\nRRULE:FREQ=YEARLY", "2020-02-01", "2020-02-10", ""},
		{"DTSTART:20260601T080000Z\nRRULE:FREQ=DAILY;COUNT=2\nEXDATE:20260601T080000Z,20260602T080000Z", "", "", ""},
	} {
		o, err := Parse(object(tt.lines))
		if err != nil {
			t.Fatal(err)
		}
		near, ok := o.Near(day(tt.from), day(tt.to), today, time.UTC, map[string]bool{"": true}, NewBudget())
		got := ""
		if ok {
			got = near.Start.Format(time.DateOnly)
		}
		if got != tt.want {
			t.Errorf("%q from %q to %q: %q, want %q", tt.lines, tt.from, tt.to, got, tt.want)
		}
	}
}
