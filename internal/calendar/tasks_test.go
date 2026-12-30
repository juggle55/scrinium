package calendar

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/search"
)

// taskBench has the lists "Edit" and "Edit more" on a server, behind a proxy.
type taskBench struct {
	*bench
	server     *davtest.Proxy
	tasks      *TaskEditor
	path       string // of the first list
	list, more int64
}

func eachTasks(t *testing.T, test func(b *taskBench)) {
	run := func(t *testing.T, s davtest.Server) {
		proxy := davtest.NewProxy(t, s)
		b := &taskBench{bench: newBench(t, proxy.Through), server: proxy, path: s.MakeCalendar(t, "Edit", "#aa3300", "VTODO")}
		s.MakeCalendar(t, "Edit more", "#0033aa", "VTODO")
		b.Only = "Edit"
		b.Login(1, s.Username, s.Password)
		b.tasks = NewTaskEditor(b.store, b.Sync)
		b.list, b.more = b.CollectionID("Edit"), b.CollectionID("Edit more")
		b.Settle()
		test(b)
	}
	t.Run("Sim", func(t *testing.T) { run(t, davtest.NewSim(t).AsServer("alice")) })
	davtest.Each(t, "frank", run)
}

// say returns the tasks in the two lists, in short. Those in the second one have a star.
func (b *taskBench) say(done bool) string {
	b.T.Helper()
	list, err := b.store.Tasks(context.Background(), 1, done, time.UTC)
	if err != nil {
		b.T.Fatal(err)
	}
	names, out := map[int64]string{}, []string{}
	for _, x := range list {
		names[x.ID] = x.Title
	}
	for _, x := range list {
		if x.ListID != b.list && x.ListID != b.more {
			continue // real servers have others
		}
		s := x.Title
		if x.Due != "" {
			s += "@" + x.Due[5:10]
		}
		if x.Repeats {
			s += "+"
		}
		if x.ParentID != 0 {
			s += "<" + names[x.ParentID]
		}
		if x.ListID == b.more {
			s += "*"
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

// check compares the copy with what the server has, and with what should be there.
func (b *taskBench) check(want string) {
	b.T.Helper()
	for _, when := range []string{"at once", "after the next sync"} {
		if got := b.say(false); got != want {
			b.T.Errorf("%s: %q, want %q", when, got, want)
		}
		b.Compare(when, b.server.Server)
		b.Now(1)
		b.Settle()
	}
}

func (b *taskBench) create(title string, c ics.TaskChange, parent int64) TaskDetails {
	b.T.Helper()
	c.Title = &title
	saved, err := b.tasks.Create(context.Background(), 1, NewTask{ListID: b.list, TaskChange: c, ParentID: parent}, time.UTC)
	if err != nil || len(saved.Warning) > 0 {
		b.T.Fatal(err, saved.Warning)
	}
	return saved.Task
}

func (b *taskBench) change(x TaskDetails, c TaskChange) SavedTask {
	b.T.Helper()
	c.ETag = x.ETag
	saved, err := b.tasks.Change(context.Background(), 1, x.ID, c, time.UTC)
	if err != nil {
		b.T.Fatal(err)
	}
	return saved
}

func on(days int) string { return time.Now().UTC().AddDate(0, 0, days).Format(time.DateOnly) }

func TestEditTasks(t *testing.T) {
	eachTasks(t, func(b *taskBench) {
		ctx := context.Background()
		day := func(n int) *ics.TaskDue { return &ics.TaskDue{At: on(n), AllDay: true} }
		short := func(n int) string { return on(n)[5:] }
		done := TaskChange{TaskChange: ics.TaskChange{Done: ptr(true)}}

		trip := b.create("Trip", ics.TaskChange{Due: day(5), Notes: ptr("a\nb;c 🧀")}, 0)
		pack := b.create("Pack", ics.TaskChange{Priority: ptr(ics.High)}, trip.ID)
		b.create("Socks", ics.TaskChange{}, pack.ID)
		bins := b.create("Bins", ics.TaskChange{Due: day(0), Repeat: &ics.Repeat{Unit: ics.EveryDay, Interval: 3}, Reminder: &ics.ReminderChange{SecondsBefore: ptr(int64(-9 * 3600))}}, 0)
		b.check(fmt.Sprintf("Bins@%s+ Trip@%s Pack<Trip Socks<Pack", short(0), short(5)))
		if bins.Recurrence != "FREQ=DAILY;INTERVAL=3" || len(bins.Reminders) != 1 || bins.Reminders[0].SecondsBefore != -9*3600 || trip.Notes != "a\nb;c 🧀" || !trip.HasNotes || trip.When != *day(5) {
			t.Errorf("%+v\n%+v", bins, trip)
		}
		if _, err := b.store.Event(ctx, 1, bins.ID, "", time.UTC); !errors.Is(err, davstore.ErrNotFound) {
			t.Errorf("a task as an event: %v", err)
		}

		// The next date, and back.
		saved := b.change(bins, done)
		b.check(fmt.Sprintf("Bins@%s+ Trip@%s Pack<Trip Socks<Pack", short(3), short(5)))
		back, err := b.tasks.Undo(ctx, 1, saved.Undo, time.UTC)
		if err != nil || back.Task.Due != on(0) || len(back.Task.Reminders) != 1 {
			t.Errorf("%v %+v", err, back)
		}
		// Done for good, and open again.
		saved = b.change(trip, done)
		if !saved.Task.Done || saved.Task.DoneAt == "" || b.say(true) != "Trip@"+short(5) {
			t.Errorf("done: %q %+v", b.say(true), saved.Task)
		}
		b.check(fmt.Sprintf("Bins@%s+ Pack< Socks<Pack", short(0)))
		trip = b.change(saved.Task, TaskChange{TaskChange: ics.TaskChange{Done: ptr(false)}}).Task
		if trip.Done || b.say(true) != "" {
			t.Errorf("open again: %+v", trip)
		}

		// To another list, with everything below it. Nothing goes below itself.
		for _, parent := range []int64{trip.ID, pack.ID, b.create("Else", ics.TaskChange{}, pack.ID).ID} {
			_, err := b.tasks.Change(ctx, 1, trip.ID, TaskChange{ETag: trip.ETag, ParentID: &parent}, time.UTC)
			var said *invalid.Error
			if !errors.As(err, &said) {
				t.Errorf("below itself: %v", err)
			}
		}
		moved := b.change(trip, TaskChange{ListID: b.more, TaskChange: ics.TaskChange{Title: ptr("Journey")}})
		if len(moved.Warning) > 0 || moved.Task.ListID != b.more {
			t.Errorf("%+v", moved)
		}
		b.check(fmt.Sprintf("Bins@%s+ Journey@%s* Pack<Journey* Else<Pack* Socks<Pack*", short(0), short(5)))

		undo, err := b.tasks.Delete(ctx, 1, moved.Task.ID, moved.Task.ETag, time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		b.check(fmt.Sprintf("Bins@%s+ Pack* Else<Pack* Socks<Pack*", short(0)))
		if _, err := b.tasks.Undo(ctx, 1, undo, time.UTC); err != nil {
			t.Fatal(err)
		}
		b.check(fmt.Sprintf("Bins@%s+ Journey@%s* Pack<Journey* Else<Pack* Socks<Pack*", short(0), short(5)))

		// Lists of tasks are not among the calendars, and take no events. Servers would.
		calendars, err := b.store.Calendars(ctx, 1)
		for _, c := range calendars {
			if err != nil || c.ID == b.list {
				if !strings.Contains(b.T.Name(), "Sim") { // that one says nothing, so it takes everything
					t.Errorf("among the calendars: %v %+v", err, c)
				}
			}
		}
		if !strings.Contains(b.T.Name(), "Sim") {
			_, err := NewEditor(b.store, b.Sync).Create(ctx, 1, NewEvent{CalendarID: b.list, Change: ics.Change{Title: ptr("x"), Times: at("2026-03-02T09:00", "2026-03-02T10:00")}}, time.UTC)
			if !errors.Is(err, davstore.ErrWrongUse) {
				t.Errorf("an event in a list of tasks: %v", err)
			}
		}
	})
}

func TestTaskConflicts(t *testing.T) {
	eachTasks(t, func(b *taskBench) {
		ctx := context.Background()
		x := b.create("Milk", ics.TaskChange{}, 0)
		var path string
		if err := b.DB.QueryRow(`SELECT path FROM dav_objects WHERE id = ?`, x.ID).Scan(&path); err != nil {
			t.Fatal(err)
		}
		var data string
		b.DB.QueryRow(`SELECT data FROM dav_objects WHERE id = ?`, x.ID).Scan(&data) //nolint:errcheck
		other := strings.ReplaceAll(strings.Replace(data, "Milk", "Oat milk", 1), "\r\n", "\n")
		if status := b.server.Do(t, "PUT", path, strings.ReplaceAll(other, "\n", "\r\n")); status/100 != 2 {
			t.Fatal(status)
		}
		var conflict *TaskConflict
		_, err := b.tasks.Change(ctx, 1, x.ID, TaskChange{ETag: x.ETag, TaskChange: ics.TaskChange{Done: ptr(true)}}, time.UTC)
		if !errors.As(err, &conflict) || conflict.Current == nil || conflict.Current.Title != "Oat milk" || conflict.Current.Done {
			t.Fatalf("%v", err)
		}
		x = b.change(*conflict.Current, TaskChange{TaskChange: ics.TaskChange{Done: ptr(true)}}).Task
		if x.Title != "Oat milk" || !x.Done {
			t.Errorf("%+v", x)
		}
		b.Settle() // otherwise a sync could notice first that it is gone
		b.server.Do(t, "DELETE", path, "")
		if _, err := b.tasks.Delete(ctx, 1, x.ID, x.ETag, time.UTC); err != nil {
			t.Errorf("deleting what is gone: %v", err)
		}
		b.check("")

		// If a sync has noticed it first, there is no task to delete any more, and the page says so.
		y := b.create("Bread", ics.TaskChange{}, 0)
		if err := b.DB.QueryRow(`SELECT path FROM dav_objects WHERE id = ?`, y.ID).Scan(&path); err != nil {
			t.Fatal(err)
		}
		b.Settle()
		b.server.Do(t, "DELETE", path, "")
		b.Now(1)
		b.Wait("the sync to notice", func() bool { return b.say(false) == "" })
		conflict = nil
		if _, err := b.tasks.Delete(ctx, 1, y.ID, y.ETag, time.UTC); !errors.As(err, &conflict) || conflict.Current != nil {
			t.Errorf("after a sync: %v", err)
		}
	})
}

// A server like Open-Xchange, which has no repeating tasks. Some versions refuse them, others
// leave out what they do not know.
func TestTasksOnASimpleServer(t *testing.T) {
	sim := davtest.NewSim(t)
	sim.Set("alice", "todo", "Todo")
	b := newBench(t, sim.URL)
	b.Login(1, "alice", davtest.SimPassword)
	list := b.CollectionID("Todo")
	b.Settle()
	editor, ctx := NewTaskEditor(b.store, b.Sync), context.Background()
	repeating := func(title string) NewTask {
		return NewTask{ListID: list, TaskChange: ics.TaskChange{Title: &title, Due: &ics.TaskDue{At: on(0), AllDay: true}, Repeat: &ics.Repeat{Unit: ics.EveryDay, Interval: 1}}}
	}
	noRepeats := func() bool {
		lists, err := b.store.TaskLists(ctx, 1)
		if err != nil || len(lists) != 1 {
			t.Fatal(err, lists)
		}
		return lists[0].NoRepeats
	}
	said := func(text fmt.Stringer, what string) {
		t.Helper()
		if !strings.Contains(text.String(), what) {
			t.Errorf("%q, want %q", text, what)
		}
	}
	if _, err := editor.Create(ctx, 1, repeating("kept"), time.UTC); err != nil || noRepeats() {
		t.Fatal(err)
	}

	sim.Hook = func(w http.ResponseWriter, r *http.Request, body string) bool {
		if r.Method == "PUT" && strings.Contains(body, "RRULE") {
			http.Error(w, "no", http.StatusBadRequest)
			return true
		}
		return false
	}
	_, err := editor.Create(ctx, 1, repeating("refused"), time.UTC)
	var wrong *invalid.Error
	if !errors.As(err, &wrong) || !noRepeats() {
		t.Fatalf("refused: %v", err)
	}
	said(wrong.Reason, "does not store repeating tasks")

	sim.Hook = nil
	sim.Simplify = func(data string) string {
		var out []string
		alarm := false
		for line := range strings.SplitSeq(data, "\r\n") {
			alarm = alarm || line == "BEGIN:VALARM"
			if !alarm && !strings.HasPrefix(line, "RRULE") && !strings.HasPrefix(line, "RELATED-TO") {
				out = append(out, line)
			}
			alarm = alarm && line != "END:VALARM"
		}
		return strings.Join(out, "\r\n")
	}
	all := repeating("simplified")
	all.Reminder = &ics.ReminderChange{SecondsBefore: ptr(int64(0))}
	saved, err := editor.Create(ctx, 1, all, time.UTC)
	if err != nil || saved.Task.Repeats {
		t.Fatal(err, saved)
	}
	said(saved.Warning, "left out the repetition")
	said(saved.Warning, "left out the reminder")
	// It is done once, and not moved to another date.
	done, err := editor.Change(ctx, 1, saved.Task.ID, TaskChange{ETag: saved.Task.ETag, TaskChange: ics.TaskChange{Done: ptr(true)}}, time.UTC)
	if err != nil || !done.Task.Done || len(done.Warning) > 0 {
		t.Errorf("%v %+v", err, done)
	}
	child := NewTask{ListID: list, ParentID: saved.Task.ID, TaskChange: ics.TaskChange{Title: ptr("child")}}
	if saved, err = editor.Create(ctx, 1, child, time.UTC); err != nil {
		t.Fatal(err)
	}
	said(saved.Warning, "which task this one belongs to")

	sim.Simplify = nil // it was updated
	if saved, err = editor.Create(ctx, 1, repeating("kept again"), time.UTC); err != nil || len(saved.Warning) > 0 || noRepeats() {
		t.Errorf("%v %+v", err, saved)
	}
}

// What was in the calendars before Scrinium knew of tasks.
func TestTasksFromBefore(t *testing.T) {
	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "Work")
	sim.Put("alice", "a", "1.ics", davtest.Task("1", "Milk", "DUE;VALUE=DATE:20260301"))
	sim.Put("alice", "a", "2.ics", davtest.Task("2", "Bread", "STATUS:COMPLETED"))
	sim.Put("alice", "a", "3.ics", ev("Meeting", 2))
	b := newBench(t, sim.URL)
	b.Login(1, "alice", davtest.SimPassword)
	b.waitFor("Meeting")
	b.Wait("the tasks", func() bool { return b.Count(`SELECT COUNT(*) FROM tasks`) == 2 })
	b.Settle()
	b.Exec(`INSERT INTO tasks_to_read SELECT object_id FROM tasks`)
	b.Exec(`DELETE FROM tasks`)
	b.Exec(`UPDATE dav_collections SET tasks = 0`)
	b.Restart()
	b.Wait("the tasks again", func() bool { return b.Count(`SELECT COUNT(*) FROM tasks_to_read`) == 0 })
	b.waitFor("Meeting")
	b.CheckIndex("afterwards")
	list, err := b.store.Tasks(context.Background(), 1, false, time.UTC)
	if err != nil || len(list) != 1 || list[0].Title != "Milk" || list[0].Due != "2026-03-01" {
		t.Errorf("%v %+v", err, list)
	}
	b.Wait("what the calendar can hold", func() bool { return b.Count(`SELECT COUNT(*) FROM dav_collections WHERE tasks AND events`) == 1 })
}

func TestSearchTasks(t *testing.T) {
	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "Work")
	for uid, lines := range map[string][]string{
		"Buy milk":  {"DUE;VALUE=DATE:20260302"},
		"Milk run":  {"DUE;VALUE=DATE:20260301"},
		"Old milk":  {"STATUS:COMPLETED", "COMPLETED:20260101T000000Z"},
		"Breakfast": {"DESCRIPTION:with milk"},
		"Bread":     nil,
	} {
		sim.Put("alice", "a", strings.ReplaceAll(uid, " ", "")+".ics", davtest.Task(uid, uid, lines...))
	}
	b := newBench(t, sim.URL)
	b.Login(1, "alice", davtest.SimPassword)
	b.Wait("the tasks", func() bool { return b.Count(`SELECT COUNT(*) FROM tasks`) == 5 })
	b.Settle()
	find := func(query string, limit int) string {
		q, err := search.Parse(query, time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		list, more, err := b.store.SearchTasks(context.Background(), 1, q, time.UTC, limit)
		if err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for _, x := range list {
			out = append(out, x.Title)
		}
		if more {
			out = append(out, "…")
		}
		return strings.Join(out, "|")
	}
	for query, want := range map[string]string{"milk": "Milk run|Buy milk|Breakfast|Old milk", "MILK -run": "Buy milk|Breakfast|Old milk", "nothing": "", "is:unread": "", "before:2026-01-01 milk": ""} {
		if got := find(query, 10); got != want {
			t.Errorf("%s: %s, want %s", query, got, want)
		}
	}
	if got := find("milk", 2); got != "Milk run|Buy milk|…" {
		t.Errorf("only two: %s", got)
	}
	b.Exec(`UPDATE dav_collections SET hidden = 1`)
	if got := find("milk", 10); got != "" {
		t.Errorf("hidden: %s", got)
	}
}

func TestManyTasks(t *testing.T) {
	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "Work")
	b := newBench(t, sim.URL)
	b.Login(1, "alice", davtest.SimPassword)
	id := b.CollectionID("Work")
	b.Settle()
	tx, err := b.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	for i := range 5000 {
		title := fmt.Sprintf("Task %d", i)
		data := davtest.Task(title, title, "DUE;VALUE=DATE:20260301", "DESCRIPTION:"+strings.Repeat("something ", 20), "RELATED-TO:Task 1")
		if i%10 == 0 {
			data = davtest.Task(title, title, "DUE:20260301T100000Z", "RRULE:FREQ=WEEKLY", "BEGIN:VALARM", "ACTION:DISPLAY", "TRIGGER:-PT15M", "END:VALARM")
		}
		uid, index, err := read(data)
		if err != nil {
			t.Fatal(err)
		}
		r, err := tx.Exec(`INSERT INTO dav_objects (collection_id, path, etag, uid, data) VALUES (?, ?, 'x', ?, ?)`, id, "/"+title, uid, data)
		if err != nil {
			t.Fatal(err)
		}
		object, _ := r.LastInsertId()
		if err := index(context.Background(), tx, id, object); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	list, err := b.store.Tasks(context.Background(), 1, false, time.UTC)
	took := time.Since(start)
	if err != nil || len(list) != 5000 {
		t.Fatal(err, len(list))
	}
	t.Logf("5000 tasks in %v", took)
	if took > 2*time.Second {
		t.Errorf("too slow: %v", took)
	}
	day := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	reminders, err := b.store.Reminders(context.Background(), 1, day, day.AddDate(0, 0, 1), time.UTC)
	if err != nil || len(reminders) != 500 || reminders[0].TaskID == 0 || reminders[0].Title != "Task 0" {
		t.Errorf("%v, %d reminders", err, len(reminders))
	}
}
