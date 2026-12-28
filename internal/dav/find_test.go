package dav

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

// finder asks a made-up name server, and trusts the test servers.
func finder(records map[string][]*net.SRV, texts map[string][]string, client *http.Client) *Finder {
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Finder{HTTP: client,
		LookupSRV: func(_ context.Context, service, proto, name string) (string, []*net.SRV, error) {
			if list := records["_"+service+"._"+proto+"."+name]; list != nil {
				return "", list, nil
			}
			return "", nil, errors.New("no such record")
		},
		LookupTXT: func(_ context.Context, name string) ([]string, error) { return texts[name], nil },
	}
}

// The name server says it all, as those of real providers do.
func TestFindBySRV(t *testing.T) {
	t.Parallel()
	f := finder(map[string][]*net.SRV{
		"_caldavs._tcp.two.test":   {{Target: "caldav.two.test.", Port: 443}},
		"_carddavs._tcp.two.test":  {{Target: "CardDAV.two.test.", Port: 8843}},
		"_caldavs._tcp.path.test":  {{Target: "dav.path.test.", Port: 443}},
		"_carddavs._tcp.path.test": {{Target: ".", Port: 0}}, // there are no contacts
	}, map[string][]string{"_caldavs._tcp.path.test": {"other=1", "path=/dav/users/"}}, &http.Client{Transport: noNetwork{}})
	for domain, want := range map[string][2]string{
		"two.test":     {"https://caldav.two.test/", "https://carddav.two.test:8843/"},
		"path.test":    {"https://dav.path.test/dav/users/", ""},
		"nothing.test": {"", ""},
	} {
		if calendars, contacts := f.Find(t.Context(), domain); calendars != want[0] || contacts != want[1] {
			t.Errorf("%s: %q and %q", domain, calendars, contacts)
		}
	}
}

type noNetwork struct{}

func (noNetwork) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("not in this test")
}

// Without records, the web server of the domain knows. Nothing here has a password to give away.
func TestFindByWellKnown(t *testing.T) {
	t.Parallel()
	var plain atomic.Int32
	insecure := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { plain.Add(1) }))
	defer insecure.Close()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Method != "PROPFIND" {
			t.Errorf("%s %s with %q", r.Method, r.URL, r.Header.Get("Authorization"))
		}
		switch r.URL.Path {
		case "/.well-known/caldav":
			http.Redirect(w, r, "/login?x=1", http.StatusFound)
		case "/login":
			http.Redirect(w, r, "/dav/calendars/", http.StatusPermanentRedirect)
		case "/dav/calendars/":
			w.Header().Set("WWW-Authenticate", `Basic realm="x"`)
			w.WriteHeader(http.StatusUnauthorized)
		case "/.well-known/carddav":
			w.Header().Set("Location", insecure.URL)
			w.WriteHeader(http.StatusFound)
		}
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	if calendars, contacts := finder(nil, nil, srv.Client()).Find(t.Context(), u.Host); calendars != srv.URL+"/dav/calendars/" || contacts != "" {
		t.Errorf("%q and %q", calendars, contacts)
	}
	if plain.Load() != 0 {
		t.Error("it went on without encryption")
	}

	for name, answer := range map[string]http.HandlerFunc{
		"a web page":     func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("<html>")) }, //nolint:errcheck
		"nothing":        http.NotFound,
		"another login":  func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) },
		"round in turns": func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, r.URL.Path, http.StatusFound) },
	} {
		other := httptest.NewTLSServer(answer)
		u, _ := url.Parse(other.URL)
		if calendars, contacts := finder(nil, nil, other.Client()).Find(t.Context(), u.Host); calendars != "" || contacts != "" {
			t.Errorf("%s: %q and %q", name, calendars, contacts)
		}
		other.Close()
	}
	// A certificate that nobody has signed.
	if calendars, contacts := finder(nil, nil, &http.Client{}).Find(t.Context(), u.Host); calendars != "" || contacts != "" {
		t.Errorf("a wrong certificate: %q and %q", calendars, contacts)
	}
}

// A provider can have the calendars on another server than the one that it names. The password goes there
// only once the user has allowed it.
func TestAllowedServers(t *testing.T) {
	t.Parallel()
	var visits, passwords atomic.Int32
	data := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		visits.Add(1)
		if _, pass, _ := r.BasicAuth(); pass == password {
			passwords.Add(1)
		}
		w.WriteHeader(http.StatusMultiStatus)
		switch {
		case r.Method == "REPORT":
			w.Write([]byte(multistatus(propstat("/c/alice/work/one.ics", "200 OK", `<getetag>"1"</getetag><C:calendar-data>x</C:calendar-data>`)))) //nolint:errcheck
		default:
			w.Write([]byte(multistatus(propstat("/c/alice/work/", "200 OK", `<resourcetype><collection/><C:calendar/></resourcetype>`)))) //nolint:errcheck
		}
	}))
	defer data.Close()
	front := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusMultiStatus)
		if r.URL.Path == "/p/alice/" {
			w.Write([]byte(multistatus(propstat("/p/alice/", "200 OK", strings.Replace(toHome, "/c/alice/", data.URL+"/c/alice/", 1))))) //nolint:errcheck
			return
		}
		w.Write([]byte(multistatus(propstat("/", "200 OK", toPrincipal)))) //nolint:errcheck
	}))
	defer front.Close()
	client := func(others ...string) *Client {
		c := testClient(t, front.URL).Allow(others)
		c.http = &http.Client{Transport: front.Client().Transport, CheckRedirect: c.http.CheckRedirect}
		return c
	}

	_, err := client().all()
	var failed *Error
	if !errors.As(err, &failed) || failed.Kind != Foreign || failed.Origin != data.URL || !strings.Contains(failed.Message.String(), strings.TrimPrefix(data.URL, "https://")) {
		t.Fatalf("%+v", err)
	}
	if visits.Load() != 0 {
		t.Fatal("the other server was asked before it was allowed")
	}

	c := client(failed.Origin)
	list, err := c.all()
	if err != nil || len(list) != 1 || list[0].Path != data.URL+"/c/alice/work/" {
		t.Fatalf("%+v, %v", list, err)
	}
	items, err := c.Multiget(t.Context(), Calendars, list[0].Path, []string{list[0].Path + "one.ics"})
	if err != nil || len(items) != 1 || items[0].Path != data.URL+"/c/alice/work/one.ics" || items[0].Data != "x" {
		t.Errorf("%+v, %v", items, err)
	}
	if visits.Load() != passwords.Load() {
		t.Error("a request without the password")
	}
	// Nobody can allow going without encryption, and for the administrator's server it is a mistake in the settings.
	if _, err := client().resolve(c.base, strings.Replace(data.URL, "https:", "http:", 1)); !errors.As(err, &failed) || failed.Origin != "" || !strings.Contains(failed.Message.String(), "without encryption") {
		t.Errorf("%v", err)
	}
	if _, err := testClient(t, front.URL).resolve(c.base, data.URL); !errors.As(err, &failed) || failed.Origin != "" || !strings.Contains(failed.Message.String(), "SCRINIUM_DAV_URL") {
		t.Errorf("%v", err)
	}
	// The certificate is checked, and says so.
	if _, err := testClient(t, front.URL).all(); !errors.As(err, &failed) || !strings.Contains(failed.Message.String(), "certificate") {
		t.Errorf("a wrong certificate: %v", err)
	}
}
