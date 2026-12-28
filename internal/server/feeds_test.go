package server

import (
	"crypto/x509"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/calendar/feeds"
	"github.com/juggle55/scrinium/internal/dav/davtest"
)

// TestCalendarsFromAnAddress is about a user without a login, who also shares such a calendar.
func TestCalendarsFromAnAddress(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	s.withCalendar(testBox(t), "")
	private := strings.Replace(davtest.Event("2", "20260303T090000Z", "Secret party", "DTEND:20260303T100000Z"), "SUMMARY", "CLASS:PRIVATE\r\nSUMMARY", 1)
	remote := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, davtest.Event("1", "20260302T090000Z", "Holidays", "DTEND:20260302T100000Z"), private)
	}))
	defer remote.Close()
	roots := x509.NewCertPool()
	roots.AddCert(remote.Certificate())
	s.opts.Feeds = feeds.New(s.opts.DAV, testBox(t), s.opts.Events, feeds.Options{Allowed: func(netip.Addr) bool { return true }, Roots: roots})
	s.h = New(s.opts)

	const path = "/api/v1/calendars/subscriptions"
	p := decode[feeds.Preview](t, s.call(s.alice, "POST", path+"/look", fmt.Sprintf(`{"address":%q}`, remote.URL), 200))
	if p.Events != 2 || p.Name != "127.0.0.1" {
		t.Errorf("%+v", p)
	}
	s.call(s.alice, "POST", path+"/look", `{"address":"http://example.org/"}`, 400)
	s.call(s.alice, "POST", path, fmt.Sprintf(`{"address":%q,"name":"","color":"#112233"}`, remote.URL), 400)
	s.call(s.alice, "POST", path, fmt.Sprintf(`{"address":%q,"name":"Free","color":"#112233"}`, remote.URL), 204)
	list := s.calendars(s.alice)
	if len(list.Calendars) != 1 || len(list.Statuses) != 0 || list.Calendars[0].Subscription == nil {
		t.Fatalf("%+v", list)
	}
	id := list.Calendars[0].ID
	one := fmt.Sprint(path, "/", id)
	s.call(s.alice, "PATCH", one, `{"name":"Holidays","remind":true}`, 204)
	s.call(s.alice, "PATCH", fmt.Sprint("/api/v1/calendars/", id), `{"hidden":true}`, 204)
	if c := s.calendars(s.alice).Calendars[0]; c.Name != "Holidays" || !c.Hidden || !c.Subscription.Remind {
		t.Errorf("%+v", c)
	}
	// It goes to no server, so it is not one of those either.
	s.call(s.alice, "PATCH", fmt.Sprint("/api/v1/calendars/", id), `{"name":"x"}`, 403)
	s.call(s.alice, "DELETE", fmt.Sprint("/api/v1/calendars/", id), `{"name":"Holidays"}`, 403)
	s.call(s.alice, "POST", "/api/v1/calendar/events"+inZone, fmt.Sprintf(`{"calendarId":%d,%s}`, id, times), 403)

	s.call(s.alice, "PUT", fmt.Sprintf("/api/v1/shares/calendar/%d/2", id), `{"permission":"write"}`, 403)
	s.call(s.alice, "PUT", fmt.Sprintf("/api/v1/shares/calendar/%d/2", id), `{"permission":"read"}`, 204)
	got := (&sharedDAV{accountServer: s}).march(s.bob, id)
	if len(got) != 2 || got[0].Title != "Holidays" || !got[1].Busy || got[1].Title != "" {
		t.Errorf("bob sees %+v", got)
	}
	if body := s.call(s.bob, "GET", "/api/v1/calendars", "", 200).Body.String(); strings.Contains(body, "127.0.0.1") || strings.Contains(body, "subscription") {
		t.Errorf("bob learns where it is from: %s", body)
	}
	s.call(s.bob, "PATCH", one, `{"name":"x"}`, 403)
	s.call(s.bob, "DELETE", one, "", 403)
	s.call(s.alice, "DELETE", one, "", 204)
	if n := len(s.calendars(s.alice).Calendars) + len(s.received(s.bob)); n != 0 {
		t.Errorf("%d are left", n)
	}
}

func TestBirthdaySettings(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	s.withCalendar(testBox(t), "")
	const path = "/api/v1/calendars/birthdays"
	s.call(s.alice, "PATCH", path, `{"shown":true,"remind":"dayBefore"}`, 204)
	s.call(s.alice, "PATCH", path, `{"hidden":true}`, 204)
	list := s.calendars(s.alice)
	if want := (calendar.BirthdaySettings{Shown: true, Hidden: true, Remind: calendar.TheDayBefore}); list.Birthdays != want || len(list.Calendars) != 1 || !list.Calendars[0].Birthdays || !list.Calendars[0].Hidden {
		t.Errorf("%+v", list)
	}
	s.call(s.alice, "PATCH", path, `{"remind":"never"}`, 400)
	if list := s.calendars(s.bob); len(list.Calendars) != 0 || list.Birthdays.Shown {
		t.Errorf("bob: %+v", list)
	}
}
