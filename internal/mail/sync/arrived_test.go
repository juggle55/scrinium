package mailsync

import (
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/juggle55/scrinium/internal/mail/cache"
)

// arrivals collects the subjects of what the sync announces, in order.
type arrivals struct {
	mu   sync.Mutex
	list []string
}

func (a *arrivals) String() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return strings.Join(a.list, " ")
}

func recordArrivals(e *env) *arrivals {
	a := &arrivals{}
	e.manager.opts.Arrived = func(user, account int64, list []Arrival) {
		a.mu.Lock()
		defer a.mu.Unlock()
		if user != userID || account != e.account.ID && e.account.ID != 0 {
			e.t.Errorf("user %d, account %d", user, account)
		}
		for _, m := range list {
			var subject string
			if err := e.db.QueryRow(`SELECT subject FROM messages WHERE id = ?`, m.ID).Scan(&subject); err != nil {
				e.t.Error(err)
			}
			a.list = append(a.list, subject)
		}
	}
	return a
}

// send stores a message as another program or the mail server would.
func send(e *env, c *imapclient.Client, mailbox, subject string, at time.Time, flags ...imap.Flag) {
	e.t.Helper()
	body := fmt.Sprintf("From: Bob <bob@x.test>\r\nMessage-ID: <%s@x.test>\r\nSubject: %s\r\n\r\nHello\r\n", subject, subject)
	cmd := c.Append(mailbox, int64(len(body)), &imap.AppendOptions{Time: at, Flags: flags})
	_, err := cmd.Write([]byte(body))
	e.must(err)
	e.must(cmd.Close())
	_, err = cmd.Wait()
	e.must(err)
}

func testArrivals(t *testing.T, e *env, c *imapclient.Client, user, password string) {
	got := recordArrivals(e)
	now := time.Now()
	for _, folder := range []string{"Work", "Junk", "Sent"} {
		c.Create(folder, nil).Wait() //nolint:errcheck // may exist
	}
	send(e, c, "INBOX", "old", now)
	e.startAs(user, password)
	e.eventuallyList("INBOX", "old*")
	e.eventuallyState(Idle)

	send(e, c, "INBOX", "new", now)
	e.eventually("arrived", got.String, "new")
	send(e, c, "Sent", "tomyself", now, imap.FlagSeen)
	e.eventuallyList("Sent", "tomyself")
	send(e, c, "INBOX", "tomyself", now)
	e.eventually("arrived", got.String, "new tomyself")

	send(e, c, "INBOX", "seen", now, imap.FlagSeen)
	send(e, c, "INBOX", "lastweek", now.Add(-7*24*time.Hour))
	send(e, c, "Junk", "spam", now)
	send(e, c, "Work", "sorted", now)
	e.eventuallyList("Junk", "spam*")
	e.eventuallyList("Work", "sorted*")
	e.eventuallyList("INBOX", "lastweek* seen tomyself* new* old*")

	// Moved into the inbox: by Scrinium, and by another program.
	inbox := e.box("INBOX")
	e.mustAct(Request{Action: Move, MailboxID: inbox, IDs: e.ids("sorted")})
	_, err := c.Select("Junk", nil).Wait()
	e.must(err)
	_, err = c.Copy(imap.UIDSetNum(1), "INBOX").Wait()
	e.must(err)
	e.eventually("moved", func() string { l := strings.Fields(e.list("INBOX")); slices.Sort(l); return strings.Join(l, " ") },
		"lastweek* new* old* seen sorted* spam* tomyself*")

	send(e, c, "INBOX", "last", now)
	e.eventually("arrived", got.String, "new tomyself last")

	// What came while Scrinium was not running.
	e.manager.Close()
	send(e, c, "INBOX", "meanwhile", now)
	e.must(e.manager.Start())
	e.eventually("arrived", got.String, "new tomyself last meanwhile")
	e.manager.Close()
	e.must(e.manager.Start())
	e.eventuallyState(Idle)
	if got.String() != "new tomyself last meanwhile" {
		t.Errorf("announced again: %s", got)
	}
}

func TestArrivals(t *testing.T) {
	e := newEnvWith(t, imap.CapUIDPlus, imap.CapMove)
	testArrivals(t, e, e.client("INBOX"), username, password)
}

func TestArrivalsOnRealServers(t *testing.T) {
	for _, s := range []struct {
		env, password string
		port          int
	}{{"SCRINIUM_TEST_GREENMAIL", "x", 3143}, {"SCRINIUM_TEST_DOVECOT", "pass", 31143}} {
		t.Run(s.env, func(t *testing.T) {
			if os.Getenv(s.env) == "" {
				t.Skip("not running")
			}
			e := newEnv(t)
			user := fmt.Sprint("arrive", time.Now().UnixNano())
			c, err := imapclient.DialInsecure(fmt.Sprintf("localhost:%d", s.port), nil)
			e.must(err)
			defer c.Close()
			e.must(c.Login(user, s.password).Wait())
			e.addr.Port = s.port
			testArrivals(t, e, c, user, s.password)
		})
	}
}

// All UIDs change, for example after the provider has moved to a new server.
func TestNoArrivalsAfterUIDValidityChange(t *testing.T) {
	e := newEnv(t)
	got := recordArrivals(e)
	c := e.client("INBOX")
	send(e, c, "INBOX", "one", time.Now())
	e.start(password)
	e.eventuallyState(Idle)
	c.Close()
	e.manager.Close()
	_, err := e.db.Exec(`UPDATE mailboxes SET uidvalidity = 99`)
	e.must(err)
	e.must(e.manager.Start())
	e.eventually("uidvalidity", func() string {
		var n int
		e.must(e.db.QueryRow(`SELECT COALESCE(uidvalidity, 99) = 99 FROM mailboxes WHERE name = 'INBOX'`).Scan(&n))
		return fmt.Sprint(n)
	}, "0")
	e.eventuallyList("INBOX", "one*")
	if got.String() != "" {
		t.Errorf("announced %s", got)
	}
}

// Gmail has a copy of every message in "All Mail", which is the archive there.
func TestUnknownWithAllMail(t *testing.T) {
	e := newEnv(t)
	e.must(e.user.Create("Archive", nil))
	e.deliver("Archive", "one", "")
	e.start(password)
	e.eventuallyList("Archive", "one*")
	e.deliver("INBOX", "one", "")
	e.eventuallyList("INBOX", "one*")
	_, err := e.db.Exec(`DELETE FROM messages WHERE mailbox_id = ?`, e.box("INBOX"))
	e.must(err)
	for everything, want := range map[bool]int{true: 1, false: 0} {
		list := []cache.Envelope{{UID: 50, MessageID: "one@test"}}
		unknown, err := e.cache.Unknown(t.Context(), e.account.ID, e.box("INBOX"), list, everything)
		if err != nil || len(unknown) != want {
			t.Errorf("everything %v: %d unknown, %v", everything, len(unknown), err)
		}
	}
}

// testBurst delivers many messages while the sync is busy with the first ones.
// Each has to be announced exactly once, whichever connection sees it first.
func testBurst(t *testing.T, e *env, c *imapclient.Client, user, password string) {
	got := recordArrivals(e)
	e.startAs(user, password)
	e.eventuallyState(Idle)
	const n = 60
	var want []string
	for i := range n {
		subject := fmt.Sprintf("b%02d", i)
		want = append(want, subject)
		send(e, c, "INBOX", subject, time.Now())
		e.manager.Poke(e.account.ID) // the other connection looks, too
	}
	e.eventually("announced", func() string {
		list := strings.Fields(got.String())
		slices.Sort(list)
		return strings.Join(list, " ")
	}, strings.Join(want, " "))
}

func TestBurst(t *testing.T) {
	e := newEnv(t)
	testBurst(t, e, e.client("INBOX"), username, password)
}

func TestBurstOnRealServers(t *testing.T) {
	for _, s := range []struct {
		env, password string
		port          int
	}{{"SCRINIUM_TEST_GREENMAIL", "x", 3143}, {"SCRINIUM_TEST_DOVECOT", "pass", 31143}} {
		t.Run(s.env, func(t *testing.T) {
			if os.Getenv(s.env) == "" {
				t.Skip("not running")
			}
			e := newEnv(t)
			user := fmt.Sprint("burst", time.Now().UnixNano())
			c, err := imapclient.DialInsecure(fmt.Sprintf("localhost:%d", s.port), nil)
			e.must(err)
			defer c.Close()
			e.must(c.Login(user, s.password).Wait())
			e.addr.Port = s.port
			testBurst(t, e, c, user, s.password)
		})
	}
}

// Mail can arrive while older messages are loaded, or while the inbox is synced.
// Whoever finds it first must not hide that it is new.
func TestArrivalsBetweenTwoSteps(t *testing.T) {
	e := newEnv(t)
	got := recordArrivals(e)
	c := e.client("INBOX")
	send(e, c, "INBOX", "old", time.Now())
	e.start(password)
	e.eventuallyState(Idle)
	e.manager.Close() // from here on, step by step

	account, err := e.store.ForSync(t.Context(), e.account.ID)
	e.must(err)
	w := &worker{id: e.account.ID, userID: userID, server: account.IMAP, cache: e.cache, opts: e.manager.opts, log: slog.Default(),
		publish: e.hub.Publish, report: func(int64, Status) {}}
	conn, err := w.connect(t.Context())
	e.must(err)
	defer conn.Close()
	inbox, _, err := w.syncFolders(t.Context(), conn)
	e.must(err)
	e.must(w.syncInbox(t.Context(), conn, inbox))

	// While loading older messages.
	send(e, c, "INBOX", "one", time.Now())
	_, err = w.backfill(t.Context(), conn, inbox, &w.inboxMu, time.Now().Add(time.Minute))
	e.must(err)
	e.must(w.syncInbox(t.Context(), conn, inbox))
	if got.String() != "one" {
		t.Errorf("announced %q", got)
	}

	// While syncing: one is gone, so all are compared, and just then two more come.
	e.must(c.Store(imap.UIDSetNum(1), &imap.StoreFlags{Op: imap.StoreFlagsAdd, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close())
	e.must(c.Expunge().Close())
	other := e.client("INBOX")
	var once sync.Once
	e.onSearch = func(*imap.SearchCriteria) {
		once.Do(func() {
			send(e, other, "INBOX", "two", time.Now())
			send(e, other, "INBOX", "three", time.Now())
		})
	}
	e.must(w.syncInbox(t.Context(), conn, inbox))
	_, err = w.backfill(t.Context(), conn, inbox, &w.inboxMu, time.Now().Add(time.Minute))
	e.must(err)
	e.must(w.syncInbox(t.Context(), conn, inbox))
	if list := strings.Fields(got.String()); len(list) != 3 || !slices.Contains(list, "two") || !slices.Contains(list, "three") {
		t.Errorf("announced %q", got)
	}
	e.eventuallyList("INBOX", "three* two* one*")
}
