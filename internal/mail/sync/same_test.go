package mailsync

import (
	"fmt"
	"maps"
	"net"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/connect"
)

const zoe = 2

// share gives zoe folders of alice to read, and she has read all that is in them.
func (e *env) share(folders ...string) {
	e.t.Helper()
	_, err := e.db.Exec(`INSERT OR IGNORE INTO users (id, name, password_hash) VALUES (2, 'zoe', 'x')`)
	e.must(err)
	for _, name := range folders {
		_, err := e.db.Exec(`INSERT INTO shares (owner_id, grantee_id, kind, mailbox_id, permission, created_at) VALUES (1, 2, 'mailbox', ?, 'read', 1777629600000)`, e.box(name))
		e.must(err)
		_, err = e.db.Exec(`INSERT INTO seen_here (user_id, message_id) SELECT 2, id FROM messages WHERE mailbox_id = ?`, e.box(name))
		e.must(err)
	}
}

func (e *env) lines(query string, args ...any) string {
	e.t.Helper()
	rows, err := e.db.Query(query, args...)
	e.must(err)
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		e.must(rows.Scan(&s))
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

// shared is what zoe may see, by folder. What she has not read has a "*".
func (e *env) shared() string {
	return e.lines(`SELECT b.name || ':' || COALESCE((SELECT group_concat(m.subject || iif(EXISTS (SELECT 1 FROM seen_here AS h WHERE h.message_id = m.id AND h.user_id = s.grantee_id), '', '*'), ',' ORDER BY m.subject)
		FROM messages AS m WHERE m.mailbox_id = b.id), '') FROM shares AS s JOIN mailboxes AS b ON b.id = s.mailbox_id WHERE s.grantee_id = 2 ORDER BY b.name`)
}

// ended is what alice is told of.
func (e *env) ended() string {
	return e.lines(`SELECT e.folder || '>' || u.name || '@' || e.since FROM ended_shares AS e JOIN users AS u ON u.id = e.grantee_id WHERE e.owner_id = 1 ORDER BY e.folder`)
}

const since = "@1777629600000"

// watch notes everything that zoe gets to see until the function that it returns is called.
func (e *env) watch() func() []string {
	seen := map[string]bool{}
	stop, done := make(chan struct{}), sync.WaitGroup{}
	done.Go(func() {
		for {
			rows, err := e.db.Query(`SELECT m.subject FROM messages AS m JOIN shares AS s ON s.mailbox_id = m.mailbox_id WHERE s.grantee_id = 2`)
			if err == nil {
				for rows.Next() {
					var s string
					if rows.Scan(&s) == nil {
						seen[s] = true
					}
				}
				rows.Close()
			}
			select {
			case <-stop:
				return
			case <-time.After(time.Millisecond):
			}
		}
	})
	return func() []string {
		close(stop)
		done.Wait()
		return slices.Sorted(maps.Keys(seen))
	}
}

func (e *env) many(folder, name string, n int) {
	for i := range n {
		e.deliver(folder, fmt.Sprintf("%s%d", name, i+1), "")
	}
}

// rounds waits until the sync has looked at everything again.
func (e *env) rounds() {
	e.t.Helper()
	for range 2 {
		before := e.manager.Status(e.account.ID).LastSuccess
		e.eventually("another round", func() string { return fmt.Sprint(e.manager.Status(e.account.ID).LastSuccess != before) }, "true")
		time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second))) // it says no fractions
	}
}

func TestProven(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		found, asked int
		want         bool
	}{{0, 0, false}, {1, 1, true}, {1, 2, false}, {2, 2, true}, {2, 3, false}, {3, 3, true}, {3, 4, true}, {3, 6, true}, {3, 7, false}, {4, 10, false}, {5, 10, true}} {
		if got := proven(c.found, c.asked); got != c.want {
			t.Errorf("%d of %d: %v", c.found, c.asked, got)
		}
	}
	known := []cache.Evidence{{UID: 1, MessageID: "a"}, {UID: 2, MessageID: "b"}, {UID: 3, MessageID: "c"}, {UID: 4, MessageID: "d"}}
	if !sameMessages(known, map[uint32]string{1: "a", 2: "b", 4: "d"}) {
		t.Error("one that is gone counts too much")
	}
	if sameMessages(known, map[uint32]string{1: "a", 2: "b", 3: "c", 4: "x"}) {
		t.Error("another message with a UID that is known does not count")
	}
}

// TestRenamedElsewhere is another program that renames folders. All folders have the same UIDVALIDITY in the second round.
func TestRenamedElsewhere(t *testing.T) {
	for _, validity := range []uint32{0, 7} {
		t.Run(fmt.Sprint("validity ", validity), func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			e.validity.Store(validity)
			e.mustCreate("Family", "Family/Kids", "Family/Kids/Empty", "Work", "Other")
			e.many("Family", "f", 12)
			e.many("Family/Kids", "k", 1)
			e.many("Work", "w", 2)
			e.many("Other", "o", 4)
			e.start(password)
			e.eventually("messages", func() string {
				return e.lines(`SELECT (SELECT COUNT(*) FROM messages) || ' ' || (SELECT COUNT(*) FROM mailboxes WHERE uidnext IS NULL)`)
			}, "19 0") // without them, there is nothing to recognise a folder by
			e.share("Family", "Family/Kids", "Family/Kids/Empty", "Work")
			ids := []int64{e.box("Family"), e.box("Family/Kids"), e.box("Family/Kids/Empty"), e.box("Work")}
			_, err := e.db.Exec(`UPDATE mail_settings SET archive_folder = 'Work'`)
			e.must(err)
			before := e.lines(`SELECT COUNT(*) || '/' || MAX(id) FROM messages`)

			// All at once, and there is a new one that has nothing to do with it.
			for _, inside := range []string{"", "/Kids", "/Kids/Empty"} { // real servers take them along
				e.must(e.user.Rename("Family"+inside, "Home/Loved ones"+inside, nil))
			}
			e.must(e.user.Rename("Work", "Job", nil))
			e.mustCreate("New")
			e.many("New", "n", 12)
			e.eventuallyList("New", "n12* n11* n10* n9* n8* n7* n6* n5* n4* n3* n2* n1*")

			for i, name := range []string{"Home/Loved ones", "Home/Loved ones/Kids", "Home/Loved ones/Kids/Empty", "Job"} {
				if e.box(name) != ids[i] {
					t.Errorf("%s has another id", name)
				}
			}
			if got, want := e.shared(), "Home/Loved ones:f1,f10,f11,f12,f2,f3,f4,f5,f6,f7,f8,f9 Home/Loved ones/Kids:k1 Home/Loved ones/Kids/Empty: Job:w1,w2"; got != want {
				t.Errorf("zoe sees %q, want %q", got, want)
			}
			if got := e.ended(); got != "" {
				t.Errorf("alice is told %q", got)
			}
			if got := e.lines(`SELECT archive_folder FROM mail_settings`); got != "Job" {
				t.Errorf("archive = %q", got)
			}
			if got := e.lines(`SELECT COUNT(*) || '/' || MAX(id) FROM messages WHERE subject NOT LIKE 'n%'`); got != before {
				t.Errorf("messages were loaded again: %s, then %s", before, got)
			}
		})
	}
}

// TestNotTheSameFolder is what must not be taken for a folder that is shared. Zoe gets nothing of it, not even for a moment.
func TestNotTheSameFolder(t *testing.T) {
	for _, c := range []struct {
		name      string
		validity  uint32
		messages  int
		elsewhere func(e *env)
		folder    string // with what is new
		want      string // what zoe still sees
		ended     string
	}{
		{"the same name with other mail", 0, 4, func(e *env) {
			e.must(e.user.Delete("Family"))
			e.mustCreate("Family")
			e.many("Family", "secret", 2)
		}, "Family", "", "Family>zoe" + since},
		{"the same name and UIDVALIDITY with other mail", 7, 4, func(e *env) {
			e.must(e.user.Delete("Family"))
			e.mustCreate("Family")
			e.many("Family", "secret", 2)
		}, "Family", "", "Family>zoe" + since},
		{"another name and the same UIDVALIDITY with other mail", 7, 4, func(e *env) {
			e.mustCreate("Diary")
			e.many("Diary", "secret", 6)
			e.must(e.user.Delete("Family"))
		}, "Diary", "", "Family>zoe" + since},
		{"one old message among others", 7, 8, func(e *env) {
			e.mustCreate("Diary")
			e.many("Diary", "f", 1)
			e.many("Diary", "secret", 9)
			e.must(e.user.Delete("Family"))
		}, "Diary", "", "Family>zoe" + since},
		{"an empty folder", 7, 0, func(e *env) {
			e.must(e.user.Rename("Family", "Diary", nil))
			e.many("Diary", "secret", 2)
		}, "Diary", "", "Family>zoe" + since},
		{"two that could be it", 7, 4, func(e *env) {
			e.mustCreate("Diary", "Copy")
			e.many("Diary", "f", 4)
			e.many("Copy", "f", 4)
			e.many("Diary", "secret", 2)
			e.must(e.user.Delete("Family"))
		}, "Diary", "", "Family>zoe" + since},
		{"the old one is still there", 7, 4, func(e *env) {
			e.mustCreate("Diary")
			e.many("Diary", "f", 4)
			e.many("Diary", "secret", 2)
		}, "Diary", "Family:f1,f2,f3,f4", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			e.validity.Store(c.validity)
			e.mustCreate("Family")
			e.many("Family", "f", c.messages)
			e.start(password)
			e.eventually("messages", func() string {
				return e.lines(`SELECT COUNT(m.id) || '/' || (COALESCE(b.uidvalidity, 0) > 0) FROM mailboxes AS b LEFT JOIN messages AS m ON m.mailbox_id = b.id WHERE b.name = 'Family'`)
			}, fmt.Sprint(c.messages, "/1"))
			e.share("Family")
			seen := e.watch()
			c.elsewhere(e)
			e.eventually("the new one", func() string {
				return fmt.Sprint(strings.Contains(e.list(c.folder), "secret2*"))
			}, "true")
			e.eventually("zoe's folders", e.shared, c.want)
			e.eventually("what alice is told", e.ended, c.ended)
			e.rounds()
			if got := e.ended(); got != c.ended {
				t.Errorf("later, alice is told %q", got)
			}
			if got := seen(); slices.ContainsFunc(got, func(s string) bool { return strings.HasPrefix(s, "secret") }) {
				t.Errorf("zoe has seen %q", got)
			}
		})
	}
}

// TestRestoredFolder has the same messages with a new UIDVALIDITY and other UIDs.
func TestRestoredFolder(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.mustCreate("Family")
	e.many("Family", "f", 6)
	e.user.Append("Family", body("From: x@x.test\r\nSubject: nameless\r\n\r\nHello\r\n"), &imap.AppendOptions{}) //nolint:errcheck
	e.start(password)
	e.eventuallyList("Family", "nameless* f6* f5* f4* f3* f2* f1*")
	e.share("Family")
	id := e.box("Family")

	e.away("Family", func() {
		e.must(e.user.Delete("Family"))
		e.mustCreate("Family")
		e.deliver("Family", "new", "")
		for _, s := range []string{"f6", "f5", "f5", "f3", "f2", "f1"} { // f4 was not in the backup, and f5 is there twice
			e.deliver("Family", s, "")
		}
		e.user.Append("Family", body("From: x@x.test\r\nSubject: nameless\r\n\r\nHello\r\n"), &imap.AppendOptions{}) //nolint:errcheck
	})
	e.eventuallyList("Family", "nameless* f1* f2* f3* f5* f5* f6* new*")
	e.eventually("zoe's folders", e.shared, "Family:f1,f2,f3,f5,f5,f6,nameless*,new*")
	if e.box("Family") != id || e.ended() != "" {
		t.Errorf("another id, or alice is told %q", e.ended())
	}
	e.eventually("what still waits", func() string { return e.lines(`SELECT message_id FROM seen_again`) }, "")
}

// away changes the folders while Scrinium is not running. Otherwise it may look at a folder that is only half restored.
// It returns once Scrinium has noticed that anew has another UIDVALIDITY, unless that is empty.
func (e *env) away(anew string, change func()) {
	e.t.Helper()
	validity := func() string {
		return e.lines(`SELECT COALESCE(uidvalidity, 0) FROM mailboxes WHERE name = ?`, anew)
	}
	before := validity()
	e.manager.Close()
	change()
	e.manager = NewManager(e.store, e.cache, e.hub, Options{Poll: 100 * time.Millisecond, MinBackoff: 20 * time.Millisecond})
	e.must(e.manager.Start())
	e.t.Cleanup(e.manager.Close)
	if anew != "" {
		e.eventually("another UIDVALIDITY", func() string { return fmt.Sprint(validity() != before) }, "true")
	}
}

// TestFilledWhileAsking has messages that arrive after the folder was opened, but before Scrinium looks for those it knows.
func TestFilledWhileAsking(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.mustCreate("Family")
	e.many("Family", "f", 4)
	var fill atomic.Bool
	e.onSelect = func(mailbox string, _ *imap.SelectData) {
		if mailbox == "Family" && fill.Swap(false) {
			e.many("Family", "f", 4)
		}
	}
	e.start(password)
	e.eventuallyList("Family", "f4* f3* f2* f1*")
	e.share("Family")
	e.away("Family", func() {
		e.must(e.user.Delete("Family"))
		e.mustCreate("Family")
		fill.Store(true)
	})
	e.eventually("zoe's folders", e.shared, "Family:f1,f2,f3,f4")
	e.eventually("what still waits", func() string { return e.lines(`SELECT COUNT(*) FROM seen_again`) }, "0")
}

func body(text string) literal { return literal{strings.NewReader(text), int64(len(text))} }

// TestLongFolderIsRestored is loaded in several parts. Scrinium is stopped in between.
func TestLongFolderIsRestored(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.mustCreate("Family")
	n := 2*batchSize + 20
	e.many("Family", "f", n)
	e.start(password)
	e.patience = 30 * time.Second
	count := func() string { return e.lines(`SELECT COUNT(*) FROM messages`) }
	e.eventually("messages", count, fmt.Sprint(n))
	e.share("Family")
	id := e.box("Family")
	e.away("Family", func() {
		e.must(e.user.Delete("Family"))
		e.mustCreate("Family")
		e.many("Family", "f", n)
	})
	// As far as the first part, and then again with another connection to the database.
	e.eventually("the first part", func() string {
		return e.lines(`SELECT EXISTS (SELECT 1 FROM seen_again) AND EXISTS (SELECT 1 FROM messages)`)
	}, "1")
	e.away("", func() {})
	e.eventually("messages", count, fmt.Sprint(n))
	e.eventually("what zoe has read", func() string {
		return e.lines(`SELECT COUNT(*) FROM seen_here WHERE user_id = 2`)
	}, fmt.Sprint(n))
	e.eventually("what still waits", func() string { return e.lines(`SELECT COUNT(*) FROM seen_again`) }, "0")
	if e.box("Family") != id || !strings.HasPrefix(e.shared(), "Family:") {
		t.Error("it is not shared any more")
	}
}

// TestBreaksOffWhileAsking loses the connection before it is known whether a folder is the same.
func TestBreaksOffWhileAsking(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.mustCreate("Family")
	e.many("Family", "f", 4)
	var broken sync.Map
	e.onSearch = func(c *imap.SearchCriteria) {
		if len(c.Header) == 0 {
			return
		}
		if n, _ := broken.LoadOrStore("n", new(int)); *n.(*int) < 3 {
			*n.(*int)++
			if e.shared() != "Family:f1,f2,f3,f4" {
				e.t.Error("something is gone before anyone knows")
			}
			e.connMu.Lock()
			for _, conn := range e.conns {
				conn.Close()
			}
			e.connMu.Unlock()
		}
	}
	e.start(password)
	e.eventuallyList("Family", "f4* f3* f2* f1*")
	e.share("Family")
	e.away("Family", func() {
		e.must(e.user.Delete("Family"))
		e.mustCreate("Family")
		e.many("Family", "f", 5)
	})
	e.eventuallyList("Family", "f5* f4* f3* f2* f1*")
	e.eventually("zoe's folders", e.shared, "Family:f1,f2,f3,f4,f5*")
	if got := e.ended(); got != "" {
		t.Errorf("alice is told %q", got)
	}
}

// TestDeletedHere is no news for alice, but what another program has deleted is.
func TestDeletedHere(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.mustCreate("Trash", "Family", "Work")
	e.start(password)
	e.eventuallyState(Idle)
	e.share("Family", "Work")
	_, err := e.remove("Family")
	e.must(err)
	if got := e.shared() + "|" + e.ended(); got != "Work:|" {
		t.Errorf("after deleting it here: %q", got)
	}
	e.must(e.user.Delete("Work"))
	e.eventually("what alice is told", e.ended, "Work>zoe"+since)
}

// TestSameOnServers does it with real servers, which take the folders inside along, and give UIDVALIDITY as they like.
func TestSameOnServers(t *testing.T) {
	for _, server := range []struct {
		name, setting string
		port          int
	}{{"Dovecot", "SCRINIUM_TEST_DOVECOT", 31143}, {"GreenMail", "SCRINIUM_TEST_GREENMAIL", 3143}} {
		t.Run(server.name, func(t *testing.T) {
			addr := fmt.Sprint("localhost:", server.port)
			if conn, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
				conn.Close()
			} else if os.Getenv(server.setting) == "" {
				t.Skip("it is not running, start it with: make services-up")
			}
			e := newEnv(t)
			user := fmt.Sprintf("same%d@example.test", time.Now().UnixNano()) // mailboxes outlive the test
			other, err := connect.IMAP(t.Context(), connect.Server{Host: "localhost", Port: server.port, Security: connect.None, Username: user, Password: "pass"}, nil)
			e.must(err)
			defer other.Close()
			list, err := other.List("", "*", nil).Collect()
			e.must(err)
			d := string(list[0].Delim)
			put := func(mailbox string, subjects ...string) {
				t.Helper()
				for _, s := range subjects {
					text := "From: bob@example.test\r\nMessage-ID: <" + s + "@test>\r\nSubject: " + s + "\r\n\r\nHello\r\n"
					cmd := other.Append(mailbox, int64(len(text)), nil)
					_, err := cmd.Write([]byte(text))
					e.must(err)
					e.must(cmd.Close())
					_, err = cmd.Wait()
					e.must(err)
				}
			}
			for _, name := range []string{"Family", "Family" + d + "Kids", "Family" + d + "Empty", "Work", "Old"} {
				e.must(other.Create(name, nil).Wait())
			}
			put("Family", "f1", "f2", "f3", "f4")
			put("Family"+d+"Kids", "k1")
			put("Work", "w1", "w2", "w3")
			put("Old", "o1", "o2", "o3")
			e.account, err = e.store.Create(t.Context(), userID, accounts.Settings{Enabled: true, Mail: &accounts.MailSettings{Email: user, Username: user, IMAPHost: "localhost", IMAPPort: server.port, IMAPSecurity: connect.None, SMTPHost: "localhost", SMTPPort: 25, SMTPSecurity: connect.None}}, accounts.MailPassword("pass"))
			e.must(err)
			e.must(e.manager.Start())
			t.Cleanup(e.manager.Close)
			e.eventuallyState(Idle)
			e.share("Family", "Family"+d+"Kids", "Family"+d+"Empty", "Work", "Old")
			seen := e.watch()

			// Renamed, with those inside.
			e.must(other.Rename("Family", "Relatives", nil).Wait())
			family := "Relatives:f1,f2,f3,f4 Relatives" + d + "Empty: Relatives" + d + "Kids:k1"
			e.eventually("zoe's folders", e.shared, "Old:o1,o2,o3 "+family+" Work:w1,w2,w3")
			// Made anew, with other mail.
			e.must(other.Delete("Work").Wait())
			e.must(other.Create("Work", nil).Wait())
			put("Work", "secret1", "secret2")
			e.eventually("the new one", func() string { return e.list("Work") }, "secret2* secret1*")
			e.eventually("zoe's folders", e.shared, "Old:o1,o2,o3 "+family)
			e.eventually("what alice is told", e.ended, "Work>zoe"+since)
			// Restored.
			e.away("Old", func() {
				e.must(other.Delete("Old").Wait())
				e.must(other.Create("Old", nil).Wait())
				put("Old", "o3", "o2", "o1", "o4")
			})
			e.eventually("zoe's folders", e.shared, "Old:o1,o2,o3,o4* "+family)
			if got := e.ended(); got != "Work>zoe"+since {
				t.Errorf("alice is told %q", got)
			}
			if got := seen(); slices.Contains(got, "secret1") || slices.Contains(got, "secret2") {
				t.Errorf("zoe has seen %q", got)
			}
		})
	}
}
