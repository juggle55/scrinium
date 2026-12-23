package server

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/secrets"
)

const davPassword = "mail-password-dav" // call checks that nothing like it comes back

// davSim is a server where every user has the calendars in list, by path.
type davSim struct {
	*httptest.Server
	list   atomic.Pointer[map[string]string]
	during atomic.Pointer[func()] // runs before the calendars are returned
}

func newDAVSim(t *testing.T) *davSim {
	t.Helper()
	d := &davSim{}
	d.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, _ := r.BasicAuth()
		if pass != davPassword {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		body := `<response><href>/</href><propstat><prop><current-user-principal><href>/p/</href></current-user-principal>
			<C:calendar-home-set><href>/c/` + user + `/</href></C:calendar-home-set></prop><status>HTTP/1.1 200 OK</status></propstat></response>`
		if strings.HasPrefix(r.URL.Path, "/c/") {
			if f := d.during.Swap(nil); f != nil {
				(*f)()
			}
			body = ""
			for path, name := range *d.list.Load() {
				body += `<response><href>` + r.URL.Path + path + `/</href><propstat><prop><resourcetype><C:calendar/></resourcetype><displayname>` +
					name + `</displayname></prop><status>HTTP/1.1 200 OK</status></propstat></response>`
			}
		}
		w.WriteHeader(http.StatusMultiStatus)
		w.Write([]byte(`<multistatus xmlns="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav">` + body + `</multistatus>`)) //nolint:errcheck
	}))
	t.Cleanup(d.Close)
	return d
}

func (d *davSim) set(calendars map[string]string) { d.list.Store(&calendars) }

func (s *accountServer) withCalendar(box *secrets.Box, address string) {
	s.t.Helper()
	var u *url.URL
	if address != "" {
		var err error
		if u, err = url.Parse(address); err != nil {
			s.t.Fatal(err)
		}
	}
	s.opts.Calendar = calendar.NewStore(s.db, box, u)
	s.h = New(s.opts)
}

func names(list []calendar.Calendar) string {
	var out []string
	for _, c := range list {
		out = append(out, c.Name)
	}
	return strings.Join(out, ",")
}

func davLogin(username, password string) string {
	return `{"username":"` + username + `","password":"` + password + `"}`
}

func TestCalendarLogin(t *testing.T) {
	var logged bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(previous)

	sim := newDAVSim(t)
	sim.set(map[string]string{"a": "Work", "b": "Home"})
	s := newAccountServer(t, testBox(t))
	s.withCalendar(testBox(t), sim.URL)
	const account, calendars, refresh = "/api/v1/dav/account", "/api/v1/calendars", "/api/v1/calendars/refresh"
	list := func(who *http.Cookie) []calendar.Calendar {
		t.Helper()
		return decode[[]calendar.Calendar](t, s.call(who, "GET", calendars, "", 200))
	}
	login := func(who *http.Cookie) calendar.Account {
		t.Helper()
		return decode[calendar.Account](t, s.call(who, "GET", account, "", 200))
	}

	if a := login(s.alice); !a.Configured || a.Username != "" {
		t.Errorf("before the login: %+v", a)
	}
	if body := s.call(s.alice, "GET", calendars, "", 200).Body.String(); body != "[]\n" {
		t.Errorf("empty list = %q, want []", body)
	}
	s.call(s.alice, "POST", refresh, "", 409)

	// A login that fails stores nothing.
	for body, want := range map[string]int{
		davLogin("alice", "mail-password-wrong"): 409, davLogin("", davPassword): 400, davLogin("alice", ""): 400,
		davLogin("a:b", davPassword): 400, davLogin("alice", `a\nb`): 400, "{": 400,
	} {
		s.call(s.alice, "PUT", account, body, want)
	}
	if a := login(s.alice); a.Username != "" {
		t.Errorf("a refused login was stored: %+v", a)
	}

	s.call(s.alice, "PUT", account, davLogin(" alice ", davPassword), 200)
	if a := login(s.alice); a.Username != "alice" || a.NeedsPassword {
		t.Errorf("after the login: %+v", a)
	}
	first := list(s.alice)
	if names(first) != "Home,Work" {
		t.Fatalf("calendars = %+v", first)
	}
	var sealed []byte
	if err := s.db.QueryRow(`SELECT password_enc FROM dav_accounts`).Scan(&sealed); err != nil || bytes.Contains(sealed, []byte(davPassword)) {
		t.Errorf("password is not stored encrypted (%v)", err)
	}
	if _, err := testBox(t).Open(sealed, "account:1:secret"); err == nil {
		t.Error("the password can be used as a mail password")
	}

	// Bob sees nothing of it.
	if a := login(s.bob); a.Username != "" || len(list(s.bob)) != 0 {
		t.Errorf("bob sees %+v", a)
	}
	s.call(s.bob, "DELETE", account, "", 204)
	s.call(s.bob, "POST", refresh, "", 409)

	// A calendar that stays keeps its id, a new one gets a new id.
	sim.set(map[string]string{"b": "House", "c": "New"})
	next := decode[[]calendar.Calendar](t, s.call(s.alice, "POST", refresh, "", 200))
	if names(next) != "House,New" || next[0].ID != first[0].ID || next[1].ID <= first[1].ID {
		t.Errorf("before %+v, after %+v", first, next)
	}

	// Entering a wrong password keeps the old login.
	s.call(s.alice, "PUT", account, davLogin("alice", "mail-password-wrong"), 409)
	s.call(s.alice, "POST", refresh, "", 200)

	// Another user on the server has other calendars.
	s.call(s.alice, "PUT", account, davLogin("carol", davPassword), 200)
	if other := list(s.alice); names(other) != "House,New" || other[0].ID <= next[1].ID {
		t.Errorf("calendars of the other user: %+v", other)
	}

	// Removing the login while the server answers must not bring anything back.
	remove := func() { s.call(s.alice, "DELETE", account, "", 204) }
	sim.during.Store(&remove)
	s.call(s.alice, "POST", refresh, "", 409)
	if a := login(s.alice); a.Username != "" || len(list(s.alice)) != 0 {
		t.Errorf("after removing: %+v", a)
	}

	sim.Close()
	s.call(s.alice, "PUT", account, davLogin("alice", davPassword), 409)
	if strings.Contains(logged.String(), "mail-password") {
		t.Error("the log contains a password")
	}
}

func TestCalendarNotUsable(t *testing.T) {
	sim := newDAVSim(t)
	sim.set(map[string]string{"a": "Work"})
	s := newAccountServer(t, testBox(t))
	s.withCalendar(testBox(t), sim.URL)
	s.call(s.alice, "PUT", "/api/v1/dav/account", davLogin("alice", davPassword), 200)

	key := make([]byte, 32)
	key[0] = 1
	otherBox, err := secrets.New(key)
	if err != nil {
		t.Fatal(err)
	}
	s.withCalendar(otherBox, sim.URL)
	if a := decode[calendar.Account](t, s.call(s.alice, "GET", "/api/v1/dav/account", "", 200)); !a.NeedsPassword {
		t.Errorf("with another key: %+v", a)
	}
	s.call(s.alice, "POST", "/api/v1/calendars/refresh", "", 409)

	// Without a server, the login can still be removed.
	s.withCalendar(testBox(t), "")
	if a := decode[calendar.Account](t, s.call(s.alice, "GET", "/api/v1/dav/account", "", 200)); a.Configured {
		t.Errorf("without a server: %+v", a)
	}
	s.call(s.alice, "PUT", "/api/v1/dav/account", davLogin("alice", davPassword), 409)
	s.call(s.alice, "POST", "/api/v1/calendars/refresh", "", 409)
	s.call(s.alice, "DELETE", "/api/v1/dav/account", "", 204)
}

func TestCalendarsOnRealServers(t *testing.T) {
	davtest.Each(t, func(t *testing.T, d davtest.Server) {
		s := newAccountServer(t, testBox(t))
		s.withCalendar(testBox(t), d.URL.String())
		d.MakeCalendar(t, "Scrinium API", "#aa3300", "VEVENT")
		s.call(s.alice, "PUT", "/api/v1/dav/account", davLogin(d.Username, "wrong"), 409)
		s.call(s.alice, "PUT", "/api/v1/dav/account", davLogin(d.Username, d.Password), 200)
		for _, c := range decode[[]calendar.Calendar](t, s.call(s.alice, "GET", "/api/v1/calendars", "", 200)) {
			if c.Name == "Scrinium API" && c.Color == "#aa3300" && !c.ReadOnly {
				return
			}
		}
		t.Error("the calendar is missing")
	})
}
