package server

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/calendar/queries"
	"github.com/juggle55/scrinium/internal/contacts"
	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/transfer"
)

// twoServers has alice with an account on the built-in server, and one on a server of her own. On both, she has the
// same user name and the same paths.
type twoServers struct {
	*accountServer
	sims     [2]*davtest.Sim
	changes  [2]*davChanges
	accounts [2]int64
	work     [2]int64 // calendars
	todo     [2]int64
	books    [2]int64
}

func newTwoServers(t *testing.T) *twoServers {
	t.Helper()
	s := &twoServers{accountServer: newAccountServer(t, testBox(t))}
	for i := range s.sims {
		sim := davtest.NewSim(t)
		n := []string{"one", "two"}[i]
		sim.Set("alice", "work", "Work "+n)
		sim.Put("alice", "work", "e", davtest.Event("event-"+n, "20260105T090000Z", "Meeting "+n))
		sim.Put("alice", "work", "t", davtest.Task("task-"+n, "Milk "+n))
		sim.SetBook("alice", "people", "People "+n)
		sim.Put("alice", "people", "same", davtest.Contact("same-"+n, "Zoe Same", "EMAIL:zoe@"+n+".test", "TEL:+49 170 1234567", "BDAY:1990-01-10"))
		sim.Put("alice", "people", "own", davtest.Contact("own-"+n, "Ann "+n, "EMAIL:ann@"+n+".test", "BDAY:1991-01-11"))
		s.changes[i] = &davChanges{}
		sim.Hook = s.changes[i].hook
		s.sims[i] = sim
	}
	s.withCalendar(testBox(t), s.sims[0].URL)
	s.connect(s.alice, "alice", davPassword, 200)
	a := decode[accounts.Account](t, s.call(s.alice, "POST", "/api/v1/accounts",
		fmt.Sprintf(`{"name":"Club","color":"#4e7a4a","dav":{"address":%q,"username":"alice"},"davPassword":%q}`, s.sims[1].URL, davPassword), 201))
	s.accounts = [2]int64{s.davAccount(s.alice).ID, a.ID}
	s.ready()
	for _, c := range s.calendars(s.alice).Calendars {
		s.work[s.which(c.AccountID)] = c.ID
	}
	for _, b := range decode[addressBooksResponse](t, s.call(s.alice, "GET", "/api/v1/address-books", "", 200)).AddressBooks {
		s.books[s.which(b.AccountID)] = b.ID
	}
	return s
}

func (s *twoServers) which(id *int64) int {
	s.t.Helper()
	if id == nil || *id != s.accounts[0] && *id != s.accounts[1] {
		s.t.Fatalf("no account: %v", id)
	}
	if *id == s.accounts[0] {
		return 0
	}
	return 1
}

// ready waits until everything on both servers is known.
func (s *twoServers) ready() {
	s.t.Helper()
	s.until("both accounts", func() bool {
		for _, id := range s.accounts {
			for _, kind := range []*davstore.Kind{calendar.Kind, contacts.Kind} {
				if !s.opts.DAVSync.Resting(id, kind) {
					return false
				}
			}
		}
		return true
	})
}

func (s *twoServers) until(what string, ok func() bool) {
	s.t.Helper()
	for deadline := time.Now().Add(20 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			s.t.Fatalf("still waiting for %s", what)
		}
	}
}

const thatJanuary = "?from=2026-01-01T00:00:00Z&to=2026-02-01T00:00:00Z&timeZone=UTC"

// Everything that looks at calendars and contacts finds those of both accounts.
func TestLookingAcrossAccounts(t *testing.T) {
	t.Parallel()
	s := newTwoServers(t)
	s.call(s.alice, "PATCH", "/api/v1/calendars/birthdays", `{"shown":true}`, 204)
	for what, answer := range map[string]*httptest.ResponseRecorder{
		"calendars":        s.call(s.alice, "GET", "/api/v1/calendars", "", 200),
		"events":           s.call(s.alice, "GET", "/api/v1/calendar/events"+thatJanuary, "", 200),
		"tasks":            s.call(s.alice, "GET", tasksPath+asUTC, "", 200),
		"contacts":         s.call(s.alice, "GET", "/api/v1/contacts", "", 200),
		"suggestions":      s.call(s.alice, "GET", "/api/v1/addresses?q=ann", "", 200),
		"search":           s.call(s.alice, "POST", "/api/v1/search/calendar", `{"query":"meeting","timeZone":"UTC"}`, 200),
		"search, contacts": s.call(s.alice, "POST", "/api/v1/search/contacts", `{"query":"ann","timeZone":"UTC"}`, 200),
		"search, tasks":    s.call(s.alice, "POST", "/api/v1/search/tasks", `{"query":"milk","timeZone":"UTC"}`, 200),
	} {
		if body := answer.Body.String(); !strings.Contains(body, " one\"") || !strings.Contains(body, " two\"") {
			t.Errorf("%s: %s", what, body)
		}
	}
	if body := s.call(s.alice, "GET", "/api/v1/calendar/events"+thatJanuary, "", 200).Body.String(); strings.Count(body, `"birthday":{`) != 3 { // Zoe is one person
		t.Errorf("birthdays: %s", body)
	}
	archive := s.call(s.alice, "GET", "/api/v1/export", "", 200).Body.Bytes()
	files, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	texts := ""
	for _, f := range files.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(r)
		texts += f.Name + string(data)
	}
	for _, want := range []string{"Work one.ics", "Work two.ics", "People one.vcf", "People two.vcf", "Meeting one", "Meeting two", "Ann one", "Ann two", "Milk two"} {
		if !strings.Contains(texts, want) {
			t.Errorf("the export has no %q", want)
		}
	}
	// The same person in two accounts is no duplicate, because nothing is taken from one of them.
	if body := s.call(s.alice, "GET", "/api/v1/contacts/duplicates", "", 200).Body.String(); strings.Contains(body, `"other"`) {
		t.Errorf("duplicates: %s", body)
	}
	if body := s.call(s.bob, "GET", "/api/v1/calendars", "", 200).Body.String(); strings.Contains(body, "Work") || !strings.Contains(body, `"statuses":[]`) {
		t.Errorf("bob: %s", body)
	}
}

// What is written goes to the server of its account, and nothing goes from one to the other.
func TestWritingAcrossAccounts(t *testing.T) {
	t.Parallel()
	s := newTwoServers(t)
	only := func(what string, i int) {
		t.Helper()
		if got := s.changes[i].take(); len(got) == 0 {
			t.Errorf("%s: nothing has reached server %d", what, i)
		}
		if got := s.changes[1-i].take(); len(got) != 0 {
			t.Errorf("%s: server %d was asked for %q", what, 1-i, got)
		}
	}
	nothing := func(what string, body *httptest.ResponseRecorder) {
		t.Helper()
		if !strings.Contains(body.Body.String(), "onlyWithinAccount") {
			t.Errorf("%s: %s", what, body.Body)
		}
		for i := range s.changes {
			if got := s.changes[i].take(); len(got) != 0 {
				t.Errorf("%s: server %d was asked for %q", what, i, got)
			}
		}
	}
	const events = "/api/v1/calendar/events"
	for i := range s.accounts {
		s.call(s.alice, "POST", "/api/v1/calendars", fmt.Sprintf(`{"accountId":%d,"name":"New","color":"#112233"}`, s.accounts[i]), 204)
		only("a calendar", i)
		s.call(s.alice, "POST", tasksPath+"/lists", fmt.Sprintf(`{"accountId":%d,"name":"List","color":"#112233"}`, s.accounts[i]), 204)
		only("a list", i)
		s.call(s.alice, "POST", "/api/v1/address-books", fmt.Sprintf(`{"accountId":%d,"name":"New"}`, s.accounts[i]), 204)
		only("an address book", i)

		event := decode[calendar.Saved](t, s.call(s.alice, "POST", events+inZone, fmt.Sprintf(`{"calendarId":%d,%s}`, s.work[i], times), 201)).Event
		only("an event", i)
		path := fmt.Sprintf("%s/%d%s", events, event.EventID, inZone)
		nothing("moving an event", s.call(s.alice, "PUT", path, fmt.Sprintf(`{"etag":%q,"calendarId":%d}`, event.ETag, s.work[1-i]), 409))
		removed := decode[struct{ Undo string }](t, s.call(s.alice, "DELETE", path, fmt.Sprintf(`{"etag":%q}`, event.ETag), 200))
		only("deleting an event", i)
		s.call(s.alice, "POST", events+"/undo"+inZone, fmt.Sprintf(`{"undo":%q}`, removed.Undo), 200)
		only("bringing it back", i)
		series := decode[calendar.Saved](t, s.call(s.alice, "POST", events+inZone, fmt.Sprintf(`{"calendarId":%d,%s,"repeat":{"unit":"day","interval":1,"count":5}}`, s.work[i], times), 201)).Event
		only("a series", i)
		var second string
		if err := s.db.QueryRow(`SELECT data FROM dav_objects WHERE id = ?`, series.EventID).Scan(&second); err != nil {
			t.Fatal(err)
		}

		contact := decode[contacts.Saved](t, s.call(s.alice, "POST", "/api/v1/contacts", fmt.Sprintf(`{"addressBookId":%d,"firstName":"New"}`, s.books[i]), 201)).Contact
		only("a contact", i)
		nothing("moving a contact", s.call(s.alice, "PUT", fmt.Sprint("/api/v1/contacts/", contact.ID), fmt.Sprintf(`{"etag":%q,"addressBookId":%d}`, contact.ETag, s.books[1-i]), 409))
	}

	// Contacts of the two accounts: neither one of two, nor in one group.
	var zoe [2]contacts.Details
	for _, c := range decode[[]contacts.Contact](t, s.call(s.alice, "GET", "/api/v1/contacts", "", 200)) {
		for i := range s.books {
			if c.Name == "Zoe Same" && c.AddressBookID == s.books[i] {
				zoe[i] = decode[contacts.Details](t, s.call(s.alice, "GET", fmt.Sprint("/api/v1/contacts/", c.ID), "", 200))
			}
		}
	}
	merge := fmt.Sprintf(`{"keep":%d,"keepEtag":%q,"remove":%d,"removeEtag":%q}`, zoe[0].ID, zoe[0].ETag, zoe[1].ID, zoe[1].ETag)
	nothing("previewing a merge", s.call(s.alice, "POST", "/api/v1/contacts/merge/preview", merge, 409))
	nothing("merging", s.call(s.alice, "POST", "/api/v1/contacts/merge", merge, 409))
	nothing("a group", s.call(s.alice, "POST", "/api/v1/contact-groups", fmt.Sprintf(`{"addressBookId":%d,"name":"Both","members":[%d,%d]}`, s.books[0], zoe[0].ID, zoe[1].ID), 409))
}

// A file from one provider comes completely into the account at the next one, although all of it is known.
func TestImportFromOneAccountToTheOther(t *testing.T) {
	t.Parallel()
	s := newTwoServers(t)
	file := davtest.Event("event-one", "20260105T090000Z", "Meeting one")
	i := decode[transfer.Import](t, s.uploadImport(s.alice, 201, file))
	base := "/api/v1/import/" + i.ID
	preview := func(target string) transfer.Preview {
		t.Helper()
		return decode[[]transfer.Preview](t, s.call(s.alice, "POST", base+"/preview", `{"targets":[`+target+`]}`, 200))[0]
	}
	into, made := fmt.Sprintf(`{"collectionId":%d}`, s.work[1]), func(i int) string {
		return fmt.Sprintf(`{"newName":"Moved","color":"#112233","accountId":%d}`, s.accounts[i])
	}
	if p := preview(into); p.New != 1 || p.Elsewhere != 0 {
		t.Errorf("into the other account: %+v", p)
	}
	if p := preview(made(1)); p.New != 1 {
		t.Errorf("into a new calendar of the other account: %+v", p)
	}
	if p := preview(made(0)); p.New != 0 || p.Elsewhere != 1 {
		t.Errorf("into a new calendar of the same account: %+v", p)
	}
	done := func(state transfer.State) {
		t.Helper()
		s.until(string(state), func() bool {
			return decode[currentImport](t, s.call(s.alice, "GET", "/api/v1/import", "", 200)).Import.State == state
		})
	}
	s.call(s.alice, "POST", base+"/start", `{"targets":[`+made(1)+`]}`, 200)
	done(transfer.Done)
	if got := s.changes[0].take(); len(got) != 0 {
		t.Errorf("the first server was asked for %q", got)
	}
	var account int64
	if err := s.db.QueryRow(`SELECT account_id FROM dav_collections WHERE name = 'Moved'`).Scan(&account); err != nil || account != s.accounts[1] {
		t.Errorf("the new calendar is in account %d, %v", account, err)
	}
	s.call(s.alice, "POST", base+"/undo", "", 200)
	done(transfer.Undone)
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM dav_collections WHERE name = 'Moved'`).Scan(&account); err != nil || account != 0 {
		t.Errorf("the new calendar is still there: %v", err)
	}
	if got := s.changes[0].take(); len(got) != 0 {
		t.Errorf("undoing asked the first server for %q", got)
	}
}

// Pausing, reading only and deleting are about one account.
func TestOneAccountOfTwo(t *testing.T) {
	t.Parallel()
	s := newTwoServers(t)
	club := fmt.Sprint("/api/v1/accounts/", s.accounts[1])
	create := func(i, want int) string {
		t.Helper()
		return s.call(s.alice, "POST", "/api/v1/calendar/events"+inZone, fmt.Sprintf(`{"calendarId":%d,%s}`, s.work[i], times), want).Body.String()
	}
	for change, back := range map[string]string{`{"readOnly":true}`: `{"readOnly":false}`, `{"enabled":false}`: `{"enabled":true}`} {
		s.call(s.alice, "PATCH", club, change, 200)
		for i, c := range s.calendars(s.alice).Calendars { // by name
			if c.ReadOnly != (i == 1) || c.ServerReadOnly {
				t.Errorf("%s: %+v", change, c)
			}
		}
		create(0, 201)
		create(1, 403)
		s.call(s.alice, "POST", "/api/v1/calendars", fmt.Sprintf(`{"accountId":%d,"name":"New","color":"#112233"}`, s.accounts[1]), 403)
		if got := s.changes[1].take(); len(got) != 0 {
			t.Errorf("%s: the server was asked for %q", change, got)
		}
		s.call(s.alice, "PATCH", club, back, 200)
		s.ready()
		create(1, 201)
		s.changes[1].take()
	}

	// Invitations go into a calendar of any account. The first one that can be changed is the usual one.
	next := func() int64 {
		t.Helper()
		id, err := queries.New(s.db).InvitationCalendar(t.Context(), 1)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	if next() != s.work[0] {
		t.Error("not the first one")
	}
	s.call(s.alice, "PATCH", fmt.Sprint("/api/v1/accounts/", s.accounts[0]), `{"readOnly":true}`, 200)
	if next() != s.work[1] {
		t.Error("not one of the other account")
	}

	s.call(s.bob, "PATCH", club, `{"name":"x"}`, 404)
	s.call(s.bob, "DELETE", club, "", 404)
	s.call(s.alice, "DELETE", club, "", 204)
	got := s.calendars(s.alice)
	if names(got.Calendars) != "Work one" || len(got.Statuses) != 1 || got.Statuses[0].AccountID != s.accounts[0] {
		t.Errorf("%+v", got)
	}
	if got := s.changes[1].take(); len(got) != 0 {
		t.Errorf("deleting the account asked its server for %q", got)
	}
}

// Finding a server only asks the domain, and offers what it says.
func TestFindingACalendarServer(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	s.opts.Finder = &dav.Finder{HTTP: &http.Client{Transport: http.NewFileTransport(http.Dir(t.TempDir()))}, // knows nothing
		LookupTXT: func(context.Context, string) ([]string, error) { return nil, nil },
		LookupSRV: func(_ context.Context, service, _, name string) (string, []*net.SRV, error) {
			host := map[string]string{"caldavs two.test": "cal.two.test.", "carddavs two.test": "card.two.test.", "caldavs one.test": "dav.one.test.", "carddavs one.test": "dav.one.test.", "carddavs book.test": "dav.book.test."}[service+" "+name]
			if host == "" {
				return "", nil, errors.New("no such record")
			}
			return "", []*net.SRV{{Target: host, Port: 443}}, nil
		}}
	s.h = New(s.opts)
	const path = "/api/v1/accounts/calendar-server"
	for of, want := range map[string]foundCalendarServer{
		"ann@two.test": {"https://cal.two.test/", "https://card.two.test/"}, " ONE.test ": {"https://dav.one.test/", ""}, "ann@book.test": {"https://dav.book.test/", ""},
	} {
		if got := decode[foundCalendarServer](t, s.call(s.alice, "POST", path, fmt.Sprintf(`{"of":%q}`, of), 200)); got != want {
			t.Errorf("%s: %+v", of, got)
		}
	}
	if body := s.call(s.alice, "POST", path, `{"of":"ann@nothing.test"}`, 404).Body.String(); !strings.Contains(body, "calendarNotFound") || !strings.Contains(body, "nothing.test") {
		t.Error(body)
	}
	for _, bad := range []string{"", "ann", "ann@", "a b.test", "https://x.test/", "x.test:80", "127.0.0.1/x"} {
		s.call(s.alice, "POST", path, fmt.Sprintf(`{"of":%q}`, bad), 400)
	}
	s.call(nil, "POST", path, `{"of":"two.test"}`, 401)
}

// The password never goes to a server that it was not entered for, neither when saving nor when trying.
func TestCalendarPasswordStaysWithItsServer(t *testing.T) {
	t.Parallel()
	s := newTwoServers(t)
	var visits atomic.Int32
	evil := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { visits.Add(1) }))
	defer evil.Close()
	club := fmt.Sprint("/api/v1/accounts/", s.accounts[1])
	for _, dav := range []string{
		fmt.Sprintf(`{"address":%q}`, evil.URL), fmt.Sprintf(`{"contactsAddress":%q}`, evil.URL), `{"username":"eve"}`, `{"alsoTo":["https://evil.test"]}`,
	} {
		if body := s.call(s.alice, "PATCH", club, `{"dav":`+dav+`}`, 400).Body.String(); !strings.Contains(body, "passwordNeeded") {
			t.Errorf("%s: %s", dav, body)
		}
	}
	try := fmt.Sprintf(`{"accountId":%d,"dav":{"address":%q,"username":"alice"}}`, s.accounts[1], evil.URL)
	s.call(s.alice, "POST", "/api/v1/accounts/test", try, 400)
	if n := visits.Load(); n != 0 {
		t.Errorf("the other server got %d requests", n)
	}
	// Trying what is stored needs no password, and says how it went.
	try = fmt.Sprintf(`{"accountId":%d,"dav":{"address":%q,"username":"alice"}}`, s.accounts[1], s.sims[1].URL)
	if got := decode[accountTestResult](t, s.call(s.alice, "POST", "/api/v1/accounts/test", try, 200)); got.DAV == nil || !got.DAV.OK || got.IMAP != nil || got.SMTP != nil {
		t.Errorf("%+v", got)
	}
	s.sims[1].Close()
	if got := decode[accountTestResult](t, s.call(s.alice, "POST", "/api/v1/accounts/test", try, 200)); got.DAV == nil || got.DAV.OK || got.DAV.Error == nil {
		t.Errorf("%+v", got)
	}
	// Another name needs no server, and takes nothing away.
	s.call(s.alice, "PATCH", club, `{"name":"Choir"}`, 200)
	if got := s.calendars(s.alice).Calendars; len(got) != 2 {
		t.Errorf("%+v", got)
	}
}
