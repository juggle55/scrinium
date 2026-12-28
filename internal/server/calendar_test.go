package server

import (
	"bytes"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/calendar/feeds"
	"github.com/juggle55/scrinium/internal/contacts"
	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/secrets"
	"github.com/juggle55/scrinium/internal/transfer"
)

const davPassword = davtest.SimPassword // call checks that nothing like it comes back

func (s *accountServer) withCalendar(box *secrets.Box, address string) {
	s.t.Helper()
	var u *url.URL
	if address != "" {
		var err error
		if u, err = url.Parse(address); err != nil {
			s.t.Fatal(err)
		}
	}
	if s.opts.DAVSync != nil {
		s.opts.DAVSync.Close()
	}
	s.opts.Accounts.SetBuiltin(u)
	s.opts.DAV = davstore.NewStore(s.db, s.opts.Accounts, calendar.Kind, contacts.Kind)
	s.opts.Calendar, s.opts.Contacts = calendar.NewStore(s.opts.DAV), contacts.NewStore(s.opts.DAV)
	y := davstore.NewSyncer(s.opts.DAV, s.opts.Events, davstore.Options{})
	if err := y.Start(); err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(y.Close)
	s.opts.DAVSync = y
	s.opts.Feeds = feeds.New(s.opts.DAV, box, s.opts.Events, feeds.Options{}) // not started
	s.opts.CalendarEditor = calendar.NewEditor(s.opts.Calendar, y)
	s.opts.TaskEditor = calendar.NewTaskEditor(s.opts.Calendar, y)
	s.opts.ContactsEditor = contacts.NewEditor(s.opts.Contacts, y)
	s.opts.Transfer = transfer.NewService(s.opts.DAV, y, s.opts.Events, s.opts.CalendarEditor, s.opts.TaskEditor, s.opts.ContactsEditor)
	s.t.Cleanup(s.opts.Transfer.Close)
	s.h = New(s.opts)
}

func (s *accountServer) calendars(who *http.Cookie) calendarsResponse {
	s.t.Helper()
	return decode[calendarsResponse](s.t, s.call(who, "GET", "/api/v1/calendars", "", 200))
}

// waitCalendars waits until the state of the sync and the calendars are as
// wanted.
func (s *accountServer) waitCalendars(who *http.Cookie, state davstore.State, want string) calendarsResponse {
	s.t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		got := s.calendars(who)
		if len(got.Statuses) == 1 && got.Statuses[0].State == state && names(got.Calendars) == want {
			return got
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("got %+v %+v, want %s and %s", got.Calendars, got.Statuses, state, want)
		}
	}
}

func names(list []calendar.Calendar) string {
	var out []string
	for _, c := range list {
		out = append(out, c.Name)
	}
	return strings.Join(out, ",")
}

func TestCalendarLogin(t *testing.T) {
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(previous)

	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "Work")
	sim.Set("alice", "b", "Home")
	sim.Set("carol", "b", "Home")
	s := newAccountServer(t, testBox(t))
	s.withCalendar(testBox(t), sim.URL)
	const refresh = "/api/v1/calendars/refresh"
	if st := decode[statusResponse](t, s.call(s.alice, "GET", "/api/v1/status", "", 200)); st.CalendarServer != sim.URL {
		t.Errorf("before the login: %+v", st)
	}
	if body := s.call(s.alice, "GET", "/api/v1/calendars", "", 200).Body.String(); body != `{"calendars":[],"statuses":[],"birthdays":{"shown":false,"hidden":false,"remind":""}}`+"\n" {
		t.Errorf("before the login: %q", body)
	}
	s.call(s.alice, "POST", refresh, "", 204)

	// A login that fails stores nothing.
	for login, want := range map[[2]string]int{
		{"alice", "mail-password-wrong"}: 409, {"", davPassword}: 400, {"alice", ""}: 400, {"a:b", davPassword}: 400, {"alice", "a\nb"}: 400,
	} {
		s.connect(s.alice, login[0], login[1], want)
	}
	if a := s.davAccount(s.alice); a != nil {
		t.Errorf("a refused login was stored: %+v", a)
	}

	s.connect(s.alice, " alice ", davPassword, 200)
	if a := s.davAccount(s.alice); a.Name != "Scrinium" || a.Mail != nil || a.DAV.Username != "alice" || !a.DAV.HasPassword || a.DAV.Address != sim.URL {
		t.Errorf("after the login: %+v %+v", a, a.DAV)
	}
	// There is only one, and it stays one of its own.
	s.call(s.alice, "POST", "/api/v1/accounts", fmt.Sprintf(`{"dav":{"builtin":true,"username":"alice"},"davPassword":%q}`, davPassword), 400)
	s.call(s.alice, "PATCH", fmt.Sprint("/api/v1/accounts/", s.davAccount(s.alice).ID), `{"dav":{"builtin":false,"address":"https://x.test","username":"alice"}}`, 400)
	first := s.waitCalendars(s.alice, davstore.Idle, "Home,Work").Calendars
	var sealed []byte
	if err := s.db.QueryRow(`SELECT secret_enc FROM logins`).Scan(&sealed); err != nil || bytes.Contains(sealed, []byte(davPassword)) {
		t.Errorf("password is not stored encrypted (%v)", err)
	}
	if _, err := testBox(t).Open(sealed, "login:2:password"); err == nil {
		t.Error("the password can be used for another login")
	}

	// Bob sees nothing of it.
	if a := s.davAccount(s.bob); a != nil || len(s.calendars(s.bob).Calendars) != 0 {
		t.Errorf("bob sees %+v", a)
	}
	s.call(s.bob, "POST", refresh, "", 204)

	// A calendar that stays keeps its id, a new one gets a new id.
	sim.Remove("alice", "a")
	sim.Set("alice", "b", "House")
	sim.Set("alice", "c", "New")
	s.call(s.alice, "POST", refresh, "", 204)
	next := s.waitCalendars(s.alice, davstore.Idle, "House,New").Calendars
	if next[0].ID != first[0].ID || next[1].ID <= first[1].ID {
		t.Errorf("before %+v, after %+v", first, next)
	}

	// Hiding is remembered, also when the calendar changes on the server.
	hide := fmt.Sprintf("/api/v1/calendars/%d", next[0].ID)
	s.call(s.alice, "PATCH", hide, `{"hidden":true}`, 204)
	sim.Set("alice", "b", "Hidden house")
	s.call(s.alice, "POST", refresh, "", 204)
	if got := s.waitCalendars(s.alice, davstore.Idle, "Hidden house,New").Calendars; !got[0].Hidden || got[1].Hidden {
		t.Errorf("after hiding: %+v", got)
	}
	s.call(s.bob, "PATCH", hide, `{"hidden":false}`, 404)
	s.call(s.alice, "PATCH", "/api/v1/calendars/9999", `{"hidden":true}`, 404)
	s.call(s.alice, "PATCH", "/api/v1/calendars/x", `{"hidden":true}`, 404)
	for _, bad := range []string{"{}", "{", `{"hidden":1}`} {
		s.call(s.alice, "PATCH", hide, bad, 400)
	}
	if !s.calendars(s.alice).Calendars[0].Hidden {
		t.Error("shown again by a wrong request")
	}
	s.call(s.alice, "PATCH", hide, `{"hidden":false}`, 204)
	if s.calendars(s.alice).Calendars[0].Hidden {
		t.Error("still hidden")
	}

	// Entering a wrong password keeps the old login.
	s.connect(s.alice, "alice", "mail-password-wrong", 409)
	if a := s.davAccount(s.alice); a.DAV.Username != "alice" {
		t.Errorf("after a wrong password: %+v", a)
	}

	// Another user on the server has other calendars.
	s.connect(s.alice, "carol", davPassword, 200)
	if other := s.waitCalendars(s.alice, davstore.Idle, "Home").Calendars; other[0].ID <= next[1].ID {
		t.Errorf("calendars of the other user: %+v", other)
	}
	s.disconnect(s.alice)
	if got := s.calendars(s.alice); s.davAccount(s.alice) != nil || len(got.Calendars) != 0 || len(got.Statuses) != 0 {
		t.Errorf("after removing: %+v", got)
	}

	sim.Close()
	s.connect(s.alice, "alice", davPassword, 409)
	if strings.Contains(logged.String(), "mail-password") {
		t.Error("the log contains a password")
	}
}

func TestCalendarEvents(t *testing.T) {
	t.Parallel()
	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "Work")
	sim.Put("alice", "a", "one", davtest.Event("one", "20260102T090000Z", "Series", "RRULE:FREQ=DAILY;COUNT=3", "DESCRIPTION:<b>x</b>", "LOCATION:here"))
	sim.Put("alice", "a", "two", davtest.Event("two", "20260103", "Day"))
	s := newAccountServer(t, testBox(t))
	s.withCalendar(testBox(t), sim.URL)
	s.connect(s.alice, "alice", davPassword, 200)
	calendarID := s.waitCalendars(s.alice, davstore.Idle, "Work").Calendars[0].ID

	const path = "/api/v1/calendar/events"
	const january = "?from=2026-01-01T00:00:00Z&to=2026-02-01T00:00:00%2B01:00&timeZone=Pacific/Kiritimati"
	p := decode[calendar.Period](t, s.call(s.alice, "GET", path+january, "", 200))
	if len(p.Events) != 4 || p.Truncated {
		t.Fatalf("got %+v", p)
	}
	day, second := p.Events[0], p.Events[2]
	if p.Events[0].Title != "Day" {
		day = p.Events[1]
	}
	if day.Title != "Day" || !day.AllDay || day.Start != "2026-01-03" || day.End != "2026-01-04" || day.Repeats {
		t.Errorf("whole day: %+v", day)
	}
	if second.Start != "2026-01-03T09:00:00Z" || second.Key != "20260103T090000Z" || second.CalendarID != calendarID || second.Location != "here" || !second.Repeats {
		t.Errorf("second of the series: %+v", second)
	}

	event := fmt.Sprintf("%s/%d?timeZone=Europe/Berlin&key=", path, second.EventID)
	d := decode[calendar.EventDetails](t, s.call(s.alice, "GET", event+second.Key, "", 200))
	if d.Start != second.Start || d.Description != "<b>x</b>" || d.Recurrence != "FREQ=DAILY;COUNT=3" || d.TimeZone != "UTC" {
		t.Errorf("details: %+v", d)
	}
	if body := s.call(s.alice, "GET", event, "", 200).Body.String(); !strings.Contains(body, `"start":"2026-01-02T09:00:00Z"`) || !strings.Contains(body, `"attendees":[]`) {
		t.Errorf("without a key: %s", body)
	}
	s.call(s.alice, "GET", event+"20260109T090000Z", "", 404)
	s.call(s.alice, "GET", event+"x", "", 404)

	// Nobody else gets them.
	s.call(s.bob, "GET", event+second.Key, "", 404)
	if body := s.call(s.bob, "GET", path+january, "", 200).Body.String(); body != `{"events":[],"truncated":false}`+"\n" {
		t.Errorf("bob sees %s", body)
	}

	for _, bad := range []string{"", "?from=2026-01-01&to=2026-02-01&timeZone=UTC", "?from=2026-01-01T00:00:00Z&to=2026-02-01T00:00:00Z",
		"?from=2026-01-01T00:00:00Z&to=2026-02-01T00:00:00Z&timeZone=Local", "?from=2026-01-01T00:00:00Z&to=2026-02-01T00:00:00Z&timeZone=../x",
		"?from=2026-02-01T00:00:00Z&to=2026-01-01T00:00:00Z&timeZone=UTC", "?from=2026-01-01T00:00:00Z&to=2028-01-01T00:00:00Z&timeZone=UTC"} {
		s.call(s.alice, "GET", path+bad, "", 400)
	}
}

func TestCalendarNotUsable(t *testing.T) {
	t.Parallel()
	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "Work")
	s := newAccountServer(t, testBox(t))
	s.withCalendar(testBox(t), sim.URL)
	s.connect(s.alice, "alice", davPassword, 200)

	key := make([]byte, 32)
	key[0] = 1
	otherBox, err := secrets.New(key)
	if err != nil {
		t.Fatal(err)
	}
	s.opts.Accounts = accounts.NewStore(s.db, otherBox)
	s.withCalendar(otherBox, sim.URL)
	if a := s.davAccount(s.alice); a.DAV.HasPassword {
		t.Errorf("with another key: %+v", a.DAV)
	}
	if got := s.waitCalendars(s.alice, davstore.Stopped, "Work"); !strings.Contains(got.Statuses[0].LastError.String(), "key") {
		t.Errorf("with another key: %+v", got.Statuses)
	}

	// Without a server, the account can still be deleted, and says what is missing.
	s.opts.Accounts = accounts.NewStore(s.db, testBox(t))
	s.withCalendar(testBox(t), "")
	if a := s.davAccount(s.alice); a.DAV.Address != "" {
		t.Errorf("without a server: %+v", a.DAV)
	}
	if got := s.waitCalendars(s.alice, davstore.Stopped, "Work"); !strings.Contains(got.Statuses[0].LastError.String(), "SCRINIUM_DAV_URL") {
		t.Errorf("without a server: %+v", got.Statuses)
	}
	s.connect(s.alice, "alice", davPassword, 409)
	s.call(s.alice, "POST", "/api/v1/calendars/refresh", "", 204)
	s.disconnect(s.alice)
}

func TestCalendarsOnRealServers(t *testing.T) {
	t.Parallel()
	davtest.Each(t, "carol", func(t *testing.T, d davtest.Server) {
		s := newAccountServer(t, testBox(t))
		s.withCalendar(testBox(t), d.URL.String())
		d.MakeCalendar(t, "Scrinium API", "#aa3300", "VEVENT")
		s.connect(s.alice, d.Username, "wrong", 409)
		s.connect(s.alice, d.Username, d.Password, 200)
		for _, c := range s.calendars(s.alice).Calendars {
			if c.Name == "Scrinium API" && c.Color == "#aa3300" && !c.ReadOnly {
				return
			}
		}
		t.Error("the calendar is missing")
	})
}

func TestCalendarEditing(t *testing.T) {
	t.Parallel()
	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "Work")
	sim.Set("alice", "r", "Holidays")
	sim.SetReadOnly("alice", "r")
	s := newAccountServer(t, testBox(t))
	s.withCalendar(testBox(t), sim.URL)
	s.connect(s.alice, "alice", davPassword, 200)
	list := s.waitCalendars(s.alice, davstore.Idle, "Holidays,Work").Calendars
	readOnly, work := list[0].ID, list[1].ID

	const path, zone = "/api/v1/calendar/events", "?timeZone=Europe/Berlin"
	const times = `"times":{"allDay":false,"start":"2026-03-02T09:00","end":"2026-03-02T10:00","timeZone":"Europe/Berlin"}`
	body := func(id int64) string {
		return fmt.Sprintf(`{"calendarId":%d,"title":"One",%s,"repeat":{"unit":"day","interval":1,"count":3}}`, id, times)
	}
	created := decode[calendar.Saved](t, s.call(s.alice, "POST", path+zone, body(work), 201)).Event
	if created.Title != "One" || created.ETag == "" || !created.Repeats {
		t.Fatalf("%+v", created)
	}
	event := fmt.Sprintf("%s/%d%s", path, created.EventID, zone)
	change := func(etag, rest string) string { return fmt.Sprintf(`{"etag":%q,%s}`, etag, rest) }
	refused := func(what string, who *http.Cookie, method, body string, reason refusalReason, current bool) {
		t.Helper()
		got := decode[eventRefusal](t, s.call(who, method, event, body, 409))
		if got.Reason != reason || (got.Current != nil) != current || len(got.Error) == 0 {
			t.Errorf("%s: %+v", what, got)
		}
	}

	one := decode[calendar.Saved](t, s.call(s.alice, "PUT", event, change(created.ETag, `"key":"20260303T080000Z","only":true,"title":"Two"`), 200)).Event
	if one.Title != "Two" || one.Key != "20260303T080000Z" {
		t.Errorf("%+v", one)
	}
	refused("old version", s.alice, "PUT", change(created.ETag, `"title":"x"`), refusedChanged, true)
	refused("old version", s.alice, "DELETE", change(created.ETag, `"key":""`), refusedChanged, true)
	refused("misfits", s.alice, "PUT", change(one.ETag, `"repeat":{"unit":""}`), refusedMisfits, false)
	refused("of others", s.bob, "PUT", change(one.ETag, `"title":"x"`), refusedDeleted, false)
	refused("of others", s.bob, "DELETE", change(one.ETag, `"key":""`), refusedDeleted, false)
	s.call(s.bob, "POST", path+zone, body(work), 404)
	s.call(s.alice, "POST", path+zone, body(readOnly), 403)
	s.call(s.alice, "POST", path, body(work), 400)
	s.call(s.alice, "POST", path+zone, `{"calendarId":`+fmt.Sprint(work)+`,"title":"x"}`, 400)

	removed := decode[removedEvent](t, s.call(s.alice, "DELETE", event, change(one.ETag, `"key":""`), 200))
	s.call(s.alice, "GET", event, "", 404)
	undo := fmt.Sprintf(`{"undo":%q}`, removed.Undo)
	s.call(s.bob, "POST", path+"/undo"+zone, undo, 409)
	if back := decode[calendar.Saved](t, s.call(s.alice, "POST", path+"/undo"+zone, undo, 200)).Event; back.Title != "One" || !back.Repeats {
		t.Errorf("undo: %+v", back)
	}

	const calendars = "/api/v1/calendars"
	s.call(s.alice, "POST", calendars, `{"accountId":1,"name":"New","color":"#00aa00"}`, 204)
	s.call(s.alice, "POST", calendars, `{"accountId":1,"name":"","color":"#00aa00"}`, 400)
	list = s.waitCalendars(s.alice, davstore.Idle, "Holidays,New,Work").Calendars
	added := fmt.Sprintf("%s/%d", calendars, list[1].ID)
	s.call(s.alice, "PATCH", added, `{"name":"Newer"}`, 204)
	s.call(s.alice, "PATCH", added, `{}`, 400)
	s.call(s.bob, "PATCH", added, `{"name":"x"}`, 404)
	s.call(s.alice, "PATCH", fmt.Sprintf("%s/%d", calendars, readOnly), `{"name":"x"}`, 403)
	s.waitCalendars(s.alice, davstore.Idle, "Holidays,Newer,Work")
	s.call(s.bob, "DELETE", added, `{"name":"Newer"}`, 404)
	s.call(s.alice, "DELETE", added, `{"name":"New"}`, 400)
	s.call(s.alice, "DELETE", added, `{"name":"Newer"}`, 204)
	s.waitCalendars(s.alice, davstore.Idle, "Holidays,Work")
}
