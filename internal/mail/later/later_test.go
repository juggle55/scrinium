package later

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/connect"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
	"github.com/juggle55/scrinium/internal/secrets"
)

const userID = 1

// bench is a mail server behind a line that can break, the sync, and the service.
type bench struct {
	*testing.T
	db      *sql.DB
	hub     *events.Hub
	cache   *cache.Store
	manager *mailsync.Manager
	service *Service
	other   *imapclient.Client // another mail program
	line    *line
	account int64

	mu    sync.Mutex
	ahead time.Duration // how far our clock is
	told  []string
}

// line passes everything on to a server.
type line struct {
	net.Listener
	server string
	mu     sync.Mutex
	breaks *regexp.Regexp // the connection ends after the server got such a command, once
	down   bool
	conns  []net.Conn
}

func (l *line) set(breaks string, down bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.breaks, l.down = nil, down
	if breaks != "" {
		l.breaks = regexp.MustCompile(breaks)
	}
	if down {
		for _, c := range l.conns {
			c.Close()
		}
	}
}

func (l *line) serve() {
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		l.mu.Lock()
		down := l.down
		l.conns = append(l.conns, c)
		l.mu.Unlock()
		if down {
			c.Close()
			continue
		}
		go l.pass(c)
	}
}

func (l *line) pass(c net.Conn) {
	defer c.Close()
	s, err := net.Dial("tcp", l.server)
	if err != nil {
		return
	}
	defer s.Close()
	var cut sync.Mutex // held while nothing comes back any more
	go func() {
		defer c.Close()
		buf := make([]byte, 32<<10)
		for {
			n, err := s.Read(buf)
			if err != nil {
				return
			}
			cut.Lock()
			_, err = c.Write(buf[:n])
			cut.Unlock()
			if err != nil {
				return
			}
		}
	}()
	in := bufio.NewReader(c)
	for {
		text, err := in.ReadString('\n')
		if err != nil {
			return
		}
		l.mu.Lock()
		hit := l.breaks != nil && l.breaks.MatchString(text)
		if hit {
			l.breaks = nil
			cut.Lock()
		}
		l.mu.Unlock()
		if _, err := io.WriteString(s, text); err != nil {
			return
		}
		if hit {
			time.Sleep(300 * time.Millisecond) // the server does it
			c.Close()
			cut.Unlock()
			return
		}
	}
}

// eachServer runs a test with what servers can offer for moving, and on real ones.
func eachServer(t *testing.T, test func(b *bench)) {
	for name, caps := range map[string][]imap.Cap{
		"move": {imap.CapMove, imap.CapUIDPlus}, "copy": {imap.CapUIDPlus}, "move without a place": {imap.CapMove},
	} {
		t.Run(name, func(t *testing.T) { t.Parallel(); test(newBench(t, caps)) })
	}
	for _, s := range []struct {
		env, password string
		port          int
	}{{"SCRINIUM_TEST_GREENMAIL", "x", 3143}, {"SCRINIUM_TEST_DOVECOT", "pass", 31143}} {
		t.Run(s.env, func(t *testing.T) {
			if os.Getenv(s.env) == "" {
				t.Skip("not running")
			}
			t.Parallel()
			test(benchAt(t, fmt.Sprintf("localhost:%d", s.port), fmt.Sprint("later", time.Now().UnixNano()), s.password))
		})
	}
}

func newBench(t *testing.T, caps []imap.Cap) *bench {
	t.Helper()
	user := imapmemserver.NewUser("alice", "pass")
	must(t, user.Create("INBOX", nil))
	mem := imapmemserver.New()
	mem.AddUser(user)
	set := imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapIdle: {}}
	for _, c := range caps {
		set[c] = struct{}{}
	}
	srv := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return mem.NewSession(), nil, nil
		},
		Caps: set, InsecureAuth: true, Logger: log.New(io.Discard, "", 0),
	})
	l, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	go srv.Serve(l) //nolint:errcheck
	t.Cleanup(func() { srv.Close() })
	return benchAt(t, l.Addr().String(), "alice", "pass")
}

func benchAt(t *testing.T, server, user, password string) *bench {
	t.Helper()
	b := &bench{T: t, hub: events.NewHub()}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	b.line = &line{Listener: l, server: server}
	go b.line.serve()
	t.Cleanup(func() { b.line.set("", true); l.Close() })

	b.other, err = imapclient.DialInsecure(server, nil)
	must(t, err)
	t.Cleanup(func() { b.other.Close() })
	must(t, b.other.Login(user, password).Wait())
	for _, name := range []string{"Work", "Sent"} {
		b.other.Create(name, nil).Wait() //nolint:errcheck // Dovecot has one
	}

	b.db, err = db.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	must(t, err)
	t.Cleanup(func() { b.db.Close() })
	_, err = b.db.Exec(`INSERT INTO users (id, name, password_hash) VALUES (1, 'alice', 'x')`)
	must(t, err)
	box, err := secrets.New(make([]byte, 32))
	must(t, err)
	store := accounts.NewStore(b.db, box)
	b.cache = cache.NewStore(b.db)
	b.manager = mailsync.NewManager(store, b.cache, b.hub, mailsync.Options{Poll: 100 * time.Millisecond, MinBackoff: 20 * time.Millisecond})
	a, err := store.Create(context.Background(), userID, accounts.Settings{
		Email: "alice@example.test", Username: user, Enabled: true,
		IMAPHost: "127.0.0.1", IMAPPort: l.Addr().(*net.TCPAddr).Port, IMAPSecurity: connect.None,
		SMTPHost: "127.0.0.1", SMTPPort: 25, SMTPSecurity: connect.None,
	}, password)
	must(t, err)
	b.account = a.ID
	must(t, b.manager.Start())
	t.Cleanup(b.manager.Close)
	b.begin()
	t.Cleanup(func() { b.service.Close() })
	return b
}

// begin starts a service, as the program does.
func (b *bench) begin() {
	b.Helper()
	b.service = NewService(b.db, b.cache, b.manager, b, b.hub, Options{MinBackoff: 50 * time.Millisecond, MaxBackoff: 200 * time.Millisecond, Settle: 10 * time.Millisecond})
	b.service.now = func() time.Time {
		b.mu.Lock()
		defer b.mu.Unlock()
		return time.Now().Add(b.ahead)
	}
	must(b.T, b.service.Start())
}

func (b *bench) note(what string, ids []int64) {
	list, err := b.cache.Arrivals(context.Background(), userID, ids)
	if err != nil {
		b.Error(err)
	}
	for _, m := range list {
		what += " " + m.Subject
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.told = append(b.told, what)
}
func (b *bench) Returned(_, _ int64, ids []int64)   { b.note("back:", ids) }
func (b *bench) Unanswered(_, _ int64, ids []int64) { b.note("unanswered:", ids) }

func (b *bench) heard() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return strings.Join(b.told, "; ")
}

// pass lets time go by.
func (b *bench) pass(d time.Duration) {
	b.mu.Lock()
	b.ahead += d
	b.mu.Unlock()
	b.service.lookAt(b.account)
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

var old = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

// deliver stores a message that says what it is by its subject. header can name another one.
func (b *bench) deliver(mailbox, subject, header string, at time.Time) {
	b.Helper()
	from := "bob@example.test"
	if mailbox == "Sent" || strings.HasPrefix(subject, "own") {
		from = "alice@example.test"
	}
	body := fmt.Sprintf("From: %s\r\nTo: x@example.test\r\nSubject: %s\r\nMessage-ID: <%s@test>\r\n%s\r\nHello\r\n", from, subject, subject, header)
	cmd := b.other.Append(mailbox, int64(len(body)), &imap.AppendOptions{Time: at, Flags: []imap.Flag{imap.FlagSeen}})
	_, err := cmd.Write([]byte(body))
	must(b.T, err)
	must(b.T, cmd.Close())
	_, err = cmd.Wait()
	must(b.T, err)
}

func answers(subject string) string {
	return fmt.Sprintf("In-Reply-To: <%[1]s@test>\r\nReferences: <%[1]s@test>\r\n", subject)
}

func (b *bench) eventually(what string, got func() string, want string) {
	b.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		g := got()
		if g == want {
			return
		}
		if time.Now().After(deadline) {
			b.Fatalf("%s = %q, want %q (status %+v)", what, g, want, b.manager.Status(b.account))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// folder lists a folder as the pages do, the newest first, unread ones with "*".
func (b *bench) folder(name string) string {
	b.Helper()
	var id int64
	if err := b.db.QueryRow(`SELECT id FROM mailboxes WHERE name = ? OR role = ? ORDER BY role IS NULL LIMIT 1`, name, strings.ToLower(name)).Scan(&id); err != nil {
		return "none"
	}
	p, err := b.cache.Messages(context.Background(), userID, id, false, "", 200)
	if errors.Is(err, cache.ErrNoFolder) { // deleted a moment ago
		return "none"
	}
	must(b.T, err)
	var out []string
	for _, m := range p.Messages {
		s := m.Subject
		if !m.Seen {
			s += "*"
		}
		if m.ReturnedAt != "" {
			s += "^"
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

func (b *bench) lists(folder, want string) {
	b.Helper()
	b.eventually(folder, func() string { return b.folder(folder) }, want)
}

// server lists a folder as another program sees it, with the dates that are not old.
func (b *bench) server(folder string) string {
	b.Helper()
	sel, err := b.other.Select(folder, nil).Wait()
	if err != nil {
		return "none"
	}
	if sel.NumMessages == 0 {
		return ""
	}
	list, err := b.other.Fetch(imap.SeqSet{{Start: 1, Stop: 0}}, &imap.FetchOptions{Envelope: true, Flags: true, InternalDate: true}).Collect()
	must(b.T, err)
	var out []string
	for _, m := range list {
		if m.Envelope == nil {
			continue // it is just being removed
		}
		s := m.Envelope.Subject
		if !slices.Contains(m.Flags, imap.FlagSeen) {
			s += "*"
		}
		if !m.InternalDate.Equal(old) {
			s += "?"
		}
		out = append(out, s)
	}
	slices.Sort(out)
	return strings.Join(out, " ")
}

func (b *bench) ids(subjects ...string) (ids []int64) {
	b.Helper()
	for _, s := range subjects {
		var id int64
		must(b.T, b.db.QueryRow(`SELECT id FROM messages WHERE subject = ? ORDER BY id DESC`, s).Scan(&id))
		ids = append(ids, id)
	}
	return ids
}

func (b *bench) putAway(d time.Duration, subjects ...string) {
	b.Helper()
	results, err := b.service.PutAway(b.Context(), userID, b.ids(subjects...), b.service.now().Add(d))
	must(b.T, err)
	for _, r := range results {
		must(b.T, r.Err)
	}
}

// away is the list for later: what comes back, with "-" if it has no time, and what waits.
func (b *bench) away() string {
	b.Helper()
	list, err := b.service.List(context.Background(), userID)
	must(b.T, err)
	var out []string
	for _, m := range list.Away {
		s := m.Subject
		if m.DueAt == "" {
			s += "-"
		}
		out = append(out, s)
	}
	out = append(out, "|")
	for _, m := range list.Waiting {
		s := m.Subject
		if m.Reminded {
			s += "!"
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

func (b *bench) rows() (n int) {
	b.Helper()
	must(b.T, b.db.QueryRow(`SELECT COUNT(*) FROM later WHERE state <> 'back'`).Scan(&n))
	return n
}

func TestThereAndBack(t *testing.T) {
	eachServer(t, func(b *bench) {
		for _, s := range []string{"one", "two", "three"} {
			b.deliver("INBOX", s, "", old)
		}
		b.deliver("Work", "job", "", old)
		b.lists("INBOX", "three two one")
		b.lists("Work", "job")
		b.putAway(2*time.Hour, "one")
		b.putAway(time.Hour, "job")
		b.eventually("away", b.away, "job one |")
		b.lists("INBOX", "three two")
		b.lists("Work", "")
		if got := b.server("Later"); got != "job one" {
			t.Errorf("on the server: %q", got)
		}
		// Another time for one that is there.
		b.putAway(3*time.Hour, "job")
		b.eventually("away", b.away, "one job |")

		b.pass(2*time.Hour + time.Minute)
		b.lists("INBOX", "one*^ three two")
		b.eventually("told", b.heard, "back: one")
		if got := b.server("INBOX"); got != "one* three two" {
			t.Errorf("on the server: %q", got)
		}
		b.pass(time.Hour)
		b.lists("Work", "job*^")
		b.eventually("told", b.heard, "back: one; back: job")
		if got := b.server("Later"); got != "" || b.away() != "|" || b.rows() != 0 {
			t.Errorf("still there: %q, %s, %d", got, b.away(), b.rows())
		}
		// Once more.
		b.putAway(time.Hour, "one")
		b.pass(2 * time.Hour)
		b.eventually("told", b.heard, "back: one; back: job; back: one")
	})
}

// The first use creates the folder, for which the connections of the account end. What happens at the
// same time has to work anyway: the next message, and reading.
func TestSeveralAtFirst(t *testing.T) {
	eachServer(t, func(b *bench) {
		subjects := []string{"one", "two", "three", "four"}
		for _, s := range append([]string{"stays"}, subjects...) {
			b.deliver("INBOX", s, "", old)
		}
		b.lists("INBOX", "four three two one stays")
		stays := b.ids("stays")
		var all sync.WaitGroup
		for i, s := range subjects {
			ids := b.ids(s)
			all.Go(func() {
				time.Sleep(time.Duration(i) * 20 * time.Millisecond)
				results, err := b.service.PutAway(context.Background(), userID, ids, time.Now().Add(time.Hour))
				if err != nil || results[0].Err != nil {
					b.Errorf("%s: %v, %v", s, err, results)
				}
			})
		}
		all.Go(func() {
			for i := range 15 {
				l, err := b.cache.Locate(context.Background(), userID, stays[0])
				if err == nil {
					_, err = b.manager.Open(context.Background(), l)
				}
				if err != nil {
					b.Errorf("reading: %v", err)
				}
				action := []mailsync.Action{mailsync.Flag, mailsync.Unflag}[i%2]
				if results, err := b.manager.Act(context.Background(), mailsync.Request{UserID: userID, IDs: stays, Action: action}); err != nil || results[0].Err != nil {
					b.Errorf("%s: %v, %v", action, err, results)
				}
				time.Sleep(10 * time.Millisecond)
			}
		})
		all.Wait()
		b.eventually("inbox", func() string { return b.folder("INBOX") }, "stays")
		if got := strings.Fields(b.server("Later")); len(got) != len(subjects) {
			b.Errorf("on the server: %q", got)
		}
	})
}

func TestUndo(t *testing.T) {
	b := newBench(t, []imap.Cap{imap.CapMove, imap.CapUIDPlus})
	b.deliver("INBOX", "one", "", old)
	b.lists("INBOX", "one")
	inbox := b.ids("one")
	results, err := b.service.PutAway(t.Context(), userID, inbox, time.Now().Add(time.Hour))
	must(t, err)
	_, err = b.manager.Act(t.Context(), mailsync.Request{UserID: userID, IDs: inbox, Action: mailsync.Move, MailboxID: results[0].MovedFrom})
	must(t, err)
	b.lists("INBOX", "one")
	if b.rows() != 0 {
		t.Error("it still has a time")
	}
	b.pass(2 * time.Hour)
	time.Sleep(200 * time.Millisecond)
	if b.heard() != "" || b.server("INBOX") != "one" {
		t.Errorf("%q %q", b.heard(), b.server("INBOX"))
	}
}

// TestBrokenConnections cuts the line after the server got a command, and before it has answered.
func TestBrokenConnections(t *testing.T) {
	const move = `(?i)UID (MOVE|COPY)`
	for name, breaks := range map[string]string{"moving": move, "removing": `(?i)EXPUNGE`} {
		t.Run("putting away, "+name, func(t *testing.T) {
			eachServer(t, func(b *bench) {
				b.deliver("INBOX", "one", "", old)
				b.deliver("INBOX", "first", "", old)
				b.lists("INBOX", "first one")
				b.putAway(time.Hour, "first") // the folder is there
				b.line.set(breaks, false)
				results, err := b.service.PutAway(t.Context(), userID, b.ids("one"), time.Now().Add(time.Hour))
				must(t, err)
				if results[0].Err != nil && !mailsync.Unclear(results[0].Err) {
					t.Error(results[0].Err)
				}
				b.pass(2 * time.Hour)
				b.eventually("server", func() string {
					got := b.server("INBOX") + "|" + b.server("Later")
					// If it was only copied, it was at home all the time, and stays read.
					return strings.Replace(got, "first* one|", "first* one*|", 1)
				}, "first* one*|")
			})
		})
		t.Run("coming back, "+name, func(t *testing.T) {
			eachServer(t, func(b *bench) {
				b.deliver("INBOX", "one", "", old)
				b.lists("INBOX", "one")
				b.putAway(time.Hour, "one")
				b.eventually("away", b.away, "one |")
				b.line.set(breaks, false)
				b.pass(2 * time.Hour)
				b.eventually("told", b.heard, "back: one")
				b.lists("INBOX", "one*^")
				time.Sleep(300 * time.Millisecond)
				if got := b.server("INBOX") + "|" + b.server("Later") + "|" + b.heard(); got != "one*||back: one" {
					t.Errorf("%q", got)
				}
			})
		})
	}
}

func TestServerIsAway(t *testing.T) {
	b := newBench(t, []imap.Cap{imap.CapMove, imap.CapUIDPlus})
	b.deliver("INBOX", "one", "", old)
	b.lists("INBOX", "one")
	b.putAway(time.Hour, "one")
	b.service.Close() // Scrinium is off
	b.line.set("", true)
	b.pass(5 * time.Hour)
	b.begin()
	time.Sleep(200 * time.Millisecond)
	if b.rows() != 1 {
		t.Fatal("it was forgotten")
	}
	b.line.set("", false)
	b.lists("INBOX", "one*^")
	b.eventually("told", b.heard, "back: one")
}

func TestChangedElsewhere(t *testing.T) {
	eachServer(t, func(b *bench) {
		for _, s := range []string{"moved", "deleted", "stays"} {
			b.deliver("INBOX", s, "", old)
		}
		b.lists("INBOX", "stays deleted moved")
		b.putAway(time.Hour, "moved", "deleted", "stays")
		b.deliver("Later", "foreign", "", old)
		b.eventually("away", b.away, "stays deleted moved foreign- |")

		uid := func(subject string) imap.UIDSet {
			data, err := b.other.UIDSearch(&imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: "Subject", Value: subject}}}, nil).Wait()
			must(t, err)
			return imap.UIDSetNum(data.AllUIDs()...)
		}
		b.server("Later")
		_, err := b.other.Copy(uid("moved"), "Work").Wait()
		must(t, err)
		for _, s := range []string{"moved", "deleted"} {
			must(t, b.other.Store(uid(s), &imap.StoreFlags{Op: imap.StoreFlagsAdd, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close())
		}
		must(t, b.other.Expunge().Close())
		b.eventually("away", b.away, "stays foreign- |")
		b.pass(2 * time.Hour)
		b.eventually("told", b.heard, "back: stays")
		b.eventually("rows", func() string { return fmt.Sprint(b.rows()) }, "0")
		b.lists("INBOX", "stays*^")
		if got := b.server("Later") + "|" + b.server("Work"); got != "foreign|moved" {
			t.Errorf("%q", got)
		}
	})
}

func TestRenamedFolder(t *testing.T) {
	eachServer(t, func(b *bench) {
		b.deliver("INBOX", "one", "", old)
		b.deliver("INBOX", "two", "", old)
		b.lists("INBOX", "two one")
		b.putAway(time.Hour, "one")
		b.eventually("away", b.away, "one |")
		// Here, with its id.
		var folder int64
		must(t, b.db.QueryRow(`SELECT id FROM mailboxes WHERE role = 'later'`).Scan(&folder))
		must(t, b.manager.RenameFolder(t.Context(), userID, folder, nil, "Waiting"))
		if b.away() != "one |" {
			t.Errorf("%q", b.away())
		}
		b.putAway(2*time.Hour, "two")
		if got := b.server("Waiting"); got != "one two" {
			t.Errorf("%q", got)
		}
		// And by another program.
		b.other.Unselect().Wait() //nolint:errcheck // not every server knows that
		if _, err := b.other.Select("INBOX", nil).Wait(); err != nil {
			t.Fatal(err)
		}
		must(t, b.other.Rename("Waiting", "Parked", nil).Wait())
		b.eventually("folder", func() string {
			var name string
			b.db.QueryRow(`SELECT name FROM mailboxes WHERE role = 'later'`).Scan(&name) //nolint:errcheck // none yet
			return name
		}, "Parked")
		b.eventually("away", b.away, "one two |")
		b.pass(3 * time.Hour)
		b.lists("INBOX", "two*^ one*^")
	})
}

func TestDeletedFolder(t *testing.T) {
	b := newBench(t, []imap.Cap{imap.CapMove, imap.CapUIDPlus})
	b.deliver("Work", "one", "", old)
	b.deliver("INBOX", "two", "", old)
	b.lists("Work", "one")
	b.lists("INBOX", "two")
	b.putAway(time.Hour, "one")
	b.putAway(48*time.Hour, "two")
	must(t, b.other.Delete("Work").Wait())
	b.lists("Work", "none")
	b.pass(2 * time.Hour)
	b.lists("INBOX", "one*^") // its folder is gone
	must(t, b.other.Delete("Later").Wait())
	b.lists("Later", "none")
	b.pass(50 * time.Hour)
	time.Sleep(200 * time.Millisecond)
	if b.rows() != 1 {
		t.Error("forgotten too early")
	}
	b.pass(30 * time.Hour)
	b.eventually("rows", func() string { return fmt.Sprint(b.rows()) }, "0")
}

func TestAnswerBringsBack(t *testing.T) {
	eachServer(t, func(b *bench) {
		for _, s := range []string{"a", "b", "c", "d"} {
			b.deliver("INBOX", s, "", old)
		}
		b.deliver("INBOX", "a2", answers("a"), old)
		b.lists("INBOX", "a2 d c b a")
		b.putAway(24*time.Hour, "a", "a2", "b", "c", "d")
		list, err := b.service.List(context.Background(), userID)
		must(b.T, err)
		conversations := map[string]int64{}
		for _, m := range list.Away {
			conversations[m.Subject] = m.ConversationID
		}
		if c := conversations; c["a"] == 0 || c["a"] != c["a2"] || c["a"] == c["b"] {
			b.Errorf("conversations: %v", c)
		}
		now := time.Now().Add(-30 * time.Second) // the clock of a server may be behind
		b.deliver("INBOX", "holiday", answers("b")+"Auto-Submitted: auto-replied\r\n", now)
		b.deliver("INBOX", "own", answers("c"), now)
		b.deliver("Work", "earlier", answers("d"), now.Add(-time.Hour)) // moved there by another program
		b.deliver("Work", "answer", answers("a"), now)
		b.eventually("told", b.heard, "back: a2")
		b.eventually("inbox", func() string { return b.folder("INBOX") }, "a2*^ a^ own holiday")
		if got := b.away(); got != "d c b |" {
			t.Errorf("%q", got)
		}
	})
}

func TestAwait(t *testing.T) {
	eachServer(t, func(b *bench) {
		for _, s := range []string{"q1", "q2", "q3", "q4", "q5"} {
			b.deliver("Sent", s, "", old)
		}
		b.deliver("INBOX", "theirs", "", old)
		b.lists("Sent", "q5 q4 q3 q2 q1")
		b.lists("INBOX", "theirs")
		at := time.Now().Add(72 * time.Hour)
		if err := b.service.Await(t.Context(), userID, b.ids("theirs")[0], at); !errors.Is(err, ErrNotSent) {
			t.Error(err)
		}
		for _, id := range b.ids("q1", "q2", "q3", "q4", "q5") {
			must(t, b.service.Await(t.Context(), userID, id, at))
		}
		must(t, b.service.EndAwait(t.Context(), userID, b.ids("q5")[0]))
		if got := b.away(); got != "| q1 q2 q3 q4" {
			t.Errorf("%q", got)
		}
		now := time.Now()
		b.deliver("Work", "yes", answers("q1"), now)
		b.deliver("INBOX", "robot", answers("q2")+"Auto-Submitted: auto-generated (vacation)\r\n", now)
		b.deliver("Sent", "again", answers("q3"), now) // the user writes once more
		b.eventually("away", b.away, "| q2 q3 q4")
		b.deliver("INBOX", "finally", "In-Reply-To: <again@test>\r\nReferences: <q3@test> <again@test>\r\n", now)
		b.eventually("away", b.away, "| q2 q4")
		if err := b.service.Await(t.Context(), userID, b.ids("q1")[0], at); !errors.Is(err, ErrAnswered) {
			t.Error(err)
		}
		// Deleted by another program.
		b.server("Sent")
		data, err := b.other.UIDSearch(&imap.SearchCriteria{Header: []imap.SearchCriteriaHeaderField{{Key: "Subject", Value: "q4"}}}, nil).Wait()
		must(t, err)
		must(t, b.other.Store(imap.UIDSetNum(data.AllUIDs()...), &imap.StoreFlags{Op: imap.StoreFlagsAdd, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close())
		must(t, b.other.Expunge().Close())
		b.eventually("away", b.away, "| q2")
		b.pass(73 * time.Hour)
		b.eventually("told", b.heard, "unanswered: q2")
		b.eventually("away", b.away, "| q2!")
		b.pass(time.Hour)
		time.Sleep(100 * time.Millisecond)
		if b.heard() != "unanswered: q2" {
			t.Error(b.heard())
		}
		b.deliver("INBOX", "late", answers("q2"), now)
		b.eventually("away", b.away, "|")
	})
}

func TestAfterTheCacheWasLost(t *testing.T) {
	b := newBench(t, []imap.Cap{imap.CapMove, imap.CapUIDPlus})
	for _, s := range []string{"one", "two"} {
		b.deliver("INBOX", s, "", old)
	}
	b.lists("INBOX", "two one")
	b.putAway(time.Hour, "one")
	b.putAway(24*time.Hour, "two")
	b.pass(2 * time.Hour)
	b.lists("INBOX", "one*^")
	must(t, b.manager.Change(b.account, func() error {
		_, err := b.db.Exec(`DELETE FROM mailboxes`)
		return err
	}))
	b.lists("INBOX", "one*^")
	b.eventually("away", b.away, "two |")
	b.pass(24 * time.Hour)
	b.lists("INBOX", "two*^ one*^") // nobody knows its folder any more, so it is the inbox
	b.eventually("told", b.heard, "back: one; back: two")
}

func TestRefusedAndReadOnly(t *testing.T) {
	b := newBench(t, []imap.Cap{imap.CapMove, imap.CapUIDPlus})
	b.deliver("INBOX", "one", "", old)
	b.lists("INBOX", "one")
	for _, at := range []time.Time{time.Now().Add(-time.Hour), time.Now().AddDate(2, 0, 0)} {
		if _, err := b.service.PutAway(t.Context(), userID, b.ids("one"), at); err == nil {
			t.Error("no error for", at)
		}
	}
	b.putAway(time.Hour, "one")
	_, err := b.db.Exec(`UPDATE accounts SET read_only = 1`)
	must(t, err)
	b.pass(2 * time.Hour)
	time.Sleep(200 * time.Millisecond)
	if got := b.server("Later"); got != "one" || b.rows() != 1 {
		t.Errorf("%q", got)
	}
	_, err = b.db.Exec(`UPDATE accounts SET read_only = 0`)
	must(t, err)
	b.pass(time.Minute)
	b.lists("INBOX", "one*^")
}

func TestThousandAtOnce(t *testing.T) {
	b := newBench(t, []imap.Cap{imap.CapMove, imap.CapUIDPlus})
	const n = 1000
	var subjects []string
	for i := range n {
		subjects = append(subjects, fmt.Sprintf("m%d", i))
		b.deliver("INBOX", subjects[i], "", old)
	}
	count := func(where string) func() string {
		return func() string {
			var n int
			must(t, b.db.QueryRow(`SELECT COUNT(*) FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id WHERE `+where).Scan(&n))
			return fmt.Sprint(n)
		}
	}
	b.eventually("inbox", count(`role = 'inbox'`), fmt.Sprint(n))
	start := time.Now()
	b.putAway(time.Hour, subjects...)
	t.Log("away after", time.Since(start).Round(time.Millisecond))
	start = time.Now()
	list, err := b.service.List(t.Context(), userID)
	must(t, err)
	if len(list.Away) != n {
		t.Fatal(len(list.Away))
	}
	t.Log("listed in", time.Since(start).Round(time.Millisecond))
	start = time.Now()
	b.pass(2 * time.Hour)
	b.eventually("inbox", count(`role = 'inbox' AND NOT seen AND returned_at IS NOT NULL`), fmt.Sprint(n))
	t.Log("back after", time.Since(start).Round(time.Millisecond))
	b.eventually("told", func() string { return fmt.Sprint(len(strings.Fields(b.heard())), strings.Count(b.heard(), "back:")) }, fmt.Sprint(n+1, " 1"))
}

func TestJoin(t *testing.T) {
	real := errors.New("x")
	for _, tt := range []struct {
		in   []error
		want error
	}{{nil, nil}, {[]error{nil, nil}, nil}, {[]error{nil, errNotYet}, errNotYet}, {[]error{errNotYet, real}, real}} {
		if got := join(tt.in...); !errors.Is(got, tt.want) || errors.Is(got, errNotYet) != (tt.want == errNotYet) {
			t.Errorf("%v: %v", tt.in, got)
		}
	}
}
