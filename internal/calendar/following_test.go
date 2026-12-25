package calendar

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore"
)

// days lists the events with their days in January.
func (b *editBench) days() string {
	b.T.Helper()
	p, err := b.store.Events(context.Background(), 1, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), time.UTC)
	if err != nil {
		b.T.Fatal(err)
	}
	var out []string
	for _, e := range p.Events {
		if e.CalendarID == b.calendar {
			out = append(out, e.Title+e.Start[8:10])
		}
	}
	return strings.Join(out, " ")
}

func (b *editBench) want(what, want string) {
	b.T.Helper()
	if got := b.days(); got != want {
		b.T.Errorf("%s: %s, want %s", what, got, want)
	}
	b.Compare(what, b.server.Server)
	b.Settle()
}

func (b *editBench) series(name string) EventDetails {
	b.T.Helper()
	b.put(name+".ics", davtest.Event(name, "20260105T090000Z", name, "RRULE:FREQ=DAILY;COUNT=5"))
	b.Now(1)
	b.Wait(name, func() bool { return strings.Contains(b.days(), name+"09") && b.Status(1).State == davstore.Idle })
	b.Settle()
	id := b.event(name).EventID
	e, err := b.store.Event(context.Background(), 1, id, "20260107T090000Z", time.UTC)
	if err != nil || !e.CanFollow {
		b.T.Fatal(err, e.CanFollow)
	}
	return e
}

func TestChangeFollowing(t *testing.T) {
	eachEditor(t, func(b *editBench) {
		e := b.series("a")
		form, err := b.store.Following(context.Background(), 1, e.EventID, e.Key, time.UTC)
		if err != nil || form.Recurrence != "FREQ=DAILY;COUNT=3" || form.Start != "2026-01-07T09:00:00Z" || form.Key != e.Key || form.ETag != e.ETag {
			t.Errorf("form: %+v %v", form, err)
		}
		var skipped string
		b.editor.SkipReminders = func(_ context.Context, _ int64, text string, _ time.Time) error { skipped = text; return nil }
		saved, err := b.change(e, EventChange{Following: true, Change: ics.Change{Title: ptr("B"), Times: at("2026-01-08T10:00", "2026-01-08T11:00")}})
		if err != nil || saved.Warning != nil || saved.Event.EventID == e.EventID || saved.Event.Title != "B" {
			t.Fatalf("%+v %v", saved, err)
		}
		b.want("changed", "a05 a06 B08 B09 B10")
		if !strings.Contains(skipped, "SUMMARY:B") {
			t.Error("reminders were not skipped")
		}

		// The first one and one that is gone.
		first, err := b.store.Event(context.Background(), 1, e.EventID, "", time.UTC)
		if err != nil || first.CanFollow {
			t.Errorf("the first one: %v %v", first.CanFollow, err)
		}
		if _, err := b.change(first, EventChange{Key: "20260109T090000Z", Following: true, Change: title("x")}); !errors.Is(err, davstore.ErrNotFound) {
			t.Errorf("gone: %v", err)
		}
		// An outdated form.
		_, err = b.change(e, EventChange{Key: "20260106T090000Z", Following: true, Change: title("x")})
		if current := b.conflict("outdated", err); current == nil || current.Start != "2026-01-06T09:00:00Z" {
			t.Errorf("conflict %+v", current)
		}
		b.want("after refusals", "a05 a06 B08 B09 B10")
	})
}

func TestDeleteFollowing(t *testing.T) {
	eachEditor(t, func(b *editBench) {
		e := b.series("a")
		undo, _, err := b.editor.Delete(context.Background(), 1, e.EventID, EventRemoval{ETag: e.ETag, Key: e.Key, Following: true}, time.UTC)
		if err != nil || undo == "" {
			t.Fatal(undo, err)
		}
		b.want("deleted", "a05 a06")
		if _, err := b.editor.Undo(context.Background(), 1, undo, time.UTC); err != nil {
			t.Fatal(err)
		}
		b.want("undone", "a05 a06 a07 a08 a09")
	})
}

// Whatever breaks, no event may be gone.
func TestFollowingWithBrokenConnections(t *testing.T) {
	const old, both = "a05 a06 a07 a08 a09", "a05 a06 B07 B08 B09"
	for _, tt := range []struct {
		name string
		// breaks is told about each PUT and DELETE before the server gets it, and
		// says how it fails.
		breaks func(b *editBench, n int, method string) (before, after bool)
		want   string
		err    bool
		twice  bool
	}{
		{"the first step does not arrive", func(_ *editBench, n int, m string) (bool, bool) { return n == 1, false }, old, true, false},
		{"no answer to the first step", func(_ *editBench, n int, m string) (bool, bool) { return false, n == 1 }, both, false, false},
		{"the second step does not arrive", func(_ *editBench, n int, m string) (bool, bool) { return n == 2, false }, old, true, false},
		{"no answer to the second step", func(_ *editBench, n int, m string) (bool, bool) { return false, n == 2 }, both, false, false},
		{"nothing works after the first step", func(_ *editBench, n int, m string) (bool, bool) { return n >= 2, false }, "a05 a06 a07 B07 a08 B08 a09 B09", false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			eachEditor(t, func(b *editBench) {
				e := b.series("a")
				n := 0
				b.server.BreakIf(func(method string) (bool, bool) {
					if method != "PUT" && method != "DELETE" {
						return false, false
					}
					n++
					return tt.breaks(b, n, method)
				})
				saved, err := b.change(e, EventChange{Following: true, Change: title("B")})
				b.server.BreakIf(nil)
				if (err != nil) != tt.err || (saved.Warning != nil) != tt.twice {
					t.Errorf("error %v, warning %v", err, saved.Warning)
				}
				b.Now(1)
				b.Settle()
				got := strings.Fields(b.days())
				want := strings.Fields(tt.want)
				slices.Sort(got)
				slices.Sort(want)
				if !slices.Equal(got, want) {
					t.Errorf("got %v, want %v", got, want)
				}
				b.Compare("in the end", b.server.Server)
			})
		})
	}
}

// Someone else changes the series between the two steps. A sync finds the new one before it
// is taken back.
func TestFollowingWithARace(t *testing.T) {
	eachEditor(t, func(b *editBench) {
		e := b.series("a")
		n := 0
		b.server.BreakIf(func(method string) (bool, bool) {
			if method == "PUT" {
				if n++; n == 2 {
					b.put("a.ics", davtest.Event("a", "20260105T090000Z", "C", "RRULE:FREQ=DAILY;COUNT=4"))
				}
			}
			if method == "DELETE" {
				for end := time.Now().Add(30 * time.Second); !strings.Contains(b.days(), "B07"); time.Sleep(time.Millisecond) {
					if time.Now().After(end) {
						t.Error("no sync has found the new series")
						break
					}
				}
			}
			return false, false
		})
		_, err := b.change(e, EventChange{Following: true, Change: title("B")})
		b.server.BreakIf(nil)
		if current := b.conflict("race", err); current == nil || current.Title != "C" {
			t.Errorf("conflict %+v", current)
		}
		b.want("race", "C05 C06 C07 C08")
	})
}
