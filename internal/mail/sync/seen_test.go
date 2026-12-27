package mailsync

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/mail/connect"
)

// markAll marks a folder as read like the browser, and returns every answer. between runs after each.
func (e *env) markAll(mailboxID int64, between func()) (parts []Marked, err error) {
	limit := Limit{}
	for {
		part, err := e.manager.MarkFolder(e.t.Context(), userID, userID, mailboxID, limit)
		if err != nil {
			return parts, err
		}
		parts, limit = append(parts, part), part.Limit
		if between(); part.Left == 0 {
			return parts, nil
		}
	}
}

func (e *env) unmark(mailboxID int64, parts []Marked) {
	e.t.Helper()
	for _, p := range parts {
		e.must(e.manager.UnmarkFolder(e.t.Context(), userID, mailboxID, p.UIDValidity, p.UIDs))
	}
}

func TestMarkFolder(t *testing.T) {
	e := newEnv(t)
	e.mustCreate("Work")
	for _, s := range []string{"one", "two", "three"} {
		e.deliver("INBOX", s, "")
	}
	e.deliver("Work", "plan", "")
	e.start(password)
	e.eventuallyList("INBOX", "three* two* one*")
	e.eventuallyList("Work", "plan*")
	e.eventuallyState(Idle)
	e.mustAct(Request{IDs: e.ids("two"), Action: Seen})
	inbox := e.box("INBOX")
	parts, err := e.markAll(inbox, func() { e.deliver("INBOX", "late", "") })
	if err != nil || len(parts) != 1 {
		t.Fatalf("%+v, %v", parts, err)
	}
	if got := e.onServer("INBOX"); got != "one two three late*" {
		t.Errorf("inbox = %q", got)
	}
	e.eventuallyList("INBOX", "late* three two one")
	e.expect("Work", "plan*", "plan*")
	// Only those that were unread before.
	e.unmark(inbox, parts)
	if got := e.onServer("INBOX"); got != "one* two three* late*" {
		t.Errorf("taken back: %q", got)
	}
	if _, err := e.manager.MarkFolder(t.Context(), userID, userID, inbox, Limit{parts[0].UIDValidity + 1, 9}); !errors.Is(err, ErrGone) {
		t.Errorf("another folder with this name: %v", err)
	}
}

// TestMarkFolderReadHere is about messages from when the account could only be read. The user has read
// them, whatever the server says.
func TestMarkFolderReadHere(t *testing.T) {
	e := newEnv(t)
	e.deliver("INBOX", "one", "")
	e.deliver("INBOX", "two", "")
	e.start(password)
	e.eventuallyList("INBOX", "two* one*")
	_, err := e.cache.MarkHere(t.Context(), userID, e.ids("one"), true)
	e.must(err)
	parts, err := e.markAll(e.box("INBOX"), func() {})
	if err != nil || len(parts) != 1 || len(parts[0].UIDs) != 1 {
		t.Fatalf("%+v, %v", parts, err)
	}
	e.unmark(e.box("INBOX"), parts)
	if got := e.unread("INBOX"); got != 1 {
		t.Errorf("%d are unread", got)
	}
}

// TestMarkFolderStops is about a server that fails halfway, and about a connection that breaks just
// after the server has done what it was asked to.
func TestMarkFolderStops(t *testing.T) {
	e := newEnv(t)
	const n = SeenPart + 5
	for i := range n {
		e.deliver("INBOX", fmt.Sprint("m", i), "")
	}
	e.start(password)
	e.patience = time.Minute
	e.eventuallyState(Idle)
	inbox := e.box("INBOX")
	calls := 0
	e.onStore = func(*imap.StoreFlags) error {
		if calls++; calls == 3 {
			return &imap.Error{Type: imap.StatusResponseTypeNo, Text: "not now"}
		}
		return nil
	}
	parts, err := e.markAll(inbox, func() {})
	if err == nil || len(parts) != 1 || parts[0].Left != 5 || len(parts[0].UIDs) != SeenPart {
		t.Fatalf("%d parts, %v", len(parts), err)
	}
	e.unmark(inbox, parts)

	calls = 0
	e.onStore = func(f *imap.StoreFlags) error {
		if calls++; calls == 1 {
			// Whoever waits for the answer does not get it.
			e.connMu.Lock()
			defer e.connMu.Unlock()
			for _, c := range e.conns {
				c.Close()
			}
		}
		return nil
	}
	parts, err = e.markAll(inbox, func() {})
	marked := 0
	for _, p := range parts {
		marked += len(p.UIDs)
	}
	if err != nil || marked < SeenPart { // the last five are read already
		t.Errorf("%d of %d can be taken back, %v", marked, n, err)
	}
	if got := strings.Count(e.onServer("INBOX"), "*"); got != 0 {
		t.Errorf("%d are unread", got)
	}
}

func TestMarkFolderHere(t *testing.T) {
	e := newEnv(t)
	for _, s := range []string{"one", "two", "three"} {
		e.deliver("INBOX", s, "")
	}
	e.start(password)
	e.eventuallyList("INBOX", "three* two* one*")
	e.eventuallyState(Idle)
	inbox := e.box("INBOX")
	_, err := e.cache.MarkHere(t.Context(), userID, e.ids("two"), true)
	e.must(err)
	mark := func(limit Limit) Marked {
		t.Helper()
		part, err := e.manager.MarkFolderHere(t.Context(), userID, userID, inbox, limit)
		e.must(err)
		return part
	}
	part := mark(Limit{})
	if len(part.UIDs) != 2 || part.Left != 0 || e.unread("INBOX") != 0 {
		t.Errorf("%+v, %d are unread", part, e.unread("INBOX"))
	}
	if got := e.onServer("INBOX"); got != "one* two* three*" {
		t.Errorf("the server has heard of it: %q", got)
	}
	e.must(e.manager.UnmarkFolderHere(t.Context(), userID, userID, inbox, part.UIDValidity+1, part.UIDs))
	if got := e.unread("INBOX"); got != 0 {
		t.Errorf("another folder with this name: %d are unread", got)
	}
	e.must(e.manager.UnmarkFolderHere(t.Context(), userID, userID, inbox, part.UIDValidity, part.UIDs))
	if got := e.unread("INBOX"); got != 2 {
		t.Errorf("%d are unread, want 2", got)
	}
	// What arrives later is not meant.
	e.deliver("INBOX", "late", "")
	e.eventually("the new one", func() string { return fmt.Sprint(e.unread("INBOX")) }, "3")
	if again := mark(part.Limit); len(again.UIDs) != 2 || e.unread("INBOX") != 1 {
		t.Errorf("%+v, %d are unread", again, e.unread("INBOX"))
	}
}

// TestMarkFolderOnServers needs `make services-up`. SCRINIUM_TEST_MANY has more messages, which takes longer.
func TestMarkFolderOnServers(t *testing.T) {
	n := SeenPart + 50
	if os.Getenv("SCRINIUM_TEST_MANY") != "" {
		n = 20_000
	}
	for _, server := range []struct {
		name, setting string
		port          int
	}{{"Dovecot", "SCRINIUM_TEST_DOVECOT", 31143}, {"GreenMail", "SCRINIUM_TEST_GREENMAIL", 3143}} {
		t.Run(server.name, func(t *testing.T) {
			if os.Getenv(server.setting) == "" {
				t.Skip("it is not running, start it with: make services-up")
			}
			t.Parallel()
			e := newEnv(t)
			e.patience = 5 * time.Minute
			user := fmt.Sprintf("seen%d@example.test", time.Now().UnixNano()) // mailboxes outlive the test
			at := connect.Server{Host: "localhost", Port: server.port, Security: connect.None, Username: user, Password: "pass"}
			deliver := func(k int, prefix string) {
				t.Helper()
				c, err := connect.IMAP(t.Context(), at, nil)
				e.must(err)
				defer c.Close()
				// Several commands at once, or this would take most of the time.
				for first := 0; first < k; first += 100 {
					var waiting []func() error
					for i := first; i < min(k, first+100); i++ {
						body := fmt.Sprintf("From: bob@example.test\r\nMessage-ID: <%s%d@test>\r\nSubject: %s%d\r\n\r\nHello\r\n", prefix, i, prefix, i)
						cmd := c.Append("INBOX", int64(len(body)), nil)
						_, err := cmd.Write([]byte(body))
						e.must(err)
						e.must(cmd.Close())
						waiting = append(waiting, func() error { _, err := cmd.Wait(); return err })
					}
					for _, wait := range waiting {
						e.must(wait())
					}
				}
			}
			deliver(n, "m")
			// GreenMail drops connections that wait beside a folder with so many messages, so each time it is a new one.
			open := func() *imapclient.Client {
				t.Helper()
				c, err := connect.IMAP(t.Context(), at, nil)
				e.must(err)
				_, err = c.Select("INBOX", nil).Wait()
				e.must(err)
				return c
			}
			unread := func() int {
				t.Helper()
				reader := open()
				defer reader.Close()
				uids, err := searchUIDs(reader, &imap.SearchCriteria{NotFlag: []imap.Flag{imap.FlagSeen}})
				e.must(err)
				return len(uids)
			}
			reader := open()
			e.must(reader.Store(imap.UIDSetNum(3, 5, 8), &imap.StoreFlags{Op: imap.StoreFlagsAdd, Silent: true, Flags: []imap.Flag{imap.FlagSeen}}, nil).Close())
			reader.Close()
			var err error
			e.account, err = e.store.Create(t.Context(), userID, accounts.Settings{
				Email: user, Username: user, Enabled: true,
				IMAPHost: "localhost", IMAPPort: server.port, IMAPSecurity: connect.None,
				SMTPHost: "localhost", SMTPPort: 25, SMTPSecurity: connect.None,
			}, "pass")
			e.must(err)
			e.must(e.manager.Start())
			t.Cleanup(e.manager.Close)
			e.eventually("the folder", func() string {
				return fmt.Sprint(e.db.QueryRow(`SELECT 1 FROM mailboxes WHERE name = 'INBOX'`).Scan(new(int)))
			}, "<nil>")

			// The cache need not have all of them yet.
			start := time.Now()
			parts, err := e.markAll(e.box("INBOX"), func() { deliver(1, "late") })
			if err != nil || len(parts) != (n-3+SeenPart-1)/SeenPart {
				t.Fatalf("%d parts, %v", len(parts), err)
			}
			t.Logf("%d messages in %v", n, time.Since(start))
			if got := unread(); got != len(parts) {
				t.Errorf("%d are unread on the server, want %d", got, len(parts))
			}
			// GreenMail ends every connection that waits for news of a folder with some thousand messages, so
			// that it never gets into the cache as a whole.
			cached := n < 10_000 || server.name != "GreenMail"
			if cached {
				e.eventually("unread", func() string { return fmt.Sprint(e.unread("INBOX")) }, fmt.Sprint(len(parts)))
			}
			start = time.Now()
			e.unmark(e.box("INBOX"), parts)
			t.Logf("back in %v", time.Since(start))
			if got := unread(); got != n-3+len(parts) {
				t.Errorf("%d are unread after taking it back, want %d", got, n-3+len(parts))
			}
			if cached {
				e.eventually("unread again", func() string { return fmt.Sprint(e.unread("INBOX")) }, fmt.Sprint(n-3+len(parts)))
			}
		})
	}
}
