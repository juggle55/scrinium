package davtest

import (
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// SimPassword is the password of every user of a Sim.
const SimPassword = "mail-password-dav"

// Sim is a small CalDAV and CardDAV server in memory that can also fail on
// purpose. Every user has the calendars and address books that were set for
// them.
type Sim struct {
	*httptest.Server

	mu        sync.Mutex
	calendars map[string]*simCalendar // by path, /c/user/name/
	readOnly  map[string]bool         // by path
	version   int

	// Hook runs before each request with a password, outside of the lock. If it
	// returns true, it has answered itself. Method and path are in r.
	Hook func(w http.ResponseWriter, r *http.Request, body string) bool
	// Simplify is what a server makes of an object that does not store all of it, such as the
	// repetition of a task. It can be nil.
	Simplify func(data string) string
	// Meanwhile runs after the changes for an answer were read, and before their token is. What it stores is
	// missing in the answer, as with RustiCal. It can be nil.
	Meanwhile func(put func(name, data string))
	// NoSync answers like a server without sync tokens.
	NoSync bool
	// PageSize limits how many changes come at once, 0 means all.
	PageSize int
	// NoCalendars and NoBooks answer like a server that does not know the one or
	// the other.
	NoCalendars, NoBooks bool
}

type simCalendar struct {
	book    bool // an address book
	name    string
	color   string
	holds   string               // the only component it was made for, such as VTODO, or empty for all
	objects map[string]simObject // by name
	log     []simChange
}

type simObject struct {
	data    string
	version int
}

type simChange struct {
	version int
	name    string
}

func NewSim(t *testing.T) *Sim {
	t.Helper()
	s := &Sim{calendars: map[string]*simCalendar{}, readOnly: map[string]bool{}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.Close)
	return s
}

// Set creates or renames a calendar.
func (s *Sim) Set(user, calendar, name string) { s.set(user, calendar, name, false) }

// SetBook creates or renames an address book. The other methods treat it like
// a calendar.
func (s *Sim) SetBook(user, book, name string) { s.set(user, book, name, true) }

func (s *Sim) set(user, calendar, name string, book bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	path := "/c/" + user + "/" + calendar + "/"
	if c := s.calendars[path]; c != nil {
		c.name = name
		return
	}
	s.calendars[path] = &simCalendar{name: name, book: book, objects: map[string]simObject{}}
}

// Remove deletes a calendar.
func (s *Sim) Remove(user, calendar string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.calendars, "/c/"+user+"/"+calendar+"/")
}

// SetReadOnly takes the right to write from the user.
func (s *Sim) SetReadOnly(user, calendar string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.readOnly["/c/"+user+"/"+calendar+"/"] = true
}

// SetWritable gives it back.
func (s *Sim) SetWritable(user, calendar string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.readOnly, "/c/"+user+"/"+calendar+"/")
}

// AsServer lets a test for real servers run against the simulation, too.
func (s *Sim) AsServer(user string) Server {
	return Server{"Sim", address(s.URL), user, SimPassword, "/c/" + user + "/", "/c/" + user + "/"}
}

// Put stores an object, or deletes it if data is empty.
func (s *Sim) Put(user, calendar, name, data string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.put(s.calendars["/c/"+user+"/"+calendar+"/"], name, data)
}

func (s *Sim) put(c *simCalendar, name, data string) {
	s.version++
	c.log = append(c.log, simChange{s.version, name})
	if data == "" {
		delete(c.objects, name)
	} else {
		c.objects[name] = simObject{data, s.version}
	}
}

func (s *Sim) serve(w http.ResponseWriter, r *http.Request) {
	user, pass, _ := r.BasicAuth()
	if pass != SimPassword {
		http.Error(w, "no", http.StatusUnauthorized)
		return
	}
	data, _ := io.ReadAll(r.Body)
	body := string(data)
	if s.Hook != nil && s.Hook(w, r, body) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	path := r.URL.Path
	c := s.calendars[path]
	switch {
	case r.Method == "PROPFIND" && c != nil:
		out := ""
		for _, name := range slices.Sorted(maps.Keys(c.objects)) {
			out += c.entry(path, name, false)
		}
		answer(w, out)
	case r.Method == "PROPFIND" && strings.HasPrefix(path, "/c/"):
		out := ""
		for _, p := range slices.Sorted(maps.Keys(s.calendars)) {
			if strings.HasPrefix(p, "/c/"+user+"/") {
				out += response(p, `<resourcetype><`+s.calendars[p].element()+`/></resourcetype><displayname>`+html.EscapeString(s.calendars[p].name)+`</displayname>`+
					`<calendar-color xmlns="http://apple.com/ns/ical/">`+s.calendars[p].color+`</calendar-color>`+s.calendars[p].components()+s.privileges(p)+s.token(s.calendars[p]))
			}
		}
		answer(w, out)
	case r.Method == "PROPFIND":
		props := `<current-user-principal><href>/p/</href></current-user-principal>`
		if !s.NoCalendars {
			props += `<C:calendar-home-set><href>/c/` + user + `/</href></C:calendar-home-set>`
		}
		if !s.NoBooks {
			props += `<R:addressbook-home-set><href>/c/` + user + `/</href></R:addressbook-home-set>`
		}
		answer(w, response("/", props))
	case r.Method == "REPORT" && c != nil && strings.Contains(body, "sync-collection"):
		s.changes(w, c, path, body)
	case r.Method == "REPORT" && c != nil:
		var q struct {
			Href []string `xml:"DAV: href"`
		}
		if xml.Unmarshal(data, &q) != nil {
			http.Error(w, "bad", http.StatusBadRequest)
			return
		}
		out := ""
		for _, href := range q.Href {
			plain, _ := url.PathUnescape(strings.TrimPrefix(href, path))
			out += c.entry(path, plain, true)
		}
		answer(w, out)
	case !strings.HasPrefix(path, "/c/"+user+"/"):
		http.Error(w, "no", http.StatusForbidden)
	case (r.Method == "MKCALENDAR" || r.Method == "MKCOL") && c == nil:
		c = &simCalendar{objects: map[string]simObject{}, book: r.Method == "MKCOL"}
		c.setLook(data)
		c.setComponent(data)
		s.calendars[path] = c
		w.WriteHeader(http.StatusCreated)
	case r.Method == "PROPPATCH" && c != nil:
		c.setLook(data)
		answer(w, response(path, `<displayname/><calendar-color xmlns="http://apple.com/ns/ical/"/>`))
	case r.Method == "DELETE" && c != nil:
		delete(s.calendars, path)
	default:
		s.serveObject(w, r, body)
	}
}

func (c *simCalendar) element() string {
	if c.book {
		return "R:addressbook"
	}
	return "C:calendar"
}

func (c *simCalendar) setComponent(body []byte) {
	var q struct {
		Comp []struct {
			Name string `xml:"name,attr"`
		} `xml:"set>prop>supported-calendar-component-set>comp"`
	}
	if xml.Unmarshal(body, &q) == nil && len(q.Comp) == 1 {
		c.holds = q.Comp[0].Name
	}
}

func (c *simCalendar) components() string {
	if c.holds == "" {
		return ""
	}
	return `<C:supported-calendar-component-set><C:comp name="` + c.holds + `"/></C:supported-calendar-component-set>`
}

func (c *simCalendar) setLook(body []byte) {
	var q struct {
		Name  *string `xml:"set>prop>displayname"`
		Color *string `xml:"set>prop>calendar-color"`
	}
	if xml.Unmarshal(body, &q) != nil {
		return
	}
	if q.Name != nil {
		c.name = *q.Name
	}
	if q.Color != nil {
		c.color = *q.Color
	}
}

func (s *Sim) privileges(path string) string {
	if s.readOnly[path] {
		return `<current-user-privilege-set><privilege><read/></privilege></current-user-privilege-set>`
	}
	return ""
}

func (s *Sim) serveObject(w http.ResponseWriter, r *http.Request, body string) {
	i := strings.LastIndex(r.URL.Path, "/") + 1
	path, name := r.URL.Path[:i], r.URL.Path[i:]
	c := s.calendars[path]
	if c == nil || name == "" {
		http.NotFound(w, r)
		return
	}
	o, exists := c.objects[name]
	etag := fmt.Sprintf(`"%d"`, o.version)
	if r.Method == "GET" && exists {
		w.Header().Set("ETag", etag)
		io.WriteString(w, o.data) //nolint:errcheck
		return
	}
	match := r.Header.Get("If-Match")
	switch {
	case r.Method != "PUT" && r.Method != "DELETE", r.Method == "DELETE" && !exists:
		http.NotFound(w, r)
	case s.readOnly[path]:
		http.Error(w, "no", http.StatusForbidden)
	case match != "" && (!exists || match != etag), r.Header.Get("If-None-Match") == "*" && exists:
		http.Error(w, "no", http.StatusPreconditionFailed)
	case r.Method == "PUT" && c.hasUID(name, body):
		http.Error(w, "no", http.StatusConflict)
	case r.Method == "PUT":
		if s.Simplify != nil {
			body = s.Simplify(body)
		}
		s.put(c, name, body)
		w.WriteHeader(http.StatusCreated)
	default:
		s.put(c, name, "")
	}
}

// hasUID reports whether another object has the UID of this one. Servers do not
// allow that.
func (c *simCalendar) hasUID(name, body string) bool {
	uid := uidLine.FindString(body)
	for other, o := range c.objects {
		if other != name && uid != "" && uidLine.FindString(o.data) == uid {
			return true
		}
	}
	return false
}

var uidLine = regexp.MustCompile(`(?m)^UID:.*$`)

// token is the one in the list of calendars. As with RustiCal, it differs from
// the one that sync-collection returns.
func (s *Sim) token(c *simCalendar) string {
	if s.NoSync {
		return ""
	}
	return fmt.Sprintf("<sync-token>list-%d</sync-token>", len(c.log))
}

func (s *Sim) changes(w http.ResponseWriter, c *simCalendar, path, body string) {
	if s.NoSync {
		http.Error(w, "no", http.StatusNotImplemented)
		return
	}
	var q struct {
		Token string `xml:"DAV: sync-token"`
	}
	if xml.Unmarshal([]byte(body), &q) != nil {
		http.Error(w, "bad", http.StatusBadRequest)
		return
	}
	since := 0
	if q.Token != "" {
		n, err := strconv.Atoi(strings.TrimPrefix(q.Token, "sync-"))
		if err != nil || n > s.version {
			http.Error(w, "<valid-sync-token/>", http.StatusForbidden)
			return
		}
		since = n
	}
	last := map[string]int{}
	for _, l := range c.log {
		last[l.name] = l.version
	}
	out, next, n, more := "", s.version, 0, false
	for _, l := range c.log {
		if l.version <= since || last[l.name] != l.version {
			continue
		}
		if _, exists := c.objects[l.name]; !exists && q.Token == "" {
			continue
		}
		if s.PageSize > 0 && n == s.PageSize {
			more = true
			break
		}
		n, next = n+1, l.version
		out += c.entry(path, l.name, false)
	}
	if s.Meanwhile != nil {
		s.Meanwhile(func(name, data string) { s.put(c, name, data) })
	}
	if more {
		out += `<response><href>` + path + `</href><status>HTTP/1.1 507 Insufficient Storage</status></response>`
	} else {
		next = s.version
	}
	answer(w, out+fmt.Sprintf("<sync-token>sync-%d</sync-token>", next))
}

func (c *simCalendar) entry(path, name string, withData bool) string {
	href := path + strings.ReplaceAll(url.PathEscape(name), "@", "%40")
	o, ok := c.objects[name]
	if !ok {
		return `<response><href>` + href + `</href><status>HTTP/1.1 404 Not Found</status></response>`
	}
	props := fmt.Sprintf(`<getetag>"%d"</getetag>`, o.version)
	if withData {
		element := "C:calendar-data"
		if c.book {
			element = "R:address-data"
		}
		props += `<` + element + `>` + html.EscapeString(o.data) + `</` + element + `>`
		href = path + url.PathEscape(name) // spelled in another way than in lists
	}
	return response(href, props)
}

func response(href, props string) string {
	return `<response><href>` + href + `</href><propstat><prop>` + props + `</prop><status>HTTP/1.1 200 OK</status></propstat></response>`
}

func answer(w http.ResponseWriter, responses string) {
	w.WriteHeader(http.StatusMultiStatus)
	io.WriteString(w, `<multistatus xmlns="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav" xmlns:R="urn:ietf:params:xml:ns:carddav">`+responses+`</multistatus>`) //nolint:errcheck
}

// Event returns a simple event. extra are more lines, such as an RRULE.
func Event(uid, start, title string, extra ...string) string {
	lines := append([]string{"BEGIN:VCALENDAR", "VERSION:2.0", "PRODID:-//Scrinium//Test//EN", "BEGIN:VEVENT", "UID:" + uid,
		"DTSTAMP:20260101T000000Z", "DTSTART:" + start, "SUMMARY:" + title}, extra...)
	return strings.Join(append(lines, "END:VEVENT", "END:VCALENDAR", ""), "\r\n")
}

// Task returns an object with one task.
func Task(uid, title string, extra ...string) string {
	return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Scrinium//Test//EN\r\nBEGIN:VTODO\r\nUID:" + uid + "\r\nDTSTAMP:20260101T000000Z\r\nSUMMARY:" + title + "\r\n" +
		strings.Join(append(extra, ""), "\r\n") + "END:VTODO\r\nEND:VCALENDAR\r\n"
}

// Contact returns a simple contact. extra are more lines, such as an EMAIL.
func Contact(uid, name string, extra ...string) string {
	lines := append([]string{"BEGIN:VCARD", "VERSION:3.0", "UID:" + uid, "FN:" + name, "N:;" + name + ";;;"}, extra...)
	return strings.Join(append(lines, "END:VCARD", ""), "\r\n")
}
