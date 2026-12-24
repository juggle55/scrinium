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

// Two instances with different calendar servers invite each other.
func TestTwoInstances(t *testing.T) {
	if os.Getenv("SCRINIUM_TEST_GREENMAIL") == "" {
		t.Skip("SCRINIUM_TEST_GREENMAIL is not set")
	}
	log := &lockedWriter{w: &bytes.Buffer{}}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(previous) })
	servers := map[string]davtest.Server{}
	davtest.Each(t, "erin", func(_ *testing.T, d davtest.Server) { servers[d.Name] = d })
	radicale, ok1 := servers["Radicale"]
	rustical, ok2 := servers["RustiCal"]
	if !ok1 || !ok2 {
		t.Skip("needs both calendar servers")
	}
	for name, pair := range map[string][2]davtest.Server{"Radicale invites RustiCal": {radicale, rustical}, "RustiCal invites Radicale": {rustical, radicale}} {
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
