package dav

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/dav/davtest"
)

const password = "dav-password-1"

func testClient(t *testing.T, base string) *Client {
	t.Helper()
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	return New(u, "alice", password)
}

func (c *Client) all() ([]Collection, error) {
	homes, err := c.Homes(context.Background(), Calendars)
	if err != nil {
		return nil, err
	}
	return c.Collections(context.Background(), Calendars, homes)
}

func kindOf(err error) Kind {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return -1
}

func multistatus(responses string) string {
	return `<?xml version="1.0"?><multistatus xmlns="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav" xmlns:I="http://apple.com/ns/ical/">` + responses + `</multistatus>`
}

func propstat(href, status, props string) string {
	return `<response><href>` + href + `</href><propstat><prop>` + props + `</prop><status>HTTP/1.1 ` + status + `</status></propstat></response>`
}

// simulate starts a server that answers each path with a multistatus.
func simulate(t *testing.T, answers map[string]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, pass, _ := r.BasicAuth(); pass != password {
			t.Errorf("%s %s without the password", r.Method, r.URL.Path)
		}
		body, ok := answers[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if to, ok := strings.CutPrefix(body, "-> "); ok {
			w.Header().Set("Location", to)
			w.WriteHeader(http.StatusMovedPermanently)
			return
		}
		if r.Method != "PROPFIND" {
			t.Errorf("%s %s, want PROPFIND", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusMultiStatus)
		w.Write([]byte(body)) //nolint:errcheck
	}))
	t.Cleanup(srv.Close)
	return srv
}

const (
	toPrincipal = `<current-user-principal><href>/p/alice/</href></current-user-principal>`
	toHome      = `<C:calendar-home-set><href>/c/alice/</href></C:calendar-home-set>`
)

func TestCalendars(t *testing.T) {
	calendar := `<resourcetype><collection/><C:calendar/></resourcetype>`
	srv := simulate(t, map[string]string{
		"/.well-known/caldav": "-> /dav/",
		"/dav/":               multistatus(propstat("/dav/", "200 OK", toPrincipal)),
		"/p/alice/":           multistatus(propstat("/p/alice/", "200 OK", toHome)),
		"/c/alice/": multistatus(
			propstat("/c/alice/", "200 OK", `<resourcetype><collection/></resourcetype>`) +
				// A property the server does not have comes with a status of its own.
				`<response><href>/c/alice/work%20days/</href>
					<propstat><prop>` + calendar + `<displayname> Work
						days </displayname><I:calendar-color>#FF00AA80</I:calendar-color></prop><status>HTTP/1.1 200 OK</status></propstat>
					<propstat><prop><current-user-privilege-set/></prop><status>HTTP/1.1 404 Not Found</status></propstat></response>` +
				propstat("/c/alice/caf%C3%A9/", "200 OK", calendar+`<I:calendar-color>red; x</I:calendar-color>
					<current-user-privilege-set><privilege><read/></privilege></current-user-privilege-set>`) +
				propstat("/c/alice/shared/", "200 OK", calendar+`<displayname>Shared</displayname>
					<current-user-privilege-set><privilege><read/></privilege><privilege><write-content/></privilege></current-user-privilege-set>`) +
				propstat("/c/alice/tasks/", "200 OK", calendar+`<C:supported-calendar-component-set><C:comp name="VTODO"/></C:supported-calendar-component-set>`) +
				propstat("/c/alice/people/", "200 OK", `<resourcetype><collection/><addressbook xmlns="urn:ietf:params:xml:ns:carddav"/></resourcetype>`) +
				propstat("/c/alice/broken/", "403 Forbidden", calendar)),
	})
	got, err := testClient(t, srv.URL).all()
	if err != nil {
		t.Fatal(err)
	}
	want := []Collection{
		{Path: "/c/alice/work%20days/", Name: "Work days", Color: "#ff00aa80", Events: true, Tasks: true},
		{Path: "/c/alice/caf%C3%A9/", Name: "café", ReadOnly: true, Events: true, Tasks: true},
		{Path: "/c/alice/shared/", Name: "Shared", Events: true, Tasks: true},
		{Path: "/c/alice/tasks/", Name: "tasks", Tasks: true},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
}

func TestDiscoveryStarts(t *testing.T) {
	rest := map[string]string{
		"/p/alice/": multistatus(propstat("/p/alice/", "200 OK", toHome)),
		"/c/alice/": multistatus(""),
	}
	here := multistatus(propstat("/", "200 OK", toPrincipal))
	for _, tt := range []struct {
		name, path string
		answers    map[string]string
	}{
		{"no well-known address", "/", map[string]string{"/": here}},
		{"a path comes first", "/dav/", map[string]string{"/dav/": here, "/.well-known/caldav": multistatus(propstat("/", "200 OK", `<current-user-principal><href>/wrong/</href></current-user-principal>`))}},
		{"a path that is no principal", "/dav/", map[string]string{"/.well-known/caldav": here}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for k, v := range rest {
				tt.answers[k] = v
			}
			if _, err := testClient(t, simulate(t, tt.answers).URL+tt.path).all(); err != nil {
				t.Error(err)
			}
		})
	}
}

// The password must not reach another server, wherever its address comes from.
func TestOtherServers(t *testing.T) {
	var visits atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { visits.Add(1) }))
	defer other.Close()

	for name, evil := range map[string]string{
		"port": other.URL + "/x/", "network path": strings.TrimPrefix(other.URL, "http:") + "/x/", "scheme": "https://127.0.0.1/x/",
		"user": "http://127.0.0.1@evil.example/x/", "file": "file:///etc/passwd",
	} {
		for where, answers := range map[string]map[string]string{
			"redirect":  {"/.well-known/caldav": "-> " + evil, "/": "-> " + evil},
			"principal": {"/.well-known/caldav": multistatus(propstat("/", "200 OK", strings.Replace(toPrincipal, "/p/alice/", evil, 1)))},
			"home": {"/.well-known/caldav": multistatus(propstat("/", "200 OK", toPrincipal)),
				"/p/alice/": multistatus(propstat("/", "200 OK", strings.Replace(toHome, "/c/alice/", evil, 1)))},
			"calendar": {"/.well-known/caldav": multistatus(propstat("/", "200 OK", toPrincipal)),
				"/p/alice/": multistatus(propstat("/", "200 OK", toHome)),
				"/c/alice/": multistatus(propstat(evil, "200 OK", ""))},
		} {
			t.Run(where+" "+name, func(t *testing.T) {
				_, err := testClient(t, simulate(t, answers).URL).all()
				if kindOf(err) != Foreign {
					t.Errorf("err = %v, want Foreign", err)
				}
			})
		}
	}
	if n := visits.Load(); n > 0 {
		t.Errorf("the other server got %d requests", n)
	}
}

func TestErrors(t *testing.T) {
	status := func(code int) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { http.Error(w, password, code) }
	}
	body := func(s string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(207); w.Write([]byte(s)) } //nolint:errcheck
	}
	wait := func(r *http.Request) {
		io.Copy(io.Discard, r.Body) //nolint:errcheck // before that, a lost client goes unnoticed
		<-r.Context().Done()
	}
	for _, tt := range []struct {
		name    string
		handler http.HandlerFunc
		want    Kind
	}{
		{"wrong password", status(401), Login},
		{"not found", status(404), NotDAV},
		{"broken server", status(500), Status},
		{"web page", body("<html><body>hello</body></html>"), NotDAV},
		{"broken XML", body(`<multistatus xmlns="DAV:"><response>`), NotDAV},
		{"own entities", body(`<!DOCTYPE m [<!ENTITY a "aaaa">]><multistatus xmlns="DAV:"><response><href>&a;</href></response></multistatus>`), NotDAV},
		{"nobody logged in", body(multistatus(propstat("/", "200 OK", `<current-user-principal><unauthenticated/></current-user-principal>`))), NotDAV},
		{"redirect loop", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Location", r.URL.Path)
			w.WriteHeader(308)
		}, NotDAV},
		{"endless answer", func(w http.ResponseWriter, r *http.Request) {
			for r.Context().Err() == nil {
				w.Write(make([]byte, 64<<10)) //nolint:errcheck
			}
		}, TooLarge},
		{"no answer", func(_ http.ResponseWriter, r *http.Request) { wait(r) }, Unreachable},
		{"answer never ends", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(207)
			w.(http.Flusher).Flush()
			wait(r)
		}, Unreachable},
	} {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(tt.handler)
			defer srv.Close()
			c := testClient(t, srv.URL)
			c.http.Timeout, c.maxAnswer = time.Second, 1<<20
			_, err := c.all()
			if kindOf(err) != tt.want {
				t.Errorf("err = %v (kind %d), want kind %d", err, kindOf(err), tt.want)
			}
			for e := err; e != nil; e = errors.Unwrap(e) {
				if strings.Contains(e.Error(), password) {
					t.Errorf("the error contains the password: %v", e)
				}
			}
		})
	}

	srv := httptest.NewServer(nil)
	srv.Close()
	if _, err := testClient(t, srv.URL).all(); kindOf(err) != Unreachable {
		t.Errorf("nobody listens: %v", err)
	}
}

func TestPatient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(300 * time.Millisecond)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()
	c := testClient(t, srv.URL)
	c.http.Timeout = 50 * time.Millisecond
	if _, err := c.all(); kindOf(err) != Unreachable {
		t.Errorf("a slow answer: %v", err)
	}
	if _, err := c.Patient().all(); kindOf(err) != Login {
		t.Errorf("with patience: %v", err)
	}
}

func TestQuestion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) }))
	defer srv.Close()
	c := testClient(t, srv.URL)
	_, _, changes := c.Changes(t.Context(), "/private/", "secret")
	_, one := c.Multiget(t.Context(), Calendars, "/private/", []string{"/private/secret.ics"})
	_, list := c.List(t.Context(), "/private/")
	for want, err := range map[string]error{
		"REPORT sync-collection: status 500": changes, "REPORT calendar-multiget: status 500": one, "PROPFIND getetag: status 500": list,
	} {
		var failed *Error
		if !errors.As(err, &failed) || failed.Err.Error() != want || strings.Contains(failed.Message.String(), "REPORT") {
			t.Errorf("%v, want %q", err, want)
		}
	}
}

func TestRealCalendars(t *testing.T) {
	davtest.Each(t, "alice", func(t *testing.T, s davtest.Server) {
		events := s.MakeCalendar(t, "Büro &amp; Privat", "#aa3300ff", "VEVENT")
		tasks := s.MakeCalendar(t, "Tasks", "#aa3300", "VTODO")
		list, err := New(s.URL, s.Username, s.Password).all()
		if err != nil {
			t.Fatal(err)
		}
		found, foundTasks := false, false
		for _, c := range list {
			if strings.Trim(c.Path, "/") == strings.Trim(tasks, "/") {
				if foundTasks = true; c.Events || !c.Tasks {
					t.Errorf("a list of tasks is %+v", c)
				}
			}
			if strings.Trim(c.Path, "/") == strings.Trim(events, "/") {
				found = true
				if c.Name != "Büro & Privat" || c.Color != "#aa3300ff" || c.ReadOnly || !c.Events || c.Tasks {
					t.Errorf("got %+v", c)
				}
			}
		}
		if !found || !foundTasks {
			t.Errorf("%s or %s is missing in %v", events, tasks, list)
		}

		if _, err := New(s.URL, s.Username, "wrong").all(); kindOf(err) != Login {
			t.Errorf("wrong password: %v", err)
		}
	})
}

func TestRealObjects(t *testing.T) {
	const first = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Scrinium//Test//EN\r\nBEGIN:VEVENT\r\nUID:one\r\n" +
		"DTSTAMP:20260101T000000Z\r\nDTSTART:20260102T090000Z\r\nDTEND:20260102T100000Z\r\nSUMMARY:First\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
	davtest.Each(t, "alice", func(t *testing.T, s davtest.Server) {
		ctx := context.Background()
		c := New(s.URL, s.Username, s.Password)
		calendar := s.MakeCalendar(t, "Objects", "#aa3300", "VEVENT")
		path := calendar + "one.ics"
		if _, err := c.Put(ctx, path, "text/calendar; charset=utf-8", []byte(first), ""); err != nil {
			t.Fatal(err)
		}
		if _, err := c.Put(ctx, path, "text/calendar; charset=utf-8", []byte(first), ""); !HasStatus(err, 412) {
			t.Errorf("creating it twice: %v", err)
		}
		data, etag, err := c.Get(ctx, path)
		if err != nil || !strings.Contains(string(data), "SUMMARY:First") || etag == "" {
			t.Fatalf("%q %s %v", data, etag, err)
		}

		body := xmlHeader + `<C:calendar-multiget ` + namespaces + `><D:prop><D:getetag/></D:prop><D:href>` + path + `</D:href><D:href>` +
			calendar + `none.ics</D:href></C:calendar-multiget>`
		responses, _, err := c.Report(ctx, calendar, 1, body)
		missing := map[string]bool{}
		for _, r := range responses {
			missing[r.Path] = r.Status == 404
		}
		if err != nil || len(responses) != 2 || missing[path] || !missing[calendar+"none.ics"] {
			t.Errorf("multiget: %+v %v", responses, err)
		}

		second := strings.Replace(first, "First", "Second", 1)
		if _, err := c.Put(ctx, path, "text/calendar; charset=utf-8", []byte(second), etag); err != nil {
			t.Fatal(err)
		}
		if err := c.Delete(ctx, path, etag); !HasStatus(err, 412) {
			t.Errorf("deleting with an old ETag: %v", err)
		}
		if _, etag, err = c.Get(ctx, path); err != nil {
			t.Fatal(err)
		}
		if err := c.Delete(ctx, path, etag); err != nil {
			t.Error(err)
		}
		if _, _, err := c.Get(ctx, path); !HasStatus(err, 404) {
			t.Errorf("after deleting: %v", err)
		}
	})
}

func TestRealCalendarChanges(t *testing.T) {
	davtest.Each(t, "alice", func(t *testing.T, s davtest.Server) {
		ctx := context.Background()
		c := New(s.URL, s.Username, s.Password)
		homes, err := c.Homes(ctx, Calendars)
		if err != nil {
			t.Fatal(err)
		}
		path := NewPath(homes[0], "/")
		if err := c.MakeCalendar(ctx, path, "A & <b> ü", "#aa3300", "VEVENT"); err != nil {
			t.Fatal(err)
		}
		look := func() (name, color string) {
			list, err := c.Collections(ctx, Calendars, homes)
			if err != nil {
				t.Fatal(err)
			}
			for _, found := range list {
				if same(found.Path, path) {
					return found.Name, found.Color
				}
			}
			return "", ""
		}
		if name, color := look(); name != "A & <b> ü" || color != "#aa3300" {
			t.Errorf("created: %q %q", name, color)
		}
		color := "#00ff00"
		if err := c.SetLook(ctx, path, nil, &color); err != nil {
			t.Error(err)
		}
		if name, color := look(); name != "A & <b> ü" || color != "#00ff00" {
			t.Errorf("other colour: %q %q", name, color)
		}
		other := "C"
		if err := c.SetLook(ctx, path, &other, nil); err != nil {
			t.Error(err)
		}
		if name, color := look(); name != "C" || color != "#00ff00" {
			t.Errorf("other name: %q %q", name, color)
		}

		// A proxy may have made the ETag weak.
		object := NewPath(path, ".ics")
		if _, err := c.Put(ctx, object, "text/calendar", []byte(davtest.Event("one", "20260302T090000Z", "One")), ""); err != nil {
			t.Fatal(err)
		}
		_, etag, err := c.Get(ctx, object)
		if err != nil || !SameETag(etag, "W/"+etag) || SameETag("", "") {
			t.Fatalf("%q %v", etag, err)
		}
		if err := c.Delete(ctx, object, "W/"+etag); err != nil {
			t.Errorf("weak ETag: %v", err)
		}

		if err := c.DeleteCollection(ctx, path); err != nil {
			t.Error(err)
		}
		if name, _ := look(); name != "" {
			t.Error("the calendar is still there")
		}
	})
}

func TestRefusedLook(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusMultiStatus)
		io.WriteString(w, multistatus(propstat("/c/", "403 Forbidden", "<I:calendar-color/>"))) //nolint:errcheck
	}))
	defer srv.Close()
	color := "#00ff00"
	if err := testClient(t, srv.URL).SetLook(context.Background(), "/c/", nil, &color); !errors.Is(err, ErrRefused) {
		t.Error(err)
	}
}
