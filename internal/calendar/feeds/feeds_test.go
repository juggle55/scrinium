package feeds

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/contacts"
	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/davstore/storetest"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/publicnet"
	"github.com/juggle55/scrinium/internal/secrets"
)

// secret is in every address, and must be nowhere else.
const secret = "token-4711"

type bench struct {
	*storetest.Bench
	*Service
	calendars *calendar.Store
	url       string
	answer    http.HandlerFunc
	asked     []http.Header
	log       bytes.Buffer
	clock     time.Time
}

func file1(events ...string) string {
	return "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:x\r\nX-WR-CALNAME:School holidays\r\nX-APPLE-CALENDAR-COLOR:#aabbccff\r\n" + strings.Join(events, "") + "END:VCALENDAR\r\n"
}

func event(uid, title string, lines ...string) string {
	return "BEGIN:VEVENT\r\nUID:" + uid + "\r\nDTSTAMP:" + time.Now().UTC().Format("20060102T150405Z") + "\r\nDTSTART:20260601T090000Z\r\nDTEND:20260601T100000Z\r\nSUMMARY:" + title + "\r\n" +
		strings.Join(append(lines, ""), "\r\n") + "END:VEVENT\r\n"
}

func text(s string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, s) }
}

func start(t *testing.T) *bench {
	t.Helper()
	sim := davtest.NewSim(t)
	sim.Set("alice", "a", "Work")
	b := &bench{Bench: storetest.New(t, sim.URL, calendar.Kind, contacts.Kind), clock: time.Now()}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b.asked = append(b.asked, r.Header)
		b.answer(w, r)
	}))
	t.Cleanup(srv.Close)
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())
	box, err := secrets.New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	b.Service = New(b.Store, box, events.NewHub(), Options{Allowed: func(netip.Addr) bool { return true }, Roots: roots})
	b.now = func() time.Time { return b.clock }
	b.calendars, b.url = calendar.NewStore(b.Store), srv.URL+"/"+secret+".ics"
	b.answer = text(file1(event("1", "Easter"), event("2", "Summer")))
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&b.log, nil)))
	t.Cleanup(func() {
		slog.SetDefault(before)
		if strings.Contains(b.log.String(), secret) {
			t.Errorf("the address is in the log: %s", b.log.String())
		}
	})
	return b
}

func (b *bench) subscribe() int64 {
	b.T.Helper()
	id, err := b.Subscribe(b.T.Context(), 1, NewSubscription{Address: b.url, Name: "Holidays", Color: "#112233"})
	if err != nil {
		b.T.Fatal(err)
	}
	return id
}

func (b *bench) titles(userID int64) string {
	b.T.Helper()
	p, err := b.calendars.Events(b.T.Context(), userID, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), time.UTC)
	if err != nil {
		b.T.Fatal(err)
	}
	var out []string
	for _, e := range p.Events {
		out = append(out, e.Title)
	}
	return strings.Join(out, ",")
}

// one returns the only calendar that comes from an address.
func (b *bench) one() calendar.Calendar {
	b.T.Helper()
	list, err := b.calendars.Calendars(b.T.Context(), 1)
	if err != nil {
		b.T.Fatal(err)
	}
	for _, c := range list {
		if c.Subscription != nil {
			return c
		}
	}
	b.T.Fatalf("no subscription in %+v", list)
	return calendar.Calendar{}
}

// after lets time pass and loads what is due, which is one calendar or none.
func (b *bench) after(wait time.Duration) (loaded bool) {
	b.T.Helper()
	b.clock = b.clock.Add(wait)
	before := len(b.asked)
	for {
		wait, err := b.next(b.T.Context())
		if err != nil {
			b.T.Fatal(err)
		}
		if wait > 0 || len(b.asked)-before > 10 {
			return len(b.asked) > before
		}
	}
}

func TestSubscribing(t *testing.T) {
	b := start(t)
	p, err := b.Look(t.Context(), 1, strings.Replace(b.url, "https:", "webcal:", 1))
	if err != nil || p != (Preview{Name: "School holidays", Color: "#aabbcc", Host: "127.0.0.1", Events: 2}) {
		t.Fatalf("%+v, %v", p, err)
	}
	if n := b.Count(`SELECT COUNT(*) FROM accounts`); n != 0 {
		t.Error("looking has stored something")
	}
	id := b.subscribe()
	if got := b.titles(1) + "|" + b.titles(2); got != "Easter,Summer|" {
		t.Errorf("got %s", got)
	}
	c := b.one()
	if c.ID != id || c.Name != "Holidays" || c.Color != "#112233" || !c.ReadOnly || !c.ServerReadOnly || c.Subscription.Host != "127.0.0.1" || c.Subscription.LastSuccess == "" || c.Subscription.Remind {
		t.Errorf("%+v %+v", c, c.Subscription)
	}
	if n := b.Count(`SELECT COUNT(*) FROM subscriptions WHERE instr(address_enc, '` + secret + `')`); n != 0 {
		t.Error("the address is not sealed")
	}
	if a := b.AccountOf(1); a != 0 {
		t.Errorf("an account has appeared: %d", a)
	}
	name, bad, remind := "Free", "red", true
	if err := b.Change(t.Context(), 1, id, Change{Name: &name, Remind: &remind}); err != nil {
		t.Fatal(err)
	}
	if c := b.one(); c.Name != "Free" || c.Color != "#112233" || !c.Subscription.Remind {
		t.Errorf("%+v", c)
	}
	var wrong *invalid.Error
	if err := b.Change(t.Context(), 1, id, Change{Color: &bad}); !errors.As(err, &wrong) {
		t.Errorf("a bad colour: %v", err)
	}
	if err := b.Change(t.Context(), 2, id, Change{Name: &name}); !errors.Is(err, davstore.ErrNoCollection) {
		t.Errorf("someone else: %v", err)
	}
	if err := b.Remove(t.Context(), 2, id); !errors.Is(err, davstore.ErrNoCollection) {
		t.Errorf("someone else: %v", err)
	}
	if err := b.Remove(t.Context(), 1, id); err != nil {
		t.Fatal(err)
	}
	if n := b.Count(`SELECT (SELECT COUNT(*) FROM accounts) + (SELECT COUNT(*) FROM dav_collections) + (SELECT COUNT(*) FROM subscriptions) + (SELECT COUNT(*) FROM events) + (SELECT COUNT(*) FROM event_search)`); n != 0 {
		t.Errorf("%d rows are left", n)
	}
}

func TestLoadingAgain(t *testing.T) {
	b := start(t)
	body, etag := file1(event("1", "Easter"), event("2", "Summer")), `"v1"`
	b.answer = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", etag)
		w.Header().Set("Last-Modified", "Mon, 01 Jun 2026 00:00:00 GMT")
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		fmt.Fprint(w, body)
	}
	b.subscribe()
	first := b.Count(`SELECT object_id FROM events AS e JOIN dav_objects AS o ON o.id = e.object_id WHERE uid = '1'`)
	if b.after(5 * time.Hour) {
		t.Error("too early")
	}
	if !b.after(time.Hour) {
		t.Error("not after six hours")
	}
	if h := b.asked[len(b.asked)-1]; h.Get("If-None-Match") != `"v1"` || h.Get("If-Modified-Since") == "" || h.Get("Cookie") != "" || h.Get("User-Agent") != "Scrinium" {
		t.Errorf("%v", h)
	}
	if b.titles(1) != "Easter,Summer" {
		t.Error("nothing has changed")
	}
	// One stays, although it was written anew, one changes, one goes and one comes.
	body, etag = file1(event("1", "Easter"), event("3", "Autumn")), `"v2"`
	b.after(6 * time.Hour)
	if got := b.titles(1); got != "Easter,Autumn" && got != "Autumn,Easter" {
		t.Errorf("got %s", got)
	}
	if now := b.Count(`SELECT object_id FROM events AS e JOIN dav_objects AS o ON o.id = e.object_id WHERE uid = '1'`); now != first {
		t.Error("the event that stays has another id")
	}
	b.CheckIndex("after loading again")
}

func TestHowOften(t *testing.T) {
	for lines, want := range map[string]time.Duration{
		"": 6 * time.Hour, "REFRESH-INTERVAL;VALUE=DURATION:PT2H\r\n": 2 * time.Hour, "X-PUBLISHED-TTL:P1D\r\n": 24 * time.Hour,
		"X-PUBLISHED-TTL:PT1M\r\n": time.Hour, "REFRESH-INTERVAL:P1000D\r\n": 7 * 24 * time.Hour, "REFRESH-INTERVAL:-PT5H\r\n": 6 * time.Hour, "REFRESH-INTERVAL:often\r\n": 6 * time.Hour,
	} {
		c, err := read([]byte(strings.Replace(file1(event("1", "x")), "PRODID:x\r\n", "PRODID:x\r\n"+lines, 1)), time.Now())
		if err != nil || c.every != want {
			t.Errorf("%q: %v, want %v (%v)", lines, c.every, want, err)
		}
	}
}

// What the user has chosen counts more than the file, from the last time on.
func TestChosenPace(t *testing.T) {
	b := start(t)
	b.answer = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", "x")
		if r.Header.Get("If-None-Match") != "" {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		fmt.Fprint(w, strings.Replace(file1(event("1", "x")), "PRODID:x\r\n", "PRODID:x\r\nX-PUBLISHED-TTL:PT2H\r\n", 1))
	}
	choose := func(minutes int) {
		t.Helper()
		b.Exec(fmt.Sprintf(`UPDATE user_settings SET sync_feeds_minutes = %d WHERE user_id = 1`, minutes))
		if err := b.Service.PaceChanged(t.Context(), 1, minutes); err != nil {
			t.Fatal(err)
		}
	}
	every := func(hours time.Duration) {
		t.Helper()
		for range 2 {
			if b.after(hours*time.Hour - time.Minute) {
				t.Errorf("sooner than after %d hours", hours)
			}
			if !b.after(time.Minute) {
				t.Errorf("not after %d hours", hours)
			}
		}
	}
	choose(1440)
	b.subscribe()
	every(24)
	choose(60)
	every(1)
	// Back and forth does not ask more often.
	for range 3 {
		choose(1440)
		choose(60)
		if b.after(time.Minute) {
			t.Error("asked again because of the choice")
		}
	}
	b.after(time.Hour)
	choose(0)
	every(2)
	// One that is overdue with the new choice comes at once.
	choose(1440)
	b.after(3 * time.Hour)
	choose(60)
	if !b.after(0) {
		t.Error("it goes on waiting")
	}
	// Trouble does not count from the last success, which is long ago.
	b.answer = http.NotFound
	b.after(time.Hour)
	choose(360)
	if b.after(30 * time.Minute) {
		t.Error("asked again too early after an error")
	}
}

func TestTrouble(t *testing.T) {
	b := start(t)
	b.subscribe()
	b.answer = http.NotFound
	b.after(6 * time.Hour)
	c := b.one()
	if b.titles(1) != "Easter,Summer" || !strings.Contains(c.Subscription.LastError.String(), "404") || c.Subscription.LastSuccess == "" {
		t.Errorf("%s %+v", b.titles(1), c.Subscription)
	}
	// Less and less often: after one hour, two, four, eight, sixteen, and then once a day.
	var waits []time.Duration
	for last := b.clock; len(waits) < 7; {
		if b.after(time.Hour) {
			waits, last = append(waits, b.clock.Sub(last)), b.clock
		}
	}
	if got := fmt.Sprint(waits); got != "[1h0m0s 2h0m0s 4h0m0s 8h0m0s 16h0m0s 24h0m0s 24h0m0s]" {
		t.Errorf("waits %s", got)
	}
	b.answer = text(file1(event("9", "Back")))
	b.after(24 * time.Hour)
	if c := b.one(); b.titles(1) != "Back" || c.Subscription.LastError != nil {
		t.Errorf("%s %+v", b.titles(1), c.Subscription)
	}
	if b.after(5*time.Hour) || !b.after(time.Hour) {
		t.Error("it does not go back to six hours")
	}
	// A clock that was wrong when it was loaded.
	b.clock = b.clock.AddDate(-1, 0, 0)
	if !b.after(0) {
		t.Error("it waits for a year")
	}
	// Another key.
	box, err := secrets.New(bytes.Repeat([]byte{1}, 32))
	if err != nil {
		t.Fatal(err)
	}
	b.box = box
	b.after(7 * time.Hour)
	if got := b.one().Subscription.LastError.String(); !strings.Contains(got, "secret key") {
		t.Errorf("got %s", got)
	}
}

func TestWhatIsRefused(t *testing.T) {
	b := start(t)
	many := func(n int) string {
		var s strings.Builder
		for i := range n {
			s.WriteString("BEGIN:VEVENT\r\nUID:" + fmt.Sprint(i) + "\r\nDTSTART:20260601T090000Z\r\nEND:VEVENT\r\n")
		}
		return file1(s.String())
	}
	redirect := func(to string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, to, http.StatusFound) }
	}
	for name, tt := range map[string]struct {
		address string // or b.url
		answer  http.HandlerFunc
		want    string
	}{
		"http":                       {"http://example.com/" + secret, nil, "begins with https"},
		"a file":                     {"file:///etc/" + secret, nil, "begins with https"},
		"no address":                 {secret, nil, "begins with https"},
		"a broken address":           {"https://[" + secret, nil, "begins with https"},
		"a password":                 {"https://me:" + secret + "@example.com/", nil, "password"},
		"a name that does not exist": {"https://nothing.invalid/" + secret, nil, "nothing.invalid does not exist"},
		"gone":                       {"", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(410) }, "410"},
		"304 without a reason":       {"", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(304) }, "304"},
		"a page":                     {"", text("<html>BEGIN:VCALENDAR</html>"), "no calendar"},
		"nothing":                    {"", text(""), "no calendar"},
		"contacts":                   {"", text("BEGIN:VCARD\r\nEND:VCARD\r\n"), "no calendar"},
		"6 MB":                       {"", text("BEGIN:VCALENDAR\r\n" + strings.Repeat("X-A:b\r\n", 900_000)), "too large"},
		"6 MB, but small on the way": {"", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Encoding", "gzip")
			z := gzip.NewWriter(w)
			fmt.Fprint(z, "BEGIN:VCALENDAR\r\n"+strings.Repeat("X-A:b\r\n", 900_000))
			z.Close()
		}, "too large"},
		"10,001 events":         {"", text(many(10_001)), "too large"},
		"a redirect to http":    {"", redirect("http://example.com/" + secret), "does not follow"},
		"a redirect with login": {"", redirect("https://a:b@example.com/" + secret), "does not follow"},
		"a circle":              {"", redirect("/" + secret), "does not follow"},
		"a broken redirect":     {"", redirect("https://[" + secret), "does not answer"},
	} {
		t.Run(name, func(t *testing.T) {
			clear(b.tried)
			b.answer = tt.answer
			address := tt.address
			if address == "" {
				address = b.url
			}
			_, err := b.Look(t.Context(), 1, address)
			_, err2 := b.Subscribe(t.Context(), 1, NewSubscription{Address: address, Name: "x", Color: "#000000"})
			for _, err := range []error{err, err2} {
				if err == nil || !strings.Contains(err.Error(), tt.want) || strings.Contains(err.Error(), secret) {
					t.Errorf("got %v, want %s", err, tt.want)
				}
			}
		})
	}
	if n := b.Count(`SELECT (SELECT COUNT(*) FROM accounts) + (SELECT COUNT(*) FROM subscriptions)`); n != 0 {
		t.Errorf("%d rows", n)
	}
	// Up to the limit it works, and in a reasonable time.
	b.answer = text(many(10_000))
	begun := time.Now()
	b.subscribe()
	t.Logf("10,000 events in %v", time.Since(begun))
	if n := b.Count(`SELECT COUNT(*) FROM events`); n != 10_000 {
		t.Errorf("%d events", n)
	}
}

// TestPrivateAddresses uses the rule that counts outside of tests, also for a redirect.
func TestPrivateAddresses(t *testing.T) {
	b := start(t)
	public := b.loader
	b.loader = newLoader(publicnet.Contains, nil)
	for _, address := range []string{b.url, "https://localhost/" + secret, "https://10.0.0.1/", "https://[::1]/", "https://169.254.169.254/latest"} {
		if _, err := b.Look(t.Context(), 1, address); err == nil || !strings.Contains(err.Error(), "private network") {
			t.Errorf("%s: %v", address, err)
		}
	}
	if len(b.asked) != 0 {
		t.Error("something was asked")
	}
	// The first address is all right, and the second one is not.
	b.loader = public
	hosts := 0
	b.loader.http.Transport.(*http.Transport).DialContext = publicnet.Transport(func(netip.Addr) bool { hosts++; return hosts == 1 }).DialContext
	b.answer = func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/other", http.StatusFound) }
	if _, err := b.Look(t.Context(), 1, b.url); err == nil || !strings.Contains(err.Error(), "private network") || len(b.asked) != 1 {
		t.Errorf("a redirect: %v after %d requests", err, len(b.asked))
	}
}

func TestLimits(t *testing.T) {
	b := start(t)
	for range tries {
		if _, err := b.Look(t.Context(), 1, b.url); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := b.Look(t.Context(), 1, b.url); err == nil || !strings.Contains(err.Error(), "Too many") {
		t.Errorf("got %v", err)
	}
	if _, err := b.Look(t.Context(), 2, b.url); err != nil {
		t.Errorf("someone else: %v", err)
	}
	b.clock = b.clock.Add(period)
	if _, err := b.Look(t.Context(), 1, b.url); err != nil {
		t.Errorf("later: %v", err)
	}
	for range maxFeeds {
		clear(b.tried)
		b.subscribe()
	}
	clear(b.tried)
	if _, err := b.Subscribe(t.Context(), 1, NewSubscription{Address: b.url, Name: "x", Color: "#000000"}); err == nil || !strings.Contains(err.Error(), "30") {
		t.Errorf("got %v", err)
	}
}

// TestStrangeContents has what a file can say about the user.
func TestStrangeContents(t *testing.T) {
	b := start(t)
	b.Exec(`INSERT INTO accounts (id, user_id, name, color) VALUES (3, 1, 'a', ''); INSERT INTO logins (id, account_id, username) VALUES (3, 3, 'a'); INSERT INTO mail_settings (account_id, login_id, email, imap_host, smtp_host) VALUES (3, 3, 'me@x.test', 'x', 'x')`)
	alarm := "BEGIN:VALARM\r\nACTION:DISPLAY\r\nDESCRIPTION:x\r\nTRIGGER:-PT15M\r\nEND:VALARM"
	b.answer = text(strings.Replace(file1(
		event("1", "Alarm", alarm),
		event("2", "Invited", "ORGANIZER:mailto:boss@x.test", "ATTENDEE;PARTSTAT=NEEDS-ACTION:mailto:me@x.test"),
		event("3", "Mine", "ORGANIZER:mailto:me@x.test", "ATTENDEE:mailto:you@x.test"),
		event("4", "Declined", "ORGANIZER:mailto:boss@x.test", "ATTENDEE;PARTSTAT=DECLINED:mailto:me@x.test"),
		"BEGIN:VEVENT\r\nUID:5\r\nSUMMARY:Damaged\r\nEND:VEVENT\r\n",
		"BEGIN:VTODO\r\nUID:6\r\nSUMMARY:Task\r\nEND:VTODO\r\n",
	), "PRODID:x\r\n", "PRODID:x\r\nMETHOD:REQUEST\r\n", 1))
	id := b.subscribe()
	c := b.one()
	if c.Unreadable != 1 {
		t.Errorf("%d are damaged", c.Unreadable)
	}
	p, err := b.calendars.Events(t.Context(), 1, time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC), time.UTC)
	if err != nil || len(p.Events) != 4 {
		t.Fatalf("%d events, %v", len(p.Events), err)
	}
	for _, e := range p.Events {
		d, err := b.calendars.Event(t.Context(), 1, e.EventID, e.Key, time.UTC)
		if err != nil || d.Mine != nil || d.SenderID != 0 || d.CanFollow || d.Unsent != 0 || d.Declined || e.Declined {
			t.Errorf("%s: %+v, %v", e.Title, d, err)
		}
		if _, _, err := calendar.NewEditor(b.calendars, b.Sync).Delete(t.Context(), 1, e.EventID, calendar.EventRemoval{ETag: d.ETag}, time.UTC); !errors.Is(err, davstore.ErrReadOnly) && !errors.Is(err, davstore.ErrNoLogin) {
			t.Errorf("deleting: %v", err)
		}
	}
	// An invitation by mail is not about an event of such a calendar.
	if list, err := b.Store.ObjectsByUID(t.Context(), 1, calendar.Kind, "2"); err != nil || len(list) != 0 {
		t.Errorf("%d by UID, %v", len(list), err)
	}
	due := func() int {
		t.Helper()
		list, err := b.calendars.Reminders(t.Context(), 1, time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC), time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		return len(list)
	}
	if n := due(); n != 0 {
		t.Errorf("%d reminders", n)
	}
	remind := true
	if err := b.Change(t.Context(), 1, id, Change{Remind: &remind}); err != nil {
		t.Fatal(err)
	}
	if n := due(); n != 1 {
		t.Errorf("%d reminders after turning them on", n)
	}
	// Shared with someone who wants to be reminded, too.
	b.Exec(fmt.Sprintf(`INSERT INTO shares (owner_id, grantee_id, kind, collection_id, permission, remind, created_at) VALUES (1, 2, 'calendar', %d, 'read', 1, 1767225600000)`, id))
	if got := b.titles(2); !strings.Contains(got, "Alarm") {
		t.Errorf("shared: %s", got)
	}
}

func TestSameUIDTwice(t *testing.T) {
	b := start(t)
	one := file1(event("1", "First"))
	b.answer = text(one + file1(event("1", "Second"), strings.Replace(event("x", "Without"), "UID:x\r\n", "", 1)))
	b.subscribe()
	b.after(6 * time.Hour)
	if got := b.titles(1); got != "First,Second,Without" {
		t.Errorf("got %s", got)
	}
}

// TestTheLoginAndTheSync leave subscribed calendars alone.
func TestTheLoginAndTheSync(t *testing.T) {
	b := start(t)
	id := b.subscribe()
	has := func(when string, want ...string) {
		t.Helper()
		list, err := b.calendars.Calendars(context.Background(), 1)
		var names []string
		for _, c := range list {
			names = append(names, c.Name)
		}
		if err != nil || strings.Join(names, ",") != strings.Join(want, ",") || !strings.Contains(b.titles(1), "Easter") {
			t.Errorf("%s: %v, %s, %v", when, names, b.titles(1), err)
		}
	}
	has("without a login", "Holidays")
	b.Restart() // does not take it for a login
	if b.Status(1) != nil {
		t.Error("the sync works for nobody")
	}
	b.Login(1, "alice", davtest.SimPassword)
	b.Settle()
	has("after the login", "Holidays", "Work")
	b.Login(1, "alice", davtest.SimPassword)
	b.Settle()
	has("after the same login", "Holidays", "Work")
	work := b.CollectionID("Work")
	b.Exec(`UPDATE logins SET username = 'someone else'`)
	b.Login(1, "alice", davtest.SimPassword)
	b.Settle()
	has("after another login", "Holidays", "Work")
	if b.CollectionID("Work") == work {
		t.Error("the calendars of another login have stayed")
	}
	if known, err := b.Store.Known(context.Background(), 1, calendar.Kind); err != nil || len(known) != 0 {
		t.Errorf("an import would take it for known: %v, %v", known, err)
	}
	b.Logout(1)
	has("without the login", "Holidays")
	if a := b.AccountOf(1); a != 0 {
		t.Errorf("account %d is still there", a)
	}
	if n := b.Count(`SELECT id FROM dav_collections`); int64(n) != id {
		t.Error("it has another id")
	}
}
