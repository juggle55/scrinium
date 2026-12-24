package server

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/mail/send"
)

// instance is a Scrinium of its own, with one user who has a real mailbox and a
// real calendar.
type instance struct {
	*accountServer
	email    string
	sender   int64
	calendar int64
}

func newInstance(t *testing.T, name string, d davtest.Server) *instance {
	t.Helper()
	calendarName := name + " " + rand.Text()[:8]
	d.MakeCalendar(t, calendarName, "#aa3300", "VEVENT")
	s := &instance{accountServer: newAccountServer(t, testBox(t)), email: strings.ToLower(name+"-"+rand.Text()[:8]) + "@x.test"}
	for _, start := range []func() error{s.opts.Sync.Start, s.opts.Send.Start} {
		if err := start(); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		s.opts.Send.Close()
		s.opts.Sync.Close()
	})
	s.withCalendar(testBox(t), d.URL.String())
	s.call(s.alice, "PUT", "/api/v1/dav/account", fmt.Sprintf(`{"username":%q,"password":%q}`, d.Username, d.Password), 200)
	s.call(s.alice, "POST", "/api/v1/accounts", fmt.Sprintf(`{"email":%q,"username":%q,"password":"x","saveSent":true,"imapHost":"localhost","imapPort":3143,"imapSecurity":"none",
		"smtpHost":"localhost","smtpPort":3025,"smtpSecurity":"none"}`, s.email, s.email), 201)
	s.eventually("the calendar", func() bool {
		for _, c := range s.calendars(s.alice).Calendars {
			if c.Name == calendarName {
				s.calendar = c.ID
			}
		}
		state := s.calendars(s.alice).Status
		return s.calendar != 0 && state != nil && state.State == davstore.Idle
	})
	return s
}

func (s *instance) eventually(what string, ok func() bool) {
	s.t.Helper()
	for deadline := time.Now().Add(30 * time.Second); !ok(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			s.t.Fatalf("waited in vain: %s", what)
		}
	}
}

const utc = "?timeZone=UTC"

// next waits for the next message with this subject and returns the address of
// its invitation.
func (s *instance) next(subject string) (path string, v calendar.Invitation) {
	s.t.Helper()
	s.eventually(subject, func() bool {
		for _, m := range s.inbox() {
			if m.Subject == subject {
				path = fmt.Sprintf("/api/v1/messages/%d/invitation%s", m.ID, utc)
				return true
			}
		}
		return false
	})
	return path, decode[calendar.Invitation](s.t, s.call(s.alice, "GET", path, "", 200))
}

func (s *instance) event(id int64) calendar.EventDetails {
	s.t.Helper()
	return decode[calendar.EventDetails](s.t, s.call(s.alice, "GET", fmt.Sprintf("/api/v1/calendar/events/%d%s", id, utc), "", 200))
}

// invitingServers returns who invites whom. Each has its own server, so that the
// guest does not see the calendar of the boss.
func invitingServers(t *testing.T) map[string][2]davtest.Server {
	t.Helper()
	servers := map[string]davtest.Server{}
	davtest.Each(t, "erin", func(_ *testing.T, d davtest.Server) { servers[d.Name] = d })
	radicale, ok1 := servers["Radicale"]
	rustical, ok2 := servers["RustiCal"]
	if !ok1 || !ok2 {
		t.Skip("needs both calendar servers")
	}
	return map[string][2]davtest.Server{"Radicale invites RustiCal": {radicale, rustical}, "RustiCal invites Radicale": {rustical, radicale}}
}

// Two instances with different calendar servers invite each other.
func TestTwoInstances(t *testing.T) {
	if os.Getenv("SCRINIUM_TEST_GREENMAIL") == "" {
		t.Skip("SCRINIUM_TEST_GREENMAIL is not set")
	}
	log := &lockedWriter{w: &bytes.Buffer{}}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })
	for name, pair := range invitingServers(t) {
		t.Run(name, func(t *testing.T) {
			boss, guest := newInstance(t, "Boss", pair[0]), newInstance(t, "Guest", pair[1])
			boss.sender = 1
			day := time.Now().AddDate(1, 0, 0).Format("2006-01-")
			fields := func(title, start, end, notify string) string {
				return fmt.Sprintf(`"title":%q,"times":{"start":"%s%s","end":"%s%s","timeZone":"Europe/Berlin"},"notify":%q`, title, day, start, day, end, notify)
			}
			body := func(notify string) string {
				return fmt.Sprintf(`{"calendarId":%d,"senderId":%d,"attendees":[{"name":"Guest","addr":%q}],%s}`, boss.calendar, boss.sender, guest.email, fields("Fest", "10T10:00", "10T11:00", notify))
			}
			asked := decode[eventRefusal](t, boss.call(boss.alice, "POST", "/api/v1/calendar/events"+utc, body(""), 409))
			if asked.Reason != refusedNotify || len(asked.Notices) != 1 || asked.Notices[0].Kind != "invite" {
				t.Fatalf("asked: %+v", asked)
			}
			event := decode[calendar.Saved](t, boss.call(boss.alice, "POST", "/api/v1/calendar/events"+utc, body("send"), 201)).Event

			// Accept.
			path, v := guest.next("Invitation: Fest")
			if v.State != calendar.InvitationNew || v.Doubt != "" || v.Mine == nil {
				t.Fatalf("invited: %+v", v)
			}
			answer := func(decision string, v calendar.Invitation) string {
				return fmt.Sprintf(`{"decision":%q,"keep":true,"calendarId":%d,"version":%q}`, decision, guest.calendar, v.Version)
			}
			guest.call(guest.alice, "POST", path, answer("accepted", v), 200)
			enter := func(subject, status string) {
				t.Helper()
				path, v := boss.next(subject)
				if v.Kind != "reply" || v.State != calendar.InvitationNewer || v.Answerer.Participant != guest.email || v.Doubt != "" {
					t.Fatalf("%s: %+v %+v", subject, v, v.Answerer)
				}
				boss.call(boss.alice, "POST", path, fmt.Sprintf(`{"decision":"enter","participant":%q}`, guest.email), 200)
				if e := boss.event(event.EventID); e.Attendees[1].Status != status || e.Unsent != 0 {
					t.Errorf("%s: %+v", subject, e)
				}
			}
			enter("Accepted: Fest", "accepted")

			// Move.
			event = boss.event(event.EventID)
			change := fmt.Sprintf(`{"etag":%q,%s}`, event.ETag, fields("Fest 2", "11T10:00", "11T11:00", "send"))
			saved := decode[calendar.Saved](t, boss.call(boss.alice, "PUT", fmt.Sprintf("/api/v1/calendar/events/%d%s", event.EventID, utc), change, 200))
			if saved.Warning != nil || saved.Event.Attendees[1].Status != "needs-action" {
				t.Errorf("moved: %+v", saved)
			}
			path, v = guest.next("Changed: Fest 2")
			if v.State != calendar.InvitationNewer || !v.Rescheduled || v.Stored == nil || v.Event.Start != saved.Event.Start {
				t.Fatalf("moved: %+v", v)
			}
			// Decline, and keep it.
			guest.call(guest.alice, "POST", path, answer("declined", v), 200)
			stored := decode[calendar.Invitation](t, guest.call(guest.alice, "GET", path, "", 200)).Stored
			if !stored.Declined || stored.Start != saved.Event.Start || stored.Title != "Fest 2" {
				t.Errorf("the guest has %+v", stored)
			}
			enter("Declined: Fest 2", "declined")

			// Cancel.
			event = boss.event(event.EventID)
			boss.call(boss.alice, "DELETE", fmt.Sprintf("/api/v1/calendar/events/%d%s", event.EventID, utc), fmt.Sprintf(`{"etag":%q,"notify":"send"}`, event.ETag), 200)
			path, v = guest.next("Cancelled: Fest 2")
			if v.Kind != "cancel" || v.State != calendar.InvitationNewer || v.Doubt != "" {
				t.Fatalf("cancelled: %+v", v)
			}
			guest.call(guest.alice, "POST", path, answer("remove", v), 200)
			guest.call(guest.alice, "GET", fmt.Sprintf("/api/v1/calendar/events/%d%s", stored.EventID, utc), "", 404)
			for _, s := range []*instance{boss, guest} {
				s.eventually("an empty outbox", func() bool {
					return len(decode[[]send.Item](t, s.call(s.alice, "GET", "/api/v1/outbox", "", 200))) == 0
				})
			}
			for _, private := range []string{boss.email, url.QueryEscape(guest.email), guest.email, "Fest"} {
				if strings.Contains(log.String(), private) {
					t.Errorf("the log has %s", private)
				}
			}
		})
	}
}

// lockedWriter is for a log from several goroutines.
type lockedWriter struct {
	mu sync.Mutex
	w  *bytes.Buffer
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

func (l *lockedWriter) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.String()
}

// The organizer moves a series from one event on. The guest gets both parts, and
// an answer to one does not concern the other.
func TestDividedSeriesOfTwoInstances(t *testing.T) {
	if os.Getenv("SCRINIUM_TEST_GREENMAIL") == "" {
		t.Skip("SCRINIUM_TEST_GREENMAIL is not set")
	}
	for name, pair := range invitingServers(t) {
		t.Run(name, func(t *testing.T) {
			boss, guest := newInstance(t, "Boss", pair[0]), newInstance(t, "Guest", pair[1])
			day := time.Date(time.Now().Year()+1, 6, 1, 0, 0, 0, 0, time.UTC)
			on := func(n int, clock string) string { return day.AddDate(0, 0, n).Format("2006-01-02T") + clock }
			event := decode[calendar.Saved](t, boss.call(boss.alice, "POST", "/api/v1/calendar/events"+utc, fmt.Sprintf(
				`{"calendarId":%d,"senderId":1,"title":"Class","attendees":[{"name":"Guest","addr":%q}],"times":{"start":%q,"end":%q,"timeZone":"UTC"},"repeat":{"unit":"day","interval":1,"count":6},"notify":"send"}`,
				boss.calendar, guest.email, on(0, "10:00"), on(0, "11:00")), 201)).Event
			answer := func(path string, v calendar.Invitation, decision string) {
				t.Helper()
				guest.call(guest.alice, "POST", path, fmt.Sprintf(`{"decision":%q,"keep":true,"calendarId":%d,"version":%q}`, decision, guest.calendar, v.Version), 200)
			}
			path, v := guest.next("Invitation: Class")
			answer(path, v, "accepted")
			path, _ = boss.next("Accepted: Class")
			boss.call(boss.alice, "POST", path, fmt.Sprintf(`{"decision":"enter","participant":%q}`, guest.email), 200)

			key := day.AddDate(0, 0, 3).Format("20060102T") + "100000Z"
			load := func(more string) calendar.EventDetails {
				t.Helper()
				return decode[calendar.EventDetails](t, boss.call(boss.alice, "GET", fmt.Sprintf("/api/v1/calendar/events/%d%s&key=%s%s", event.EventID, utc, key, more), "", 200))
			}
			if e := load(""); !e.CanFollow {
				t.Fatal("it is not offered")
			}
			form := load("&following=1")
			if form.Recurrence != "FREQ=DAILY;COUNT=3" || form.SenderID == 0 {
				t.Errorf("form: %+v", form)
			}
			change := func(notify string) string {
				return fmt.Sprintf(`{"etag":%q,"key":%q,"following":true,"title":"Late class","times":{"start":%q,"end":%q,"timeZone":"UTC"},"notify":%q}`, form.ETag, key, on(3, "18:00"), on(3, "19:00"), notify)
			}
			url := fmt.Sprintf("/api/v1/calendar/events/%d%s", event.EventID, utc)
			asked := decode[eventRefusal](t, boss.call(boss.alice, "PUT", url, change(""), 409))
			if asked.Reason != refusedNotify || len(asked.Notices) != 2 || asked.Notices[0].Kind != "update" || asked.Notices[1].Kind != "invite" {
				t.Fatalf("asked: %+v", asked)
			}
			saved := decode[calendar.Saved](t, boss.call(boss.alice, "PUT", url, change("send"), 200))
			if saved.Warning != nil || saved.Event.EventID == event.EventID || saved.Event.Attendees[1].Status != "needs-action" {
				t.Errorf("saved: %+v", saved)
			}
			if old := boss.event(event.EventID); old.Attendees[1].Status != "accepted" || old.Unsent != 0 {
				t.Errorf("the old series: %+v", old)
			}

			path, v = guest.next("Changed: Class")
			if v.State != calendar.InvitationNewer || v.Doubt != "" || !strings.Contains(v.Event.Recurrence, "UNTIL=") {
				t.Errorf("the end of the old one: %+v %+v", v, v.Event)
			}
			answer(path, v, "accepted")
			path, v = guest.next("Invitation: Late class")
			if v.State != calendar.InvitationNew || v.Doubt != "" || v.Event.Start != on(3, "18:00")+":00Z" {
				t.Errorf("the new one: %+v %+v", v, v.Event)
			}
			answer(path, v, "declined")
			path, _ = boss.next("Declined: Late class")
			boss.call(boss.alice, "POST", path, fmt.Sprintf(`{"decision":"enter","participant":%q}`, guest.email), 200)
			if a, b := boss.event(event.EventID).Attendees[1].Status, boss.event(saved.Event.EventID).Attendees[1].Status; a != "accepted" || b != "declined" {
				t.Errorf("answers %s and %s", a, b)
			}

			// Deleting the rest of what is left.
			e := boss.event(event.EventID)
			key = day.AddDate(0, 0, 1).Format("20060102T") + "100000Z"
			remove := func(notify string) string {
				return fmt.Sprintf(`{"etag":%q,"key":%q,"following":true,"notify":%q}`, e.ETag, key, notify)
			}
			if asked = decode[eventRefusal](t, boss.call(boss.alice, "DELETE", url, remove(""), 409)); len(asked.Notices) != 1 || asked.Notices[0].Kind != "update" {
				t.Errorf("deleting asks: %+v", asked)
			}
			boss.call(boss.alice, "DELETE", url, remove("silent"), 200)
			if left := boss.event(event.EventID); !strings.Contains(left.Recurrence, "UNTIL="+day.Format("20060102")) {
				t.Errorf("left: %s", left.Recurrence)
			}
			// The guest cannot divide a series of someone else.
			period := decode[calendar.Period](t, guest.call(guest.alice, "GET", "/api/v1/calendar/events"+utc+"&from="+on(0, "00:00:00Z")+"&to="+on(9, "00:00:00Z"), "", 200))
			if len(period.Events) < 2 {
				t.Fatalf("the guest has %+v", period)
			}
			x := period.Events[1]
			if e := decode[calendar.EventDetails](t, guest.call(guest.alice, "GET", fmt.Sprintf("/api/v1/calendar/events/%d%s&key=%s", x.EventID, utc, x.Key), "", 200)); e.CanFollow {
				t.Error("the guest can divide it")
			}
			guest.call(guest.alice, "GET", fmt.Sprintf("/api/v1/calendar/events/%d%s&key=%s&following=1", x.EventID, utc, x.Key), "", 400)
		})
	}
}
