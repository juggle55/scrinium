// Package davtest runs tests against the real CalDAV servers that
// `make services-up` starts.
package davtest

import (
	"crypto/rand"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

// Server is a running server with a user on it. Other tests use the same user
// at the same time, so the user has more calendars than one test makes.
type Server struct {
	Name     string
	URL      *url.URL
	Username string
	Password string
	home     string
}

// Each runs a test against Radicale and RustiCal. Without them it is skipped,
// unless SCRINIUM_TEST_RADICALE is set. SCRINIUM_TEST_RUSTICAL holds an app
// token of the user dev, see `make rustical-user`; without it, RustiCal is
// skipped.
func Each(t *testing.T, test func(t *testing.T, s Server)) {
	t.Run("Radicale", func(t *testing.T) {
		reachable(t, "localhost:5232", os.Getenv("SCRINIUM_TEST_RADICALE") != "")
		test(t, Server{"Radicale", address("http://localhost:5232"), "alice", "pass", "/alice/"})
	})
	t.Run("RustiCal", func(t *testing.T) {
		token := os.Getenv("SCRINIUM_TEST_RUSTICAL")
		if token == "" {
			t.Skip("SCRINIUM_TEST_RUSTICAL is not set")
		}
		reachable(t, "localhost:4000", true)
		test(t, Server{"RustiCal", address("http://localhost:4000"), "dev", token, "/caldav/principal/dev/"})
	})
}

func reachable(t *testing.T, addr string, required bool) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err == nil {
		conn.Close()
		return
	}
	if required {
		t.Fatal(err)
	}
	t.Skip("not running: ", err)
}

func address(s string) *url.URL {
	u, err := url.Parse(s)
	if err != nil {
		panic(err)
	}
	return u
}

// Do sends a request without the client that is being tested. It returns the
// status.
func (s Server) Do(t *testing.T, method, path, body string) int {
	t.Helper()
	req, err := http.NewRequest(method, s.URL.JoinPath(path).String(), strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.SetBasicAuth(s.Username, s.Password)
	req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	io.Copy(io.Discard, res.Body) //nolint:errcheck
	return res.StatusCode
}

// MakeCalendar creates a calendar for this kind of component, such as VEVENT,
// and removes it after the test. It returns the path.
func (s Server) MakeCalendar(t *testing.T, name, color, component string) string {
	t.Helper()
	path := s.home + strings.ToLower(rand.Text()) + "/"
	status := s.Do(t, "MKCALENDAR", path, `<?xml version="1.0" encoding="utf-8"?>
<C:mkcalendar xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav" xmlns:A="http://apple.com/ns/ical/"><D:set><D:prop>
<D:displayname>`+name+`</D:displayname><A:calendar-color>`+color+`</A:calendar-color>
<C:supported-calendar-component-set><C:comp name="`+component+`"/></C:supported-calendar-component-set>
</D:prop></D:set></C:mkcalendar>`)
	if status != http.StatusCreated {
		t.Fatalf("MKCALENDAR %s: status %d", path, status)
	}
	t.Cleanup(func() { s.Do(t, "DELETE", path, "") })
	return path
}
