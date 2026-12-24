package calendar

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore/storetest"
	"github.com/juggle55/scrinium/internal/search"
)

func query(t testing.TB, text string, loc *time.Location) search.Query {
	t.Helper()
	q, err := search.Parse(text, loc)
	if err != nil {
		t.Fatal(err)
	}
	return q
}

func TestSearch(t *testing.T) {
	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "A")
	sim.Set("alice", "h", "Hidden")
	sim.Set("bob", "b", "B")
	put := func(name, start, title string, extra ...string) {
		sim.Put("alice", "a", name, davtest.Event(name, start, title, extra...))
	}
	put("past", "20260601T100000Z", "Boot past")
	put("long-past", "20250601T100000Z", "Boot long past", "LOCATION:Kiel")
	put("today", "20260615T060000Z", "Boot today", "DTEND:20260615T070000Z") // over, but still today
	put("next", "20260620T100000Z", "Boot next", "DESCRIPTION:Bring Käse; and 100% x_y")
	put("later", "20260801", "Boot later", `ATTENDEE;CN="Zoë Öztürk":mailto:zoe@example.org`)
	put("over", "20260101T080000Z", "Series over", "RRULE:FREQ=DAILY;COUNT=3")
	put("endless", "20200106T080000Z", "Series endless", "RRULE:FREQ=WEEKLY", "EXDATE:20260615T080000Z")
	put("far", "20300101T080000Z", "Series far", "RRULE:FREQ=YEARLY")
	changed := davtest.Event("changed", "20260610T080000Z", "Series plain", "RRULE:FREQ=DAILY;COUNT=20", "END:VEVENT", "BEGIN:VEVENT", "UID:changed",
		"DTSTAMP:20260101T000000Z", "RECURRENCE-ID:20260612T080000Z", "DTSTART:20260625T090000Z", "SUMMARY:Special Regatta", "END:VEVENT", "BEGIN:VEVENT", "UID:changed",
		"DTSTAMP:20260101T000000Z", "RECURRENCE-ID:20260611T080000Z", "DTSTART:20260611T090000Z", "SUMMARY:Old Regatta")
	sim.Put("alice", "a", "changed", changed)
	sim.Put("alice", "h", "h", davtest.Event("h", "20260620T100000Z", "Boot hidden"))
	sim.Put("bob", "b", "b", davtest.Event("b", "20260620T100000Z", "Boot of bob"))
	b := newBench(t, sim.URL)
	b.Login(1, "alice", davtest.SimPassword)
	b.Login(2, "bob", davtest.SimPassword)
	b.Wait("both", func() bool { return b.Count(`SELECT COUNT(*) FROM events`) == 11 })
	b.Exec(`UPDATE dav_collections SET hidden = 1 WHERE name = 'Hidden'`)

	loc, _ := time.LoadLocation("Europe/Berlin")
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, loc)
	for _, tt := range []struct{ query, want string }{
		{"boot", "Boot today, Boot next, Boot later, Boot past, Boot long past"},
		{"BOOT past", "Boot past, Boot long past"}, {`"boot past"`, "Boot past"}, {"boot -past", "Boot today, Boot next, Boot later"},
		{"oot kie", "Boot long past"}, {"kase", "Boot next"}, {"Käse", "Boot next"}, {"100%", "Boot next"}, {"x_", "Boot next"}, {"x%", ""},
		{"ozturk", "Boot later"}, {"zoe@example", "Boot later"}, {"öz", "Boot later"}, {"ÖZ", "Boot later"},
		{"series", "Series plain@20260615T080000Z, Series endless@20260622T080000Z, Series far@20300101T080000Z, Series over@20260103T080000Z"},
		{"regatta", "Special Regatta@20260612T080000Z"}, {"old regatta", "Old Regatta@20260611T080000Z"},
		{"boot after:2026-07-01", "Boot later"}, {"boot before:2026-06-01", "Boot long past"}, {"boot -after:2026-06-01", "Boot long past"},
		{"boot before:2026-06-20 after:2026-06-15", "Boot today"},
		{"endless after:2027-01-01", "Series endless@20270104T080000Z"}, {"endless before:2026-01-01", "Series endless@20251229T080000Z"},
		{"boot from:bob", ""}, {"boot is:unread", ""}, {"-boot", ""}, {"after:2026-01-01", ""}, {"", ""}, {"hidden", ""}, {"nothing", ""},
		{`xx" OR "boot`, ""}, {`boot*`, ""}, {`text:boot`, ""}, {`boot AND past`, ""}, {`NEAR(`, ""},
	} {
		found, more, err := b.store.Search(context.Background(), 1, query(t, tt.query, loc), now, loc, 100)
		if err != nil {
			t.Errorf("%s: %v", tt.query, err)
			continue
		}
		var got []string
		for _, o := range found {
			name := o.Title
			if o.Repeats {
				name += "@" + o.Key
			}
			got = append(got, name)
		}
		if strings.Join(got, ", ") != tt.want || more {
			t.Errorf("%s:\ngot  %s\nwant %s", tt.query, strings.Join(got, ", "), tt.want)
		}
	}
	for limit, want := range map[int]string{1: "Boot today", 4: "Boot today,Boot next,Boot later,Boot past", 5: "Boot today,Boot next,Boot later,Boot past,Boot long past"} {
		found, more, err := b.store.Search(context.Background(), 1, query(t, "boot", loc), now, loc, limit)
		var got []string
		for _, o := range found {
			got = append(got, o.Title)
		}
		if err != nil || strings.Join(got, ",") != want || more != (limit < 5) {
			t.Errorf("limit %d: %v %v %v", limit, got, more, err)
		}
	}
	if found, _, err := b.store.Search(context.Background(), 2, query(t, "boot", loc), now, loc, 100); err != nil || len(found) != 1 || found[0].Title != "Boot of bob" {
		t.Errorf("bob finds %+v %v", found, err)
	}
}

// BenchmarkSearch searches 10,000 events, 1000 of them series:
//
//	go test ./internal/calendar -run '^$' -bench Search -benchtime 10x
func BenchmarkSearch(b *testing.B) {
	now := time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)
	note := strings.Repeat("Lorem ipsum dolor sit amet ", 10)
	store := NewStore(storetest.Filled(b, Kind, 10_000, func(i int) string {
		extra := []string{"LOCATION:Raum " + fmt.Sprint(i%40), "DESCRIPTION:" + note}
		start := time.Date(2020, 1, 1, 8, 0, 0, 0, time.UTC).AddDate(0, 0, i%4000)
		if i%10 == 0 {
			extra = append(extra, "RRULE:FREQ="+[]string{"DAILY", "WEEKLY", "MONTHLY"}[i/10%3])
			start = time.Date(2016, 1, 1, 8, 0, 0, 0, time.UTC).AddDate(0, 0, i%2000)
		}
		return davtest.Event(fmt.Sprint(i), start.Format("20060102T150405Z"), fmt.Sprintf("Treffen %d %s", i, []string{"Boot", "Haus"}[i%2]), extra...)
	}))
	for _, text := range []string{"treffen", "boot raum", "treffen 7777", "ip", "nothing", "q9", "treffen -boot", "treffen before:2021-01-01"} {
		q := query(b, text, time.UTC)
		b.Run(text, func(b *testing.B) {
			for b.Loop() {
				if _, _, err := store.Search(context.Background(), 1, q, now, time.UTC, 200); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
