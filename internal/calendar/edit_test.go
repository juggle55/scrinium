package calendar

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/invalid"
)

// editBench has a calendar "Edit" on a server, behind a proxy.
type editBench struct {
	*bench
	server   *davtest.Proxy
	editor   *Editor
	path     string // of the calendar
	calendar int64
}

// eachEditor runs a test against the simulation and the real servers.
func eachEditor(t *testing.T, test func(b *editBench)) {
	run := func(t *testing.T, s davtest.Server) {
		proxy := davtest.NewProxy(t, s)
		b := &editBench{bench: newBench(t, proxy.Through), server: proxy, path: s.MakeCalendar(t, "Edit", "#aa3300", "VEVENT")}
		b.only = "Edit"
		b.login(1, s.Username, s.Password)
		b.editor = NewEditor(b.store, b.sync)
		b.calendar = b.calendarID("Edit")
		b.settle()
		test(b)
	}
	t.Run("Sim", func(t *testing.T) {
		sim := davtest.NewSim(t)
		sim.Set("alice", "other", "Other")
		run(t, sim.AsServer("alice"))
	})
	davtest.Each(t, "carol", run)
}

func (b *editBench) calendarID(name string) (id int64) {
	b.t.Helper()
	b.wait("calendar "+name, func() bool {
		b.db.QueryRow(`SELECT id FROM dav_collections WHERE name = ? AND user_id = 1`, name).Scan(&id) //nolint:errcheck
		return id != 0
	})
	return id
}

// settle waits until no sync is running or due, so that none hides a mistake.
func (b *editBench) settle() {
	b.t.Helper()
	b.wait("the sync to rest", func() bool {
		_, wait := b.sync.due()
		return wait > time.Minute && b.sync.Status(1).State == Idle && len(b.sync.poke) == 0
	})
}

// check compares the copy with what the server has.
func (b *editBench) check(want string) {
	b.t.Helper()
	for _, when := range []string{"at once", "after the next sync"} {
		if got := b.titles(1); got != want {
			b.t.Errorf("%s: titles %q, want %q", when, got, want)
		}
		b.compare(when)
		b.sync.Now(1)
		b.settle()
	}
}

func (b *editBench) compare(when string) {
	b.t.Helper()
	client, _, err := b.store.client(context.Background(), 1)
	if err != nil {
		b.t.Fatal(err)
	}
	for _, c := range b.collections() {
		items, err := client.List(context.Background(), c.path)
		if err != nil {
			b.t.Fatal(err)
		}
		stored, err := b.store.objects(context.Background(), c.id)
		if err != nil {
			b.t.Fatal(err)
		}
		if len(items) != len(stored) {
			b.t.Errorf("%s: %d objects on the server, %d here", when, len(items), len(stored))
		}
		for _, item := range items {
			data, etag, err := client.Get(context.Background(), item.Path)
			if err != nil {
				b.t.Fatal(err)
			}
			var here string
			b.db.QueryRow(`SELECT data FROM dav_objects WHERE collection_id = ? AND path = ?`, c.id, stored[dav.PathKey(item.Path)].path).Scan(&here) //nolint:errcheck
			plain := func(s string) string { return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n")) }
			if plain(here) != plain(string(data)) || stored[dav.PathKey(item.Path)].etag != etag {
				b.t.Errorf("%s: %s differs from the server", when, item.Path)
			}
		}
	}
}

func (b *editBench) collections() (out []collection) {
	b.t.Helper()
	all, err := b.store.collections(context.Background(), 1)
	if err != nil {
		b.t.Fatal(err)
	}
	list, _ := b.store.Calendars(context.Background(), 1)
	for _, c := range all {
		if slices.ContainsFunc(list, func(l Calendar) bool { return l.ID == c.id && strings.HasPrefix(l.Name, b.only) }) {
			out = append(out, c)
		}
	}
	return out
}

func ptr[T any](v T) *T { return &v }

func at(start, end string) *ics.Times {
	return &ics.Times{Start: start, End: end, TimeZone: "Europe/Berlin"}
}

func title(s string) ics.Change { return ics.Change{Title: &s} }

func (b *editBench) create(c ics.Change) EventDetails {
	b.t.Helper()
	saved, err := b.editor.Create(context.Background(), 1, NewEvent{b.calendar, c}, time.UTC)
	if err != nil || len(saved.Warning) > 0 {
		b.t.Fatal(err, saved.Warning)
	}
	return saved.Event
}

func (b *editBench) change(e EventDetails, c EventChange) (Saved, error) {
	c.ETag = e.ETag
	if c.Key == "" {
		c.Key = e.Key
	}
	return b.editor.Change(context.Background(), 1, e.EventID, c, time.UTC)
}

func (b *editBench) remove(e EventDetails, key string) (string, error) {
	return b.editor.Delete(context.Background(), 1, e.EventID, e.ETag, key, key != "", time.UTC)
}

// put stores something on the server behind the back of Scrinium.
func (b *editBench) put(name, data string) {
	b.t.Helper()
	if status := b.server.Do(b.t, "PUT", b.path+name, data); status >= 300 {
		b.t.Fatalf("PUT: status %d", status)
	}
}

func (b *editBench) conflict(what string, err error) *EventDetails {
	b.t.Helper()
	var c *Conflict
	if !errors.As(err, &c) {
		b.t.Fatalf("%s: %v, want a conflict", what, err)
	}
	return c.Current
}

func TestEditEvents(t *testing.T) {
	eachEditor(t, func(b *editBench) {
		ctx := context.Background()
		text := "a\nb;c,d\\e 🧀 " + strings.Repeat("ü", 90)
		e := b.create(ics.Change{Title: ptr("One; ü"), Description: &text, Times: at("2026-03-02T09:00", "2026-03-02T10:00"),
			Reminder: &ics.ReminderChange{SecondsBefore: ptr(int64(600))}})
		if e.Title != "One; ü" || e.Description != text || e.Start != "2026-03-02T08:00:00Z" || e.TimeZone != "Europe/Berlin" || e.ETag == "" ||
			len(e.Reminders) != 1 || e.Reminders[0].SecondsBefore != 600 {
			t.Errorf("created %+v", e)
		}
		b.check("One; ü")

		saved, err := b.change(e, EventChange{Change: title("Two")})
		if err != nil || saved.Event.Title != "Two" || saved.Event.Description != text || saved.Event.EventID != e.EventID || saved.Event.ETag == e.ETag {
			t.Fatalf("changed: %+v %v", saved, err)
		}
		b.check("Two")
		saved, err = b.change(saved.Event, EventChange{Change: ics.Change{
			Times: &ics.Times{AllDay: true, Start: "2026-04-01", End: "2026-04-03"}, Reminder: &ics.ReminderChange{}, Description: ptr("")}})
		if err != nil || !saved.Event.AllDay || saved.Event.End != "2026-04-03" || len(saved.Event.Reminders) != 0 || saved.Event.Description != "" {
			t.Fatalf("whole days: %+v %v", saved, err)
		}
		b.check("Two")

		// Another calendar.
		b.server.MakeCalendar(b.t, "Edit 2", "#00aa00", "VEVENT")
		b.sync.Now(1)
		second := b.calendarID("Edit 2")
		b.settle()
		moved, err := b.change(saved.Event, EventChange{CalendarID: second, Change: title("Moved")})
		if err != nil || moved.Event.CalendarID != second || moved.Event.Title != "Moved" || len(moved.Warning) > 0 {
			t.Fatalf("moved: %+v %v", moved, err)
		}
		b.check("Moved")
		if current := b.conflict("the old one", func() error { _, err := b.change(saved.Event, EventChange{Change: title("x")}); return err }()); current != nil {
			t.Errorf("the old one: %+v", current)
		}

		undo, err := b.remove(moved.Event, "")
		if err != nil || undo == "" {
			t.Fatal(undo, err)
		}
		b.check("")
		if _, err := b.editor.Undo(ctx, 2, undo, time.UTC); !errors.Is(err, ErrUndoTooLate) {
			t.Errorf("someone else: %v", err)
		}
		back, err := b.editor.Undo(ctx, 1, undo, time.UTC)
		if err != nil || back.Event.Title != "Moved" {
			t.Errorf("undo: %+v %v", back, err)
		}
		b.check("Moved")
		if _, err := b.editor.Undo(ctx, 1, undo, time.UTC); !errors.Is(err, ErrUndoTooLate) {
			t.Errorf("undo twice: %v", err)
		}
	})
}

func TestEditSeries(t *testing.T) {
	eachEditor(t, func(b *editBench) {
		e := b.create(ics.Change{Title: ptr("s"), Times: at("2026-03-27T09:00", "2026-03-27T10:00"),
			Repeat: &ics.Repeat{Unit: ics.EveryDay, Interval: 1, Count: 4}})
		b.check("s,s,s,s")
		const second, third = "20260328T080000Z", "20260329T070000Z" // summer time has begun
		saved, err := b.change(e, EventChange{Key: third, Only: true, Change: title("one")})
		if err != nil || saved.Event.Title != "one" || saved.Event.Key != third {
			t.Fatalf("%+v %v", saved, err)
		}
		b.check("s,s,one,s")

		undo, err := b.remove(saved.Event, second)
		if err != nil {
			t.Fatal(err)
		}
		b.check("s,one,s")
		if _, err := b.editor.Undo(context.Background(), 1, undo, time.UTC); err != nil {
			t.Fatal(err)
		}
		b.check("s,s,one,s")

		// The title of all leaves the changed one alone; the time does not.
		e = b.event("s")
		saved, err = b.change(e, EventChange{Change: title("all")})
		if err != nil {
			t.Fatal(err)
		}
		b.check("all,all,one,all")
		later := EventChange{Change: ics.Change{Times: at("2026-03-27T11:00", "2026-03-27T12:00")}}
		var misfit *ics.MisfitError
		if _, err = b.change(saved.Event, later); !errors.As(err, &misfit) || misfit.Count != 1 {
			t.Fatalf("changed occurrence: %v", err)
		}
		b.check("all,all,one,all")
		later.DropMisfits = true
		if saved, err = b.change(saved.Event, later); err != nil || saved.Event.Start != "2026-03-27T10:00:00Z" {
			t.Fatalf("%+v %v", saved, err)
		}
		b.check("all,all,all,all")
		if _, err := b.remove(saved.Event, ""); err != nil {
			t.Fatal(err)
		}
		b.check("")
	})
}

// event returns the first one with this title.
func (b *editBench) event(title string) EventDetails {
	b.t.Helper()
	e, err := b.store.Event(context.Background(), 1, b.eventID(title), "", time.UTC)
	if err != nil {
		b.t.Fatal(err)
	}
	return e
}

func TestEditConflicts(t *testing.T) {
	eachEditor(t, func(b *editBench) {
		b.put("a.ics", ev("a", 1))
		b.put("b.ics", ev("b", 2))
		b.sync.Now(1)
		b.waitFor("a,b")
		b.settle()
		first := b.event("a")

		// Changed elsewhere, without Scrinium knowing it.
		b.put("a.ics", davtest.Event("a", "20260101T090000Z", "elsewhere"))
		_, err := b.change(first, EventChange{Change: title("mine")})
		current := b.conflict("changed", err)
		if current == nil || current.Title != "elsewhere" || current.ETag == first.ETag {
			t.Fatalf("changed: %+v", current)
		}
		b.check("elsewhere,b")
		// The same tab again, and another one: now Scrinium knows.
		_, err = b.change(first, EventChange{Change: title("mine")})
		if again := b.conflict("changed", err); again == nil || again.ETag != current.ETag {
			t.Errorf("again: %+v", again)
		}
		_, err = b.remove(first, "")
		b.conflict("deleting an old version", err)

		// Overwriting it knowingly, with an ETag that a proxy made weak.
		weak := *current
		weak.ETag = "W/" + weak.ETag
		if _, err := b.change(weak, EventChange{Change: title("mine")}); err != nil {
			t.Fatal(err)
		}
		b.check("mine,b")

		second := b.event("b")
		if status := b.server.Do(b.t, "DELETE", b.path+"b.ics", ""); status >= 300 {
			t.Fatalf("DELETE: status %d", status)
		}
		_, err = b.change(second, EventChange{Change: title("mine")})
		if current := b.conflict("deleted", err); current != nil {
			t.Errorf("deleted: %+v", current)
		}
		b.check("mine")
	})
}

// No answer arrives, before or after the server has done its work.
func TestEditWithoutAnswer(t *testing.T) {
	eachEditor(t, func(b *editBench) {
		ctx := context.Background()
		b.server.Break("PUT", "")
		if _, err := b.editor.Create(ctx, 1, NewEvent{b.calendar, ics.Change{Title: ptr("x"), Times: at("2026-03-01T09:00", "2026-03-01T10:00")}}, time.UTC); err == nil || errors.Is(err, ErrUnclear) {
			t.Errorf("not created: %v", err)
		}
		b.server.Break("", "PUT")
		e := b.create(ics.Change{Title: ptr("a"), Times: at("2026-03-01T09:00", "2026-03-01T10:00")})
		b.server.Break("", "")
		b.check("a")

		b.server.Break("PUT", "")
		if _, err := b.change(e, EventChange{Change: title("b")}); err == nil || errors.Is(err, ErrUnclear) {
			t.Errorf("not changed: %v", err)
		}
		b.server.Break("", "")
		b.check("a")
		b.server.Break("", "PUT")
		saved, err := b.change(e, EventChange{Change: title("b")})
		if err != nil || saved.Event.Title != "b" {
			t.Fatalf("changed: %+v %v", saved, err)
		}
		b.server.Break("", "")
		b.check("b")

		b.server.Break("DELETE", "")
		if _, err := b.remove(saved.Event, ""); err == nil || errors.Is(err, ErrUnclear) {
			t.Errorf("not deleted: %v", err)
		}
		b.server.Break("", "")
		b.check("b")

		// Nothing answers any more, so nobody knows.
		b.server.Break("*", "")
		if _, err := b.change(saved.Event, EventChange{Change: title("c")}); !errors.Is(err, ErrUnclear) {
			t.Errorf("unclear: %v", err)
		}
		b.server.Break("", "")
		b.check("b")

		// Moving gets stuck in the middle.
		b.server.MakeCalendar(b.t, "Edit 2", "#00aa00", "VEVENT")
		b.sync.Now(1)
		second := b.calendarID("Edit 2")
		b.settle()
		b.server.Break("DELETE", "")
		moved, err := b.change(saved.Event, EventChange{CalendarID: second})
		if err != nil || len(moved.Warning) == 0 {
			t.Fatalf("moved: %+v %v", moved, err)
		}
		b.server.Break("", "")
		b.check("b,b")

		b.server.Break("", "DELETE")
		if _, err := b.remove(saved.Event, ""); err != nil {
			t.Errorf("deleted: %v", err)
		}
		b.server.Break("", "")
		b.check("b")
	})
}

func TestEditCalendars(t *testing.T) {
	eachEditor(t, func(b *editBench) {
		ctx := context.Background()
		find := func(name string) *Calendar {
			list, err := b.store.Calendars(ctx, 1)
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range list {
				if c.Name == name {
					return &c
				}
			}
			return nil
		}
		for i, broken := range []string{"", "MKCALENDAR"} {
			b.server.Break("", broken)
			name := "Edit <" + string(rune('a'+i)) + "> & ü"
			if err := b.editor.CreateCalendar(ctx, 1, NewCalendar{" " + name, "#00aa00"}); err != nil {
				t.Fatal(broken, err)
			}
			b.server.Break("", "")
			c := find(name)
			if c == nil || c.Color != "#00aa00" || c.ReadOnly {
				t.Fatalf("created %+v", c)
			}
			if err := b.editor.ChangeCalendar(ctx, 1, c.ID, ptr("Edit new"), nil); err != nil {
				t.Fatal(err)
			}
			if err := b.editor.ChangeCalendar(ctx, 1, c.ID, nil, ptr("#0000aa")); err != nil {
				t.Fatal(err)
			}
			if after := find("Edit new"); after == nil || after.Color != "#0000aa" || after.ID != c.ID {
				t.Fatalf("changed %+v", after)
			}
			b.check("")
			var wrong *invalid.Error
			if err := b.editor.DeleteCalendar(ctx, 1, c.ID, name); !errors.As(err, &wrong) {
				t.Errorf("wrong name: %v", err)
			}
			if err := b.editor.DeleteCalendar(ctx, 2, c.ID, "Edit new"); !errors.Is(err, ErrNoCalendar) {
				t.Errorf("someone else: %v", err)
			}
			if broken != "" {
				b.server.Break("DELETE", "")
				if err := b.editor.DeleteCalendar(ctx, 1, c.ID, "Edit new"); err == nil || errors.Is(err, ErrCalendarUnclear) {
					t.Errorf("not deleted: %v", err)
				}
				b.server.Break("", "DELETE")
			}
			if err := b.editor.DeleteCalendar(ctx, 1, c.ID, "Edit new"); err != nil {
				t.Fatal(err)
			}
			b.server.Break("", "")
			if find("Edit new") != nil {
				t.Error("still there")
			}
			b.settle()
		}
		var wrong *invalid.Error
		for _, c := range []NewCalendar{{"", "#00aa00"}, {"a\nb", "#00aa00"}, {strings.Repeat("x", 101), "#00aa00"}, {"a", "red"}} {
			if err := b.editor.CreateCalendar(ctx, 1, c); !errors.As(err, &wrong) {
				t.Errorf("%.20q: %v", c, err)
			}
		}
	})
}

func TestEditRights(t *testing.T) {
	ctx := context.Background()
	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "A")
	sim.Set("alice", "r", "R")
	sim.SetReadOnly("alice", "r")
	sim.Put("alice", "a", "a", ev("a", 1))
	sim.Put("alice", "r", "r", ev("r", 2))
	sim.Set("bob", "b", "B")
	b := &editBench{bench: newBench(t, sim.URL)}
	b.login(1, "alice", davtest.SimPassword)
	b.login(2, "bob", davtest.SimPassword)
	b.waitFor("a,r")
	b.settle()
	b.editor = NewEditor(b.store, b.sync)
	ids := map[string]int64{}
	for _, user := range []int64{1, 2} {
		list, err := b.store.Calendars(ctx, user)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range list {
			ids[c.Name] = c.ID
		}
	}
	own, read := b.event("a"), b.event("r")
	x := ics.Change{Title: ptr("x"), Times: at("2026-03-01T09:00", "2026-03-01T10:00")}
	for _, tt := range []struct {
		what string
		want error
		do   func() error
	}{
		{"create, read-only", ErrReadOnly, func() error { _, err := b.editor.Create(ctx, 1, NewEvent{ids["R"], x}, time.UTC); return err }},
		{"create, of others", ErrNoCalendar, func() error { _, err := b.editor.Create(ctx, 1, NewEvent{ids["B"], x}, time.UTC); return err }},
		{"change, read-only", ErrReadOnly, func() error { _, err := b.change(read, EventChange{Change: x}); return err }},
		{"move, read-only", ErrReadOnly, func() error { _, err := b.change(own, EventChange{CalendarID: ids["R"]}); return err }},
		{"move, to others", ErrNoCalendar, func() error { _, err := b.change(own, EventChange{CalendarID: ids["B"]}); return err }},
		{"delete, read-only", ErrReadOnly, func() error { _, err := b.remove(read, ""); return err }},
		{"calendar, read-only", ErrReadOnly, func() error { return b.editor.ChangeCalendar(ctx, 1, ids["R"], ptr("x"), nil) }},
		{"calendar, of others", ErrNoCalendar, func() error { return b.editor.ChangeCalendar(ctx, 1, ids["B"], ptr("x"), nil) }},
		{"delete calendar, read-only", ErrReadOnly, func() error { return b.editor.DeleteCalendar(ctx, 1, ids["R"], "R") }},
	} {
		if err := tt.do(); !errors.Is(err, tt.want) {
			t.Errorf("%s: %v, want %v", tt.what, err, tt.want)
		}
	}
	// To someone else, the event does not exist.
	if _, err := b.editor.Change(ctx, 2, own.EventID, EventChange{ETag: own.ETag, Change: x}, time.UTC); b.conflict("of others", err) != nil {
		t.Error("someone else sees the event")
	}
	b.check("a,r")
}

func TestTrashIsLimited(t *testing.T) {
	tr := trash{deleted: map[string]deleted{}}
	other := tr.add(deleted{userID: 2})
	first := tr.add(deleted{userID: 1})
	for range undoMax {
		tr.add(deleted{userID: 1})
	}
	if _, ok := tr.get(1, first); ok || len(tr.deleted) != undoMax+1 {
		t.Errorf("%d entries", len(tr.deleted))
	}
	old := tr.deleted[other]
	old.at = old.at.Add(-undoTime)
	tr.deleted[other] = old
	if _, ok := tr.get(2, other); ok {
		t.Error("an old entry still works")
	}
	tr.add(deleted{userID: 1})
	if _, ok := tr.deleted[other]; ok {
		t.Error("an old entry stays in memory")
	}
}
