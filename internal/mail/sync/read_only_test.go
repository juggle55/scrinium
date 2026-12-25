package mailsync

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/search"
)

// commandLog stands in front of a mail server and writes down what Scrinium asks
// it for.
type commandLog struct {
	port int
	mu   sync.Mutex
	all  []string
}

var tagged = regexp.MustCompile(`(?m)^T\d+ ([^\r\n]*)\r?$`)

func recordCommands(t *testing.T, server string) *commandLog {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	log := &commandLog{port: l.Addr().(*net.TCPAddr).Port}
	var conns sync.WaitGroup
	t.Cleanup(func() { l.Close(); conns.Wait() })
	conns.Go(func() {
		for {
			client, err := l.Accept()
			if err != nil {
				return
			}
			conns.Go(func() {
				defer client.Close()
				to, err := net.Dial("tcp", server)
				if err != nil {
					return
				}
				defer to.Close()
				conns.Go(func() {
					io.Copy(client, to) //nolint:errcheck
					client.Close()
				})
				var line []byte
				buf := make([]byte, 32<<10)
				for {
					n, err := client.Read(buf)
					line = append(line, buf[:n]...)
					if end := strings.LastIndexByte(string(line), '\n') + 1; end > 0 {
						log.add(string(line[:end]))
						line = line[end:]
					}
					if _, writeErr := to.Write(buf[:n]); err != nil || writeErr != nil {
						return
					}
				}
			})
		}
	})
	return log
}

func (l *commandLog) add(text string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, m := range tagged.FindAllStringSubmatch(text, -1) {
		l.all = append(l.all, m[1])
	}
}

func (l *commandLog) commands() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.all...)
}

// harmless are the commands that change nothing. FETCH is one of them if it does not
// load a body without PEEK, which marks a message as read. SELECT is not, because the
// server then forgets which messages are new.
var harmless = regexp.MustCompile(`^(CAPABILITY|LOGIN|AUTHENTICATE|ENABLE|ID|NOOP|LOGOUT|LIST|STATUS|EXAMINE|UNSELECT|IDLE|(UID )?(SEARCH|FETCH))\b`)

// onlyRead checks everything that the server was asked for so far.
func (l *commandLog) onlyRead(t *testing.T) {
	t.Helper()
	all := l.commands()
	bodies := 0
	for _, c := range all {
		if strings.Contains(c, "BODY.PEEK[") {
			bodies++
		}
		if !harmless.MatchString(c) || strings.Contains(strings.ReplaceAll(c, "BODY.PEEK[", ""), "BODY[") || strings.Contains(c, "RFC822") && !strings.Contains(c, "RFC822.SIZE") {
			t.Errorf("the server was asked for %s", c)
		}
	}
	if bodies == 0 {
		t.Errorf("no message was loaded: %q", all)
	}
}

// eachReadOnly runs a test with an account that is only read, on the server in memory and
// the real ones. put stores a message there like another program.
func eachReadOnly(t *testing.T, test func(e *env, log *commandLog, other *imapclient.Client, put func(mailbox, subject string))) {
	run := func(t *testing.T, addr, user, pass string) {
		e := newEnv(t)
		if addr == "" {
			addr = e.addr.String()
		}
		log := recordCommands(t, addr)
		other, err := imapclient.DialInsecure(addr, nil)
		e.must(err)
		t.Cleanup(func() { other.Close() })
		e.must(other.Login(user, pass).Wait())
		put := func(mailbox, subject string) {
			t.Helper()
			body := "From: Bob <bob@example.test>\r\nTo: alice@example.test\r\nSubject: " + subject + "\r\nMessage-ID: <" + subject + "@test>\r\n" +
				"Content-Type: text/calendar; method=REQUEST\r\n\r\nBEGIN:VCALENDAR\r\nMETHOD:REQUEST\r\nBEGIN:VEVENT\r\nUID:1\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
			cmd := other.Append(mailbox, int64(len(body)), nil)
			_, err := cmd.Write([]byte(body))
			e.must(err)
			e.must(cmd.Close())
			_, err = cmd.Wait()
			e.must(err)
		}
		e.must(other.Create("Work", nil).Wait())
		put("INBOX", "one")
		put("INBOX", "two")
		put("Work", "three")
		e.account, err = e.store.Create(t.Context(), userID, accounts.Settings{
			Email: "alice@example.test", Username: user, Enabled: true, SaveSent: true, SaveDrafts: true, ReadOnly: true,
			IMAPHost: "127.0.0.1", IMAPPort: log.port, IMAPSecurity: connect.None,
		}, pass)
		e.must(err)
		e.must(e.manager.Start())
		t.Cleanup(func() { e.manager.Close() }) // the one at the end
		e.eventuallyList("INBOX", "two* one*")
		e.eventuallyList("Work", "three*")
		e.eventuallyState(Idle)
		test(e, log, other, put)
	}
	t.Run("in memory", func(t *testing.T) { run(t, "", username, password) })
	for _, s := range []struct{ env, addr, pass string }{
		{"SCRINIUM_TEST_GREENMAIL", "localhost:3143", "x"}, {"SCRINIUM_TEST_DOVECOT", "localhost:31143", "pass"},
	} {
		t.Run(s.env, func(t *testing.T) {
			if os.Getenv(s.env) == "" {
				t.Skip("not running")
			}
			run(t, s.addr, fmt.Sprint("readonly", time.Now().UnixNano()), s.pass)
		})
	}
}

// unread returns how many messages of a folder count as unread.
func (e *env) unread(mailbox string) int {
	e.t.Helper()
	list, err := e.cache.Mailboxes(e.t.Context(), userID)
	e.must(err)
	for _, b := range list {
		if b.Name == mailbox {
			return b.Unread
		}
	}
	e.t.Fatalf("no folder %s", mailbox)
	return 0
}

// TestReadOnlyAccountIsOnlyRead does everything that Scrinium can do with an account that
// is only read, and everything that it must not.
func TestReadOnlyAccountIsOnlyRead(t *testing.T) {
	eachReadOnly(t, func(e *env, log *commandLog, other *imapclient.Client, put func(mailbox, subject string)) {
		t, ctx := e.t, e.t.Context()
		one, three := e.locate("one"), e.locate("three")
		for _, l := range []cache.Location{one, three} {
			if _, err := e.manager.Open(ctx, l); err != nil {
				t.Fatal(err)
			}
			_, err := e.manager.Source(ctx, l)
			e.must(err)
		}
		_, _, err := e.manager.LoadInvitation(ctx, userID, one.ID, []int{1})
		e.must(err)
		_, err = e.manager.FindAuthServer(ctx, e.account.ID, false)
		e.must(err)
		q, err := search.Parse("calendar", time.UTC)
		e.must(err)
		texts, err := e.manager.SearchTexts(ctx, userID, q, 0)
		e.must(err)
		for event := range texts.Events {
			if event.Error != nil {
				t.Errorf("searching texts: %s", event.Error)
			}
		}

		// What was read is only known here.
		mark := func(seen bool, ids ...int64) {
			t.Helper()
			results, err := e.manager.MarkHere(ctx, userID, userID, ids, seen)
			e.must(err)
			for _, r := range results {
				e.must(r.Err)
			}
		}
		mark(true, one.ID, three.ID)
		if inbox, work := e.unread("INBOX"), e.unread("Work"); inbox != 1 || work != 0 {
			t.Errorf("%d and %d unread", inbox, work)
		}
		mark(false, three.ID)

		// Everything else is refused, also what never asks who may do it.
		archive := e.box("Work")
		var results []Result
		for _, action := range []Action{Seen, Unseen, Flag, Unflag, Move, Archive, Trash, Delete} {
			results = append(results, e.act(Request{Action: action, IDs: []int64{one.ID, three.ID}, MailboxID: archive, AllowExpunge: true})...)
		}
		for _, r := range results {
			if !errors.Is(r.Err, accounts.ErrReadOnly) {
				t.Errorf("%d: %v", r.ID, r.Err)
			}
		}
		if _, err := e.manager.OpenDrafts(ctx, e.account.ID); !errors.Is(err, accounts.ErrReadOnly) {
			t.Errorf("drafts: %v", err)
		}
		for what, err := range map[string]error{
			"archive": e.manager.CreateArchive(ctx, userID, e.account.ID),
			"sent":    e.manager.SaveSent(ctx, e.account.ID, []byte("Subject: x\r\n\r\n"), "x@test"),
		} {
			if !errors.Is(err, accounts.ErrReadOnly) {
				t.Errorf("%s: %v", what, err)
			}
		}

		// The sync goes on, and leaves alone what was read.
		put("INBOX", "four")
		e.eventuallyList("INBOX", "four* two* one*")
		if n := e.unread("INBOX"); n != 2 {
			t.Errorf("%d unread after a new message", n)
		}
		log.onlyRead(t)
		for mailbox, want := range map[string]string{"INBOX": "one* two* four*", "Work": "three*"} {
			if got := subjectsIn(e, other, mailbox); got != want {
				t.Errorf("%s on the server: %s", mailbox, got)
			}
		}
	})
}

// TestWhatWasReadStays is about the table seen_here: neither a sync nor a restart
// changes it, and it goes with the message.
func TestWhatWasReadStays(t *testing.T) {
	eachReadOnly(t, func(e *env, _ *commandLog, other *imapclient.Client, put func(mailbox, subject string)) {
		t, ctx := e.t, e.t.Context()
		changed, cancel := e.hub.Subscribe(userID)
		defer cancel()
		one, two := e.locate("one"), e.locate("two")
		_, err := e.manager.MarkHere(ctx, userID, userID, []int64{one.ID, two.ID}, true)
		e.must(err)
		for told := false; !told; { // other windows, and the number on the icon
			select {
			case event := <-changed:
				c, ok := event.Data.(events.MailboxChanged)
				told = ok && c == events.MailboxChanged{AccountID: e.account.ID, MailboxID: one.MailboxID}
			case <-time.After(10 * time.Second):
				t.Fatal("nobody was told")
			}
		}

		e.manager.Close()
		e.manager = NewManager(e.store, e.cache, e.hub, Options{Poll: 100 * time.Millisecond, MinBackoff: 20 * time.Millisecond})
		e.must(e.manager.Start())
		_, err = other.Select("INBOX", nil).Wait()
		e.must(err)
		flag := func(uid uint32, f imap.Flag) {
			t.Helper()
			e.must(other.Store(imap.UIDSetNum(imap.UID(uid)), &imap.StoreFlags{Op: imap.StoreFlagsAdd, Flags: []imap.Flag{f}}, nil).Close())
		}
		flag(one.UID, imap.FlagFlagged)
		e.eventually("the flag", func() string {
			var n int
			e.must(e.db.QueryRow(`SELECT COUNT(*) FROM messages WHERE flagged`).Scan(&n))
			return fmt.Sprint(n)
		}, "1")
		put("INBOX", "four")
		e.eventuallyList("INBOX", "four* two* one*")
		if n := e.unread("INBOX"); n != 1 {
			t.Errorf("%d unread after a restart and a sync", n)
		}

		// Another program marks it as read, too: from then on, only that one can undo it.
		flag(one.UID, imap.FlagSeen)
		e.eventuallyList("INBOX", "four* two* one")
		results, err := e.manager.MarkHere(ctx, userID, userID, []int64{one.ID, two.ID, 999}, false)
		e.must(err)
		if !errors.Is(results[0].Err, ErrReadElsewhere) || results[1].Err != nil || !errors.Is(results[2].Err, ErrGone) {
			t.Errorf("marked as unread: %+v", results)
		}
		if n := e.unread("INBOX"); n != 2 {
			t.Errorf("%d unread", n)
		}

		_, err = e.manager.MarkHere(ctx, userID, userID, []int64{two.ID}, true)
		e.must(err)
		flag(two.UID, imap.FlagDeleted)
		e.must(other.Expunge().Close())
		e.eventuallyList("INBOX", "four* one")
		var left int
		e.must(e.db.QueryRow(`SELECT COUNT(*) FROM seen_here WHERE message_id = ?`, two.ID).Scan(&left))
		if left != 0 {
			t.Error("the message is gone, but not that it was read")
		}
	})
}

// TestAccountBecomesReadOnly is about the moment, and the way back.
func TestAccountBecomesReadOnly(t *testing.T) {
	e := newEnv(t)
	log := recordCommands(t, e.addr.String())
	for _, s := range []string{"one", "two"} {
		e.deliver("INBOX", s, "")
	}
	var err error
	e.account, err = e.store.Create(t.Context(), userID, accounts.Settings{
		Email: "alice@example.test", Username: username, Enabled: true, IMAPHost: "127.0.0.1", IMAPPort: log.port, IMAPSecurity: connect.None,
		SMTPHost: "127.0.0.1", SMTPPort: 25, SMTPSecurity: connect.None,
	}, password)
	e.must(err)
	e.must(e.manager.Start())
	t.Cleanup(e.manager.Close)
	e.eventuallyList("INBOX", "two* one*")
	readOnly := func(on bool) {
		t.Helper()
		e.must(e.manager.Change(e.account.ID, func() error {
			_, err := e.store.Update(context.Background(), userID, e.account.ID, func(s *accounts.Settings) error { s.ReadOnly = on; return nil }, nil)
			return err
		}))
		e.eventuallyState(Idle)
	}
	changes := func() (n int) {
		for _, c := range log.commands() {
			if !harmless.MatchString(c) {
				n++
			}
		}
		return n
	}

	e.mustAct(Request{Action: Flag, IDs: e.ids("one")}) // the connection is open now
	folder, err := e.manager.OpenDrafts(t.Context(), e.account.ID)
	e.must(err)
	defer folder.Close()
	conn := e.manager.opener.account(e.account.ID)
	readOnly(true)
	before := changes()
	if r := e.act(Request{Action: Unflag, IDs: e.ids("one")}); !errors.Is(r[0].Err, accounts.ErrReadOnly) {
		t.Errorf("after the change: %v", r[0].Err)
	}
	// Whoever has a connection from before cannot use it for changes any more.
	if err := conn.do(t.Context(), e.locate("one"), func(*imapclient.Client) error { return nil }); !errors.Is(err, ErrGone) {
		t.Errorf("an earlier connection: %v", err)
	}
	if _, err := folder.Store([]byte("Subject: x\r\n\r\n"), "x@test", time.Now()); !errors.Is(err, accounts.ErrReadOnly) {
		t.Errorf("a draft over an earlier connection: %v", err)
	}
	if err := folder.Remove([]DraftPlace{{"INBOX", 1, 1}}); !errors.Is(err, accounts.ErrReadOnly) {
		t.Errorf("deleting a draft over an earlier connection: %v", err)
	}
	if n := changes() - before; n != 0 {
		t.Errorf("%d commands that change something: %q", n, log.commands())
	}

	// What was read meanwhile stays read, until the user says something else.
	_, err = e.manager.MarkHere(t.Context(), userID, userID, e.ids("one", "two"), true)
	e.must(err)
	readOnly(false)
	if n := e.unread("INBOX"); n != 0 {
		t.Errorf("%d unread after switching back", n)
	}
	e.mustAct(Request{Action: Unseen, IDs: e.ids("one")})
	e.mustAct(Request{Action: Seen, IDs: e.ids("two")})
	if n := e.unread("INBOX"); n != 1 {
		t.Errorf("%d unread after marking one as unread", n)
	}
	e.expect("INBOX", "two one*", "one!* two")
	e.must(e.user.Create("Archive", nil))
	e.eventuallyList("Archive", "")
	e.eventually("the archive", func() string {
		_, err := e.cache.RoleTarget(context.Background(), e.account.ID, cache.Archive)
		return fmt.Sprint(err)
	}, "<nil>")
	_, err = e.db.Exec(`INSERT INTO seen_here (user_id, message_id) SELECT 1, id FROM messages WHERE subject = 'one'`)
	e.must(err)
	e.mustAct(Request{Action: Archive, IDs: e.ids("one")})
	if n := e.unread("Archive"); n != 0 {
		t.Error("moving a message has made it unread")
	}
}
