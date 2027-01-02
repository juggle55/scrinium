package push

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/events"
)

// remindEnv has reminders turned on, and a calendar.
func remindEnv(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	e.exec(`INSERT INTO accounts (id, user_id, name, color) VALUES (7001, 1, 'Scrinium', ''); INSERT INTO logins (id, account_id, username) VALUES (7001, 7001, 'a'); INSERT INTO dav_settings (account_id, login_id, builtin) VALUES (7001, 7001, 1)`)
	e.exec(`INSERT INTO dav_collections (id, user_id, account_id, kind, path, name, color, read_only) VALUES (1, 1, 7001, 'calendar', '/a/', 'A', '', 0)`)
	e.reminders(true)
	e.exec(`UPDATE reminder_state SET reminders_since = NULL`)
	return e
}

func (e *env) reminders(on bool) {
	e.t.Helper()
	p, err := e.auth.Preferences(e.t.Context(), 1)
	e.must(err)
	p.Reminders = on
	e.must(e.auth.SetPreferences(e.t.Context(), 1, p))
}

// Turning reminders on does not make up for what was due before, but nothing else that is chosen begins them anew.
func TestRemindersBeginWhenTurnedOn(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	since := func() (at int64) {
		t.Helper()
		e.must(e.db.QueryRow(`SELECT COALESCE(reminders_since, 0) FROM reminder_state WHERE user_id = 1`).Scan(&at))
		return at
	}
	set := func(at int64) { e.exec(`UPDATE reminder_state SET reminders_since = ?`, at) }
	e.reminders(false)
	set(1767225600000)
	if e.reminders(false); since() != 1767225600000 {
		t.Error("began while they are off")
	}
	if e.reminders(true); since() < time.Now().Add(-time.Minute).UnixMilli() {
		t.Errorf("began at %d", since())
	}
	set(1767225600000)
	if e.reminders(true); since() != 1767225600000 {
		t.Error("began again, and were on")
	}
}

// put stores an event that replaces the one with the same UID.
func (e *env) put(uid, title string, start time.Time, more string) {
	e.t.Helper()
	text := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:x\r\nBEGIN:VEVENT\r\nUID:" + uid + "\r\nDTSTAMP:20260101T000000Z\r\nSUMMARY:" + title +
		"\r\nLOCATION:Room 5\r\nDTSTART:" + start.UTC().Format("20060102T150405Z") + "\r\nDURATION:PT1H\r\n" + more +
		"BEGIN:VALARM\r\nACTION:DISPLAY\r\nDESCRIPTION:x\r\nTRIGGER:-PT15M\r\nEND:VALARM\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	uid, index, err := calendar.Kind.Read(text)
	e.must(err)
	e.must(db.Transaction(e.t.Context(), e.db, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM dav_objects WHERE uid = ?`, uid); err != nil {
			return err
		}
		res, err := tx.Exec(`INSERT INTO dav_objects (collection_id, path, etag, uid, data) VALUES (1, ?, 'e', ?, ?)`, "/a/"+uid, uid, text)
		if err != nil {
			return err
		}
		id, _ := res.LastInsertId()
		return index(context.Background(), tx, 1, id)
	}))
	e.service.RemindersChanged(1)
}

// quick makes everything due at a chosen time instead of waiting for it.
type quick struct {
	*env
	known  map[int64]*reminders
	sorted bool // what is due together arrives in any order
	base   time.Time
}

func (e *env) quick() *quick {
	return &quick{e, map[int64]*reminders{}, false, time.Now().Truncate(time.Minute).Add(2 * time.Hour)}
}

// at looks at a number of minutes after the base, and returns the titles that
// have arrived until then.
func (q *quick) at(minutes int) string {
	q.t.Helper()
	q.service.checkReminders(q.known, q.base.Add(time.Duration(minutes)*time.Minute))
	q.service.mu.Lock() // nothing starts any more
	q.service.mu.Unlock()
	q.settled()
	var out []string
	for line := range strings.Lines(q.texts()) {
		title, _, _ := strings.Cut(line, "|")
		out = append(out, title)
	}
	if q.sorted {
		slices.Sort(out)
	}
	return strings.Join(out, " ")
}

// settled waits until all that were written down have arrived.
func (q *quick) settled() {
	q.t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(2 * time.Millisecond) {
		var shown int
		q.must(q.db.QueryRow(`SELECT COUNT(*) FROM shown_reminders`).Scan(&shown))
		q.mu.Lock()
		n := len(q.got)
		q.mu.Unlock()
		if n >= shown+q.repeated || time.Now().After(deadline) {
			return
		}
	}
}

func (q *quick) want(minutes int, want string) {
	q.t.Helper()
	if got := q.at(minutes); got != want {
		q.t.Fatalf("after %d minutes: %q, want %q", minutes, got, want)
	}
}

func TestReminderOnce(t *testing.T) {
	t.Parallel()
	e := remindEnv(t)
	q := e.quick()
	e.put("a", "One", q.base.Add(60*time.Minute), "")
	e.put("b", "Two", q.base.Add(90*time.Minute), "")
	q.want(0, "")
	q.want(44, "")
	q.want(45, "One")
	q.want(46, "One")

	// Loaded again with another text, and as another row.
	e.put("a", "Renamed", q.base.Add(60*time.Minute), "")
	q.want(47, "One")
	// A restart.
	q.known = map[int64]*reminders{}
	q.want(48, "One")
	// Moved: another reminder.
	e.put("a", "Moved", q.base.Add(80*time.Minute), "")
	q.want(49, "One")
	q.want(65, "One Moved")
	// The clock is set back, and on again.
	q.want(10, "One Moved")
	q.want(66, "One Moved")
	// Cancelled before it is due.
	e.put("b", "Two", q.base.Add(90*time.Minute), "STATUS:CANCELLED\r\n")
	q.want(80, "One Moved")
}

// TestReminderAgain is the button "In 10 minutes".
func TestReminderAgain(t *testing.T) {
	t.Parallel()
	e := remindEnv(t)
	q := e.quick()
	e.put("a", "One", q.base.Add(15*time.Minute), "")
	e.put("b", "Two", q.base.Add(16*time.Minute), "")
	q.want(0, "One")
	q.want(1, "One Two")
	mark := func(i int) string {
		e.mu.Lock()
		defer e.mu.Unlock()
		if n := e.got[i]; len(n.Actions) != 1 || n.Actions[0] != (button{"later", "In 10 minutes"}) || n.Again != (i > 1) {
			t.Errorf("%+v", n)
		}
		return e.got[i].Mark
	}
	again := func(i, minutes int) error {
		return e.service.RemindAgain(t.Context(), 1, mark(i), q.base.Add(time.Duration(minutes)*time.Minute))
	}
	one := mark(0)
	e.must(again(0, 2))
	e.must(again(0, 2)) // on another device, too
	q.want(11, "One Two")
	q.known = map[int64]*reminders{} // a restart
	e.repeated++
	q.want(12, "One Two One")
	q.want(13, "One Two One")
	if mark(2) != one {
		t.Error("the second one has another mark")
	}
	// Once more, and as often as the user likes. By then, the event has begun.
	e.must(again(2, 13))
	e.repeated++
	q.want(23, "One Two One One")

	// Moved meanwhile: the new time has a reminder of its own.
	e.must(again(1, 24))
	e.put("b", "Two", q.base.Add(90*time.Minute), "")
	q.want(34, "One Two One One")
	// Deleted.
	e.must(again(3, 35))
	e.exec(`DELETE FROM dav_objects WHERE uid = 'a'`)
	q.want(45, "One Two One One")

	for _, bad := range []string{"", "00", "x", strings.ToUpper(one) + "00"} {
		if err := e.service.RemindAgain(t.Context(), 1, bad, q.base); !errors.Is(err, ErrNoReminder) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if err := e.service.RemindAgain(t.Context(), 2, one, q.base); !errors.Is(err, ErrNoReminder) {
		t.Errorf("someone else: %v", err)
	}
}

// TestReminderAgainTooLate is about a server that was off when it was due.
func TestReminderAgainTooLate(t *testing.T) {
	t.Parallel()
	e := remindEnv(t)
	q := e.quick()
	e.put("a", "One", q.base.Add(15*time.Minute), "")
	q.want(0, "One")
	e.mu.Lock()
	mark := e.got[0].Mark
	e.mu.Unlock()
	e.must(e.service.RemindAgain(t.Context(), 1, mark, q.base))
	q.known = map[int64]*reminders{}
	q.want(60, "One")
	var left int
	e.must(e.db.QueryRow(`SELECT COUNT(*) FROM shown_reminders WHERE again_at > 0`).Scan(&left))
	if left != 0 {
		t.Error("it would come some day")
	}
}

func TestRemindersAfterAPause(t *testing.T) {
	t.Parallel()
	e := remindEnv(t)
	q := e.quick()
	q.sorted = true
	q.want(0, "")
	e.put("a", "Over", q.base.Add(60*time.Minute), "")                                                                    // due 45
	e.put("b", "Ahead", q.base.Add(290*time.Minute), "BEGIN:VALARM\r\nACTION:DISPLAY\r\nTRIGGER:-PT2H\r\nEND:VALARM\r\n") // due 170
	e.put("c", "Recent", q.base.Add(205*time.Minute), "")                                                                 // due 190
	e.put("d", "Started", q.base.Add(185*time.Minute), "")                                                                // due 170
	e.put("e", "JustStarted", q.base.Add(200*time.Minute), "")                                                            // due 185
	q.known = map[int64]*reminders{}                                                                                      // Scrinium was off until now
	q.want(200, "Ahead JustStarted Recent")
}

func TestTurningRemindersOn(t *testing.T) {
	t.Parallel()
	e := remindEnv(t)
	e.reminders(false)
	now := time.Now()
	e.put("a", "Before", now.Add(10*time.Minute), "") // due five minutes ago
	e.put("b", "After", now.Add(16*time.Minute), "")
	known := map[int64]*reminders{}
	if next := e.service.checkReminders(known, now); next.Sub(now) < 50*time.Minute || len(known) != 0 {
		t.Errorf("looks although it is off, next %v", next.Sub(now))
	}
	e.reminders(true)
	next := e.service.checkReminders(known, now.Add(time.Second))
	if d := next.Sub(now); d < 50*time.Second || d > 61*time.Second {
		t.Errorf("next in %v", d)
	}
	e.service.checkReminders(known, now.Add(61*time.Second))
	for deadline := time.Now().Add(5 * time.Second); e.texts() == "" && time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
	}
	e.never(e.texts())
	if got := e.texts(); !strings.HasPrefix(got, "After|") || strings.Contains(got, "\n") {
		t.Errorf("got %s", got)
	}
}

// The real thing, with a clock that runs.
func TestRemindersInTime(t *testing.T) {
	t.Parallel()
	e := remindEnv(t)
	e.service.Start(nil)
	e.hub.SetVisible(1, "p", true)
	defer e.hub.OpenPage(1, "p")()
	at := time.Now().Add(15*time.Minute + 1200*time.Millisecond)
	e.put("a", "Soon", at, "")
	e.hub.Publish(1, events.Event{Type: events.TypeCalendarChanged})
	due := at.Add(-15 * time.Minute).Truncate(time.Second)
	for deadline := time.Now().Add(6 * time.Second); e.texts() == ""; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("nothing came, log %s", e.log)
		}
	}
	if late := time.Since(due); late < 0 || late > 2*time.Second {
		t.Errorf("%v late", late)
	}
	if strings.Contains(e.log.String(), "Soon") {
		t.Error("the title is in the log")
	}
}

func TestReminderTexts(t *testing.T) {
	t.Parallel()
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 24, 9, 0, 0, 0, berlin)
	r := calendar.Reminder{Occurrence: calendar.Occurrence{EventID: 9, Key: "20261224T090000Z", Title: "Lunch", Location: "Room 5"},
		Start: time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC), Mark: make([]byte, 32)}
	day := calendar.Reminder{Occurrence: calendar.Occurrence{EventID: 9, Key: "20261225", AllDay: true, Start: "2026-12-25"},
		Start: time.Date(2026, 12, 25, 0, 0, 0, 0, berlin), Mark: make([]byte, 32)}
	birthday := calendar.Reminder{Occurrence: calendar.Occurrence{AllDay: true, Start: "2026-12-25", Title: "Anna", Birthday: &calendar.Birthday{ContactID: 7, Age: 40}}, Start: day.Start, Mark: day.Mark}
	noAge := birthday
	noAge.Birthday = &calendar.Birthday{ContactID: 7}
	task := calendar.Reminder{TaskID: 5, Occurrence: calendar.Occurrence{Title: "Bins", AllDay: true}, Start: day.Start, Mark: day.Mark}
	noDate := task
	noDate.NoDate = true
	later := r
	later.Start = time.Date(2026, 12, 28, 13, 30, 0, 0, time.UTC)
	for _, tt := range []struct {
		r                calendar.Reminder
		detail, language string
		want             string
	}{
		{r, "subject", "en", "Lunch|Today, 10:00 · Room 5|/calendar/list/2026-12-24?event=9&key=20261224T090000Z"},
		{r, "sender", "de", "Erinnerung|Heute, 10:00|/calendar/list/2026-12-24?event=9&key=20261224T090000Z"},
		{r, "none", "en", "Reminder|Today, 10:00|/calendar/list/2026-12-24?event=9&key=20261224T090000Z"},
		{day, "subject", "de", "Termin|Morgen|/calendar/list/2026-12-25?event=9&key=20261225"},
		{birthday, "subject", "en", "Birthday: Anna (40)|Tomorrow|/contacts/7"},
		{noAge, "subject", "de", "Geburtstag: Anna|Morgen|/contacts/7"},
		{birthday, "sender", "de", "Erinnerung|Morgen|/contacts/7"},
		{task, "subject", "en", "Bins|Due: Tomorrow|/tasks/today/t/5"},
		{task, "sender", "de", "Aufgabe|Fällig: Morgen|/tasks/today/t/5"},
		{noDate, "subject", "de", "Bins||/tasks/today/t/5"},
		{later, "subject", "de", "Lunch|Mo, 28.12.2026, 14:30 · Room 5|/calendar/list/2026-12-28?event=9&key=20261224T090000Z"},
	} {
		n := aboutEvent(tt.r, target{detail: tt.detail, language: tt.language}, berlin, now)
		if got := n.Title + "|" + n.Body + "|" + n.Path; got != tt.want {
			t.Errorf("got  %s\nwant %s", got, tt.want)
		}
	}
}

// A push service that comes back after the event has begun must not get it.
func TestReminderIsNotSentTooLate(t *testing.T) {
	t.Parallel()
	e := remindEnv(t)
	e.answer = func(_ int, w http.ResponseWriter, r *http.Request) {
		if ttl := r.Header.Get("TTL"); len(ttl) > 1 {
			t.Errorf("TTL %s", ttl)
		}
		w.WriteHeader(500)
	}
	err := e.service.deliver(1, time.Now().Add(1500*time.Millisecond), func(target) notification { return notification{Title: "x"} })
	if err == nil {
		t.Error("no error")
	}
	if err := e.service.deliver(1, time.Now().Add(-time.Second), nil); err == nil || !strings.Contains(err.Error(), "too late") {
		t.Errorf("sent after the end: %v", err)
	}
}

func TestTooManyReminders(t *testing.T) {
	t.Parallel()
	e := remindEnv(t)
	q := e.quick()
	for i := range maxPerHour + 10 {
		e.put(fmt.Sprint("n", i), "x", q.base.Add(30*time.Minute), "")
	}
	q.at(15)
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.got) != maxPerHour {
		t.Errorf("%d reminders", len(e.got))
	}
}

// The number for the icon counts what is unread in the inboxes that notify.
func TestUnreadBadge(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.deliver("Ada: a", "Bob: b", "Cy: c")
	e.eventually("3 new messages|Cy, Bob, Ada|/")
	if e.unread == nil || *e.unread != 3 {
		t.Errorf("unread %v", e.unread)
	}
	p, err := e.auth.Preferences(t.Context(), 1)
	e.must(err)
	if !p.UnreadBadge || p.Reminders || p.NotifyDetail != auth.NotifySubject {
		t.Errorf("defaults %+v", p)
	}
	p.UnreadBadge = false
	e.must(e.auth.SetPreferences(t.Context(), 1, p))
	id, err := e.auth.SessionID(t.Context(), e.session)
	e.must(err)
	e.must(e.service.Test(t.Context(), 1, id))
	e.eventually("3 new messages|Cy, Bob, Ada|/\nScrinium|Notifications work on this device.|/settings/notifications")
	if e.unread != nil {
		t.Errorf("unread %v although it is off", *e.unread)
	}
}

// The rest of a divided series is another event. What was shown before does not
// come again.
func TestRemindersOfADividedSeries(t *testing.T) {
	t.Parallel()
	e := remindEnv(t)
	q := e.quick()
	start := q.base.Add(60 * time.Minute)
	e.put("old", "Class", start, "RRULE:FREQ=DAILY\r\n")
	q.want(45, "Class")
	rest := "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:x\r\nBEGIN:VEVENT\r\nUID:new\r\nDTSTAMP:20260101T000000Z\r\nDTSTART:" + start.UTC().Format("20060102T150405Z") +
		"\r\nRRULE:FREQ=DAILY\r\nBEGIN:VALARM\r\nACTION:DISPLAY\r\nTRIGGER:-PT15M\r\nEND:VALARM\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	e.must(e.store.SkipReminders(t.Context(), 1, rest, q.base.Add(46*time.Minute)))
	e.exec(`DELETE FROM dav_objects`)
	e.put("new", "Renamed", start, "RRULE:FREQ=DAILY\r\n")
	q.service.checkReminders(q.known, q.base.Add(47*time.Minute))
	e.never(e.texts())
	if got := e.texts(); strings.Contains(got, "Renamed") {
		t.Errorf("came again: %s", got)
	}
	q.service.checkReminders(q.known, q.base.Add((24*60+45)*time.Minute))
	for deadline := time.Now().Add(5 * time.Second); !strings.Contains(e.texts(), "Renamed") && time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
	}
	if got := e.texts(); !strings.Contains(got, "Renamed") {
		t.Errorf("the next one is missing: %s", got)
	}
}
