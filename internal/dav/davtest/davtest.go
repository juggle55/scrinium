// Package davtest runs tests against the real CalDAV and CardDAV servers that
// `make services-up` starts.
package davtest

import (
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// Server is a running server with a user on it, who can have more calendars than
// one test makes.
type Server struct {
	Name     string
	URL      *url.URL
	Username string
	Password string
	home     string // of calendars
	books    string // of address books
}

// Each runs a test against Radicale and RustiCal. Without them it is skipped,
// unless SCRINIUM_TEST_RADICALE is set. SCRINIUM_TEST_RUSTICAL holds an app
// token of the user dev, see `make rustical-user`; without it, RustiCal is
// skipped.
//
// Each package needs its own user on Radicale, which answers with status 500 if
// a calendar is deleted while it lists the calendars of the user.
func Each(t *testing.T, radicaleUser string, test func(t *testing.T, s Server)) {
	t.Run("Radicale", func(t *testing.T) {
		reachable(t, "localhost:5232", os.Getenv("SCRINIUM_TEST_RADICALE") != "")
		test(t, Server{"Radicale", address("http://localhost:5232"), radicaleUser, "pass", "/" + radicaleUser + "/", "/" + radicaleUser + "/"})
	})
	t.Run("RustiCal", func(t *testing.T) {
		token := os.Getenv("SCRINIUM_TEST_RUSTICAL")
		if token == "" {
			t.Skip("SCRINIUM_TEST_RUSTICAL is not set")
		}
		reachable(t, "localhost:4000", true)
		alone(t)
		test(t, Server{"RustiCal", address("http://localhost:4000"), "dev", token, "/caldav/principal/dev/", "/carddav/principal/dev/"})
	})
}

// Both runs a test that needs both servers at once, under the same conditions as Each.
func Both(t *testing.T, radicaleUser string, test func(t *testing.T, radicale, rustical Server)) {
	t.Helper()
	Each(t, radicaleUser, func(t *testing.T, s Server) {
		if s.Name != "RustiCal" {
			return
		}
		reachable(t, "localhost:5232", os.Getenv("SCRINIUM_TEST_RADICALE") != "")
		test(t, Server{"Radicale", address("http://localhost:5232"), radicaleUser, "pass", "/" + radicaleUser + "/", "/" + radicaleUser + "/"}, s)
	})
}

// alone waits until no other test uses RustiCal. There is only one user for all
// packages, which go test runs at the same time, and what one test creates
// would be in the way of another: an import, for example, looks for contacts in
// all address books. The lock ends after the test has cleaned up, or crashed.
func alone(t *testing.T) {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(os.TempDir(), "scrinium-test-rustical.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	for {
		if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != syscall.EINTR {
			break
		}
	}
	if err != nil {
		t.Fatal(err)
	}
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
	if method == "PUT" {
		req.Header.Set("Content-Type", "text/calendar; charset=utf-8")
		if strings.HasPrefix(body, "BEGIN:VCARD") {
			req.Header.Set("Content-Type", "text/vcard; charset=utf-8")
		}
	}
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

// MakeAddressBook creates an address book and removes it after the test. It
// returns the path.
func (s Server) MakeAddressBook(t *testing.T, name string) string {
	t.Helper()
	path := s.books + strings.ToLower(rand.Text()) + "/"
	status := s.Do(t, "MKCOL", path, `<?xml version="1.0" encoding="utf-8"?>
<D:mkcol xmlns:D="DAV:" xmlns:R="urn:ietf:params:xml:ns:carddav"><D:set><D:prop>
<D:resourcetype><D:collection/><R:addressbook/></D:resourcetype><D:displayname>`+name+`</D:displayname>
</D:prop></D:set></D:mkcol>`)
	if status != http.StatusCreated {
		t.Fatalf("MKCOL %s: status %d", path, status)
	}
	t.Cleanup(func() { s.Do(t, "DELETE", path, "") })
	return path
}

// MakeFullCalendar creates a calendar with n events in March 2026.
func (s Server) MakeFullCalendar(t *testing.T, n int) {
	t.Helper()
	path := s.MakeCalendar(t, "Many", "#aa3300", "VEVENT")
	start := time.Now()
	defer func() { t.Logf("%s: %d events stored in %s", s.Name, n, time.Since(start)) }()
	if s.Name == "Radicale" {
		// It needs more than a minute for that many single events, but also
		// takes a whole calendar at once, which is not standard CalDAV.
		var b strings.Builder
		b.WriteString("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Scrinium//Test//EN\r\n")
		for i := range n {
			fmt.Fprintf(&b, "BEGIN:VEVENT\r\nUID:m%d\r\nDTSTAMP:20260101T000000Z\r\nDTSTART:20260302T090000Z\r\nSUMMARY:m%d\r\nEND:VEVENT\r\n", i, i)
		}
		b.WriteString("END:VCALENDAR\r\n")
		if status := s.Do(t, "PUT", path, b.String()); status != http.StatusCreated {
			t.Fatalf("PUT %s: status %d", path, status)
		}
		return
	}
	var wg sync.WaitGroup
	for worker := range 8 {
		wg.Go(func() {
			for i := worker; i < n; i += 8 {
				name := fmt.Sprintf("m%d", i)
				if status := s.Do(t, "PUT", path+name+".ics", Event(name, "20260302T090000Z", name)); status != http.StatusCreated {
					t.Errorf("PUT %s: status %d", name, status)
					return
				}
			}
		})
	}
	wg.Wait()
}
