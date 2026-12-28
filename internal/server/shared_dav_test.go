package server

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/contacts"
	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/shares"
)

// sharedDAV is alice's login to a server, where she has two calendars and an address book. Bob
// has no login, so whatever he changes has to be done with hers.
type sharedDAV struct {
	*accountServer
	proxy       *davtest.Proxy
	team, other int64
	book        int64
}

// collectionID waits for a new collection. Radicale answers with 500 if a calendar is deleted while it lists those of
// the user, as other tests do. Then the list is only complete after the next sync.
func (s *sharedDAV) collectionID(name string) (id int64) {
	s.t.Helper()
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		err := s.db.QueryRow(`SELECT id FROM dav_collections WHERE name = ?`, name).Scan(&id)
		if err == nil {
			return id
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("%s: %v", name, err)
		}
		s.call(s.alice, "POST", "/api/v1/calendars/refresh", "", 204)
		s.call(s.alice, "POST", "/api/v1/address-books/refresh", "", 204)
	}
}

func eachSharedDAV(t *testing.T, test func(s *sharedDAV)) {
	run := func(t *testing.T, d davtest.Server) {
		s := &sharedDAV{accountServer: newAccountServer(t, testBox(t)), proxy: davtest.NewProxy(t, d)}
		s.withCalendar(testBox(t), s.proxy.Through)
		s.connect(s.alice, d.Username, d.Password, 200)
		mark := fmt.Sprint(time.Now().UnixNano()) // real servers keep what crashed tests leave
		make := func(path, name, body string) (id int64) {
			t.Helper()
			name += mark
			// RustiCal sometimes ends a connection without an answer.
			for try := 1; do(s.h, "POST", path, fmt.Sprintf(body, s.davAccount(s.alice).ID, name), s.alice).Code != 204; try++ {
				if try == 5 {
					t.Fatalf("cannot create %s", name)
				}
				name += "x"
			}
			id = s.collectionID(name)
			t.Cleanup(func() { do(s.h, "DELETE", fmt.Sprintf("%s/%d", path, id), fmt.Sprintf(`{"name":%q}`, name), s.alice) })
			return id
		}
		s.team = make("/api/v1/calendars", "Team", `{"accountId":%d,"name":%q,"color":"#336699"}`)
		s.other = make("/api/v1/calendars", "Other", `{"accountId":%d,"name":%q,"color":"#996633"}`)
		s.book = make("/api/v1/address-books", "People", `{"accountId":%d,"name":%q}`)
		test(s)
	}
	t.Run("Sim", func(t *testing.T) {
		sim := davtest.NewSim(t)
		sim.Set("alice", "a", "Work")
		sim.SetBook("alice", "b", "Friends")
		run(t, sim.AsServer("alice"))
	})
	davtest.Each(t, "erin", run)
}

// put stores an event as a phone would, and waits for it.
func (s *sharedDAV) put(collection int64, uid, data string) {
	s.t.Helper()
	var path string
	if err := s.db.QueryRow(`SELECT path FROM dav_collections WHERE id = ?`, collection).Scan(&path); err != nil {
		s.t.Fatal(err)
	}
	if status := s.proxy.Do(s.t, "PUT", path+uid+".ics", data); status/100 != 2 {
		s.t.Fatalf("PUT: status %d", status)
	}
	s.call(s.alice, "POST", "/api/v1/calendars/refresh", "", 204)
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		n := 0
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM dav_objects WHERE collection_id = ? AND uid = ?`, collection, uid).Scan(&n); err != nil || n == 1 {
			return
		}
		if time.Now().After(deadline) {
			s.t.Fatal("the event does not arrive")
		}
	}
}

func (s *sharedDAV) share(kind shares.Kind, id int64, permission string) (path string) {
	s.t.Helper()
	path = fmt.Sprintf("/api/v1/shares/%s/%d", kind, id)
	s.call(s.alice, "PUT", path+"/2", fmt.Sprintf(`{"permission":%q}`, permission), 204)
	return path
}

const march = "/api/v1/calendar/events?from=2026-03-01T00:00:00Z&to=2026-04-01T00:00:00Z&timeZone=UTC"

func (s *sharedDAV) march(who *http.Cookie, calendars ...int64) []calendar.Occurrence {
	s.t.Helper()
	list := decode[calendar.Period](s.t, s.call(who, "GET", march, "", 200)).Events
	return slices.DeleteFunc(list, func(o calendar.Occurrence) bool { return !slices.Contains(calendars, o.CalendarID) })
}

func titles(list []calendar.Occurrence) string {
	var out []string
	for _, o := range list {
		out = append(out, fmt.Sprintf("%s@%s", o.Title, o.Start[5:10]))
	}
	return strings.Join(out, " ")
}

// TestReadingASharedCalendar has a series, and private events of each kind.
func TestReadingASharedCalendar(t *testing.T) {
	t.Parallel()
	eachSharedDAV(t, func(s *sharedDAV) {
		t := s.t
		uid := func(n int) string { return fmt.Sprintf("read-%d-%d", n, time.Now().UnixNano()) }
		a, b, c, d := uid(1), uid(2), uid(3), uid(4)
		s.put(s.team, a, davtest.Event(a, "20260302T090000Z", "Choir", "DTEND:20260302T100000Z", "RRULE:FREQ=WEEKLY;COUNT=3", "LOCATION:Hall"))
		s.put(s.team, b, davtest.Event(b, "20260303T090000Z", "Dentist", "DTEND:20260303T100000Z", "CLASS:PRIVATE", "LOCATION:Toothstreet", "DESCRIPTION:hurts", "RRULE:FREQ=WEEKLY;COUNT=2"))
		s.put(s.team, c, davtest.Event(c, "20260304T090000Z", "Dentist called off", "DTEND:20260304T100000Z", "CLASS:CONFIDENTIAL", "STATUS:CANCELLED"))
		s.put(s.other, d, davtest.Event(d, "20260305T090000Z", "Not shared", "DTEND:20260305T100000Z"))
		if got := titles(s.march(s.bob, s.team, s.other)); got != "" {
			t.Errorf("before sharing: %s", got)
		}
		s.share(shares.Calendar, s.team, "read")

		list := s.calendars(s.bob)
		if len(list.Calendars) != 1 || len(list.Statuses) != 0 {
			t.Fatalf("%+v", list)
		}
		if x := list.Calendars[0]; x.ID != s.team || x.Owner == nil || x.Owner.Name != "alice" || !x.ReadOnly || x.Hidden || x.Color != "#336699" || x.Invitations {
			t.Errorf("%+v %+v", x, x.Owner)
		}
		got := s.march(s.bob, s.team, s.other)
		if titles(got) != "Choir@03-02 @03-03 Choir@03-09 @03-10 Choir@03-16" {
			t.Errorf("bob sees %s", titles(got))
		}
		if o := got[1]; !o.Busy || o.End != "2026-03-03T10:00:00Z" || o.Repeats || o.Key != o.Start {
			t.Errorf("a private event: %+v", o)
		}
		if got[0].Fixed {
			t.Error("without participants, it can be moved")
		}
		find := func(who *http.Cookie, query string) string {
			t.Helper()
			f := decode[foundEvents](t, s.call(who, "POST", "/api/v1/search/calendar", fmt.Sprintf(`{"query":%q,"timeZone":"UTC"}`, query), 200))
			if f.More {
				t.Errorf("%s: there are more", query)
			}
			return titles(slices.DeleteFunc(f.Events, func(o calendar.Occurrence) bool { return o.CalendarID != s.team }))
		}
		for query, want := range map[string]int{"dentist": 0, "toothstreet": 0, "hurts": 0, "choir": 1, "hall": 1} {
			if n := len(strings.Fields(find(s.bob, query))); n != want {
				t.Errorf("bob finds %d for %s", n, query)
			}
		}
		if find(s.alice, "toothstreet") == "" {
			t.Error("alice does not find her own")
		}
		for _, body := range []string{s.call(s.bob, "GET", march, "", 200).Body.String(), s.call(s.bob, "GET", "/api/v1/calendars", "", 200).Body.String()} {
			if strings.Contains(body, "entist") || strings.Contains(body, "Tooth") || strings.Contains(body, "hurts") {
				t.Errorf("bob gets %s", body)
			}
		}
		s.call(s.bob, "GET", fmt.Sprintf("/api/v1/calendar/events/%d%s", got[1].EventID, inZone), "", 404)

		// What alice hides for herself is nothing that concerns bob, and the other way round.
		s.call(s.alice, "PATCH", fmt.Sprint("/api/v1/calendars/", s.team), `{"hidden":true}`, 204)
		if len(s.march(s.bob, s.team)) != 5 || find(s.bob, "choir") == "" {
			t.Error("bob misses what alice hides")
		}
		s.choose(`{"hidden":true}`)
		if len(s.march(s.bob, s.team)) != 0 || find(s.bob, "choir") != "" || !s.calendars(s.bob).Calendars[0].Hidden {
			t.Error("bob still sees what he hides")
		}
		if len(s.march(s.alice, s.team)) != 6 {
			t.Error("alice misses something")
		}
		s.call(s.alice, "DELETE", fmt.Sprintf("/api/v1/shares/calendar/%d/2", s.team), "", 204)
		if len(s.calendars(s.bob).Calendars) != 0 {
			t.Error("the share has ended")
		}
	})
}

// TestChangingASharedCalendar goes through everything that bob can do with events.
func TestChangingASharedCalendar(t *testing.T) {
	t.Parallel()
	eachSharedDAV(t, func(s *sharedDAV) {
		t := s.t
		log := s.share(shares.Calendar, s.team, "write")
		s.proxy.Changes()
		event := func(id int64) string { return fmt.Sprintf("/api/v1/calendar/events/%d%s", id, inZone) }
		e := decode[calendar.Saved](t, s.call(s.bob, "POST", "/api/v1/calendar/events"+inZone, fmt.Sprintf(`{"calendarId":%d,%s}`, s.team, times), 201)).Event
		change := fmt.Sprintf(`{"etag":%q,"title":"By bob"}`, e.ETag)
		changed := decode[calendar.Saved](t, s.call(s.bob, "PUT", event(e.EventID), change, 200)).Event
		if changed.Title != "By bob" || titles(s.march(s.alice, s.team)) != "By bob@03-02" {
			t.Errorf("%+v", changed)
		}
		if got := s.call(s.bob, "PUT", event(e.EventID), change, 409).Body.String(); !strings.Contains(got, `"reason":"changed"`) || !strings.Contains(got, "By bob") {
			t.Errorf("conflict: %s", got)
		}
		// Only into what bob may change, and only of alice.
		move := func(etag string) string { return fmt.Sprintf(`{"etag":%q,"calendarId":%d}`, etag, s.other) }
		s.call(s.bob, "PUT", event(e.EventID), move(changed.ETag), 404)
		s.share(shares.Calendar, s.other, "read")
		s.call(s.bob, "PUT", event(e.EventID), move(changed.ETag), 403)
		s.share(shares.Calendar, s.other, "write")
		moved := decode[calendar.Saved](t, s.call(s.bob, "PUT", event(e.EventID), move(changed.ETag), 200)).Event
		if moved.CalendarID != s.other || titles(s.march(s.alice, s.team, s.other)) != "By bob@03-02" {
			t.Errorf("moved: %+v", moved)
		}

		removed := decode[removedEvent](t, s.call(s.bob, "DELETE", event(moved.EventID), fmt.Sprintf(`{"etag":%q}`, moved.ETag), 200))
		undo := fmt.Sprintf(`{"undo":%q}`, removed.Undo)
		if removed.Undo == "" || len(s.march(s.alice, s.other)) != 0 {
			t.Errorf("%+v", removed)
		}
		s.call(s.alice, "POST", "/api/v1/calendar/events/undo"+inZone, undo, 409) // that is for bob
		s.share(shares.Calendar, s.other, "read")
		s.call(s.bob, "POST", "/api/v1/calendar/events/undo"+inZone, undo, 403)
		s.share(shares.Calendar, s.other, "write")
		back := decode[calendar.Saved](t, s.call(s.bob, "POST", "/api/v1/calendar/events/undo"+inZone, undo, 200)).Event
		if back.Title != "By bob" || back.CalendarID != s.other {
			t.Errorf("%+v", back)
		}
		s.call(s.bob, "POST", "/api/v1/calendar/events/undo"+inZone, undo, 409) // once

		if got := s.log(log); got != "create 1, change 1, change 1" {
			t.Errorf("log: %s", got)
		}
		if got := s.log(fmt.Sprintf("/api/v1/shares/calendar/%d", s.other)); got != "delete 1, restore 1" {
			t.Errorf("log of the other: %s", got)
		}
		if n := len(s.proxy.Changes()); n < 5 {
			t.Errorf("%d changes on the server", n)
		}
		if got := s.proxy.Users(); len(got) != 1 || got[0] != s.proxy.Username {
			t.Errorf("logged in as %v", got)
		}
	})
}

func (s *sharedDAV) log(path string) string {
	s.t.Helper()
	var out []string
	for _, e := range decode[sharing](s.t, s.call(s.alice, "GET", path, "", 200)).Log {
		out = append([]string{fmt.Sprintf("%s %d", e.Action, e.Count)}, out...)
	}
	return strings.Join(out, ", ")
}

// TestSharedAddressBook is about contacts, and who is suggested.
func TestSharedAddressBook(t *testing.T) {
	t.Parallel()
	eachSharedDAV(t, func(s *sharedDAV) {
		t := s.t
		suggested := func(who *http.Cookie) int {
			t.Helper()
			return len(decode[[]contacts.Suggestion](t, s.call(who, "GET", "/api/v1/addresses?q=zebulon", "", 200)))
		}
		found := func() int {
			t.Helper()
			return len(decode[foundContacts](t, s.call(s.bob, "POST", "/api/v1/search/contacts", `{"query":"zebulon","timeZone":"UTC"}`, 200)).Contacts)
		}
		listed := func() int {
			t.Helper()
			return len(decode[[]contacts.Contact](t, s.call(s.bob, "GET", "/api/v1/contacts", "", 200)))
		}
		log := s.share(shares.AddressBook, s.book, "write")
		saved := decode[contacts.Saved](t, s.call(s.bob, "POST", "/api/v1/contacts",
			fmt.Sprintf(`{"addressBookId":%d,"firstName":"Zebulon","lastName":"Quist","emails":[{"kind":"home","value":"zeb@x.test"}]}`, s.book), 201)).Contact
		books := decode[addressBooksResponse](t, s.call(s.bob, "GET", "/api/v1/address-books", "", 200))
		if len(books.AddressBooks) != 1 || len(books.Statuses) != 0 || books.AddressBooks[0].Owner == nil || books.AddressBooks[0].Contacts != 1 || books.AddressBooks[0].ReadOnly {
			t.Errorf("%+v", books)
		}
		if a, b, c, d := suggested(s.bob), suggested(s.alice), found(), listed(); a != 1 || b != 1 || c != 1 || d != 1 {
			t.Errorf("suggested to bob %d and alice %d, found %d, listed %d", a, b, c, d)
		}
		path := fmt.Sprint("/api/v1/contacts/", saved.ID)
		changed := decode[contacts.Saved](t, s.call(s.bob, "PUT", path, fmt.Sprintf(`{"etag":%q,"nickname":"Zeb"}`, saved.ETag), 200)).Contact
		s.call(s.bob, "PUT", path, fmt.Sprintf(`{"etag":%q,"nickname":"Old"}`, saved.ETag), 409)
		removed := decode[removedContact](t, s.call(s.bob, "DELETE", path, fmt.Sprintf(`{"etag":%q}`, changed.ETag), 200))
		if n := listed(); n != 0 {
			t.Errorf("%d after deleting", n)
		}
		undo := fmt.Sprintf(`{"undo":%q}`, removed.Undo)
		s.call(s.alice, "POST", "/api/v1/contacts/undo", undo, 409)
		if back := decode[contacts.Saved](t, s.call(s.bob, "POST", "/api/v1/contacts/undo", undo, 200)).Contact; back.Nickname != "Zeb" {
			t.Errorf("%+v", back)
		}
		if got := s.log(log); got != "create 1, change 1, delete 1, restore 1" {
			t.Errorf("log: %s", got)
		}
		s.choose(`{"hidden":true}`)
		if a, b, c := suggested(s.bob), found(), listed(); a+b+c != 0 {
			t.Errorf("hidden: %d, %d, %d", a, b, c)
		}
		s.choose(`{"hidden":false}`)
		s.call(s.alice, "DELETE", log+"/2", "", 204)
		if a, b, c := suggested(s.bob), found(), listed(); a+b+c != 0 {
			t.Errorf("after it has ended: %d, %d, %d", a, b, c)
		}
	})
}

// TestTroubleWithTheCalendarServer says to others only that there is some.
func TestTroubleWithTheCalendarServer(t *testing.T) {
	t.Parallel()
	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "Work")
	s := newAccountServer(t, testBox(t))
	s.withCalendar(testBox(t), sim.URL)
	s.connect(s.alice, "alice", davPassword, 200)
	id := s.waitCalendars(s.alice, davstore.Idle, "Work").Calendars[0].ID
	s.call(s.alice, "PUT", fmt.Sprintf("/api/v1/shares/calendar/%d/2", id), `{"permission":"write"}`, 204)
	refuse := true
	sim.Hook = func(w http.ResponseWriter, _ *http.Request, _ string) bool {
		if refuse {
			w.WriteHeader(http.StatusUnauthorized)
		}
		return refuse
	}
	create := fmt.Sprintf(`{"calendarId":%d,%s}`, id, times)
	if got := s.call(s.bob, "POST", "/api/v1/calendar/events"+inZone, create, 502).Body.String(); !strings.Contains(got, "ownerHasToConnectDav") {
		t.Errorf("bob reads %s", got)
	}
	for deadline := time.Now().Add(20 * time.Second); !s.calendars(s.bob).Calendars[0].Owner.Stopped; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%+v, alice: %+v", s.calendars(s.bob).Calendars[0].Owner, s.calendars(s.alice).Statuses)
		}
		s.call(s.alice, "POST", "/api/v1/calendars/refresh", "", 204)
	}
	if r := s.received(s.bob)[0]; r.State != shares.Stopped || r.CollectionID != id {
		t.Errorf("%+v", r)
	}
}
