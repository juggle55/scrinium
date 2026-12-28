package mailsync

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/search"
)

// write delivers a message whose text begins with so much else that it is not in the
// preview. Otherwise, the cache would find it without the server.
func (e *env) write(mailbox, subject, text string, day int) {
	e.t.Helper()
	text = strings.Repeat("Good morning. ", mime.SnippetLength/10) + "\r\n" + text
	body := "From: Bob <bob@example.test>\r\nSubject: " + subject + "\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" + text + "\r\n"
	_, err := e.user.Append(mailbox, literal{strings.NewReader(body), int64(len(body))},
		&imap.AppendOptions{Time: time.Date(2026, 7, day, 12, 0, 0, 0, time.UTC)})
	e.must(err)
}

func (e *env) startSearch(ctx context.Context, query string, mailboxID int64) *TextSearch {
	e.t.Helper()
	q, err := search.Parse(query, time.UTC)
	e.must(err)
	s, err := e.manager.SearchTexts(ctx, userID, userID, q, mailboxID)
	e.must(err)
	e.t.Cleanup(s.Cancel)
	return s
}

// result waits for the end and returns the subjects in order, with the last
// event of each account.
func (e *env) result(s *TextSearch) (subjects string, done map[int64]TextEvent) {
	e.t.Helper()
	var list []string
	done = map[int64]TextEvent{}
	timeout := time.After(20 * time.Second)
	for {
		select {
		case event, open := <-s.Events:
			if !open {
				return strings.Join(list, ","), done
			}
			for _, id := range event.IDs {
				l, err := e.cache.Locate(context.Background(), userID, id)
				e.must(err)
				var subject string
				e.must(e.db.QueryRow(`SELECT subject FROM messages WHERE id = ?`, l.ID).Scan(&subject))
				list = append(list, subject)
			}
			if event.Done {
				done[event.AccountID] = event
			}
		case <-timeout:
			e.t.Fatal("the search does not end")
		}
	}
}

func (e *env) expectTexts(query string, mailboxID int64, want string) {
	e.t.Helper()
	got, done := e.result(e.startSearch(context.Background(), query, mailboxID))
	if got != want {
		e.t.Errorf("%q: got %q, want %q", query, got, want)
	}
	for _, d := range done {
		if d.Error != nil || d.Incomplete {
			e.t.Errorf("%q: %+v", query, d)
		}
	}
}

func (e *env) mailboxID(name string) (id int64) {
	e.t.Helper()
	e.must(e.db.QueryRow(`SELECT id FROM mailboxes WHERE name = ?`, name).Scan(&id))
	return id
}

func TestSearchTexts(t *testing.T) {
	e := newEnv(t)
	for _, name := range []string{"Archive", "Trash", "Junk"} {
		e.must(e.user.Create(name, nil))
	}
	e.write("INBOX", "Versicherungsnummer", "invoice attached", 1)
	e.write("INBOX", "plain", "the invoice for Größe", 2)
	e.write("INBOX", "invoice", "found without the server", 3)
	e.write("INBOX", "paid", "invoice paid already", 4)
	e.write("Archive", "old", "an old invoice", 5)
	e.write("Trash", "trashed", "invoice", 6)
	e.write("Junk", "spam", "invoice", 7)
	e.manager.opts.Poll = time.Hour // so that no sync repairs what is changed below
	e.start(password)
	e.eventuallyState(Idle)
	e.eventuallyList("INBOX", "paid* invoice* plain* Versicherungsnummer*")
	e.eventuallyList("Junk", "spam*")
	e.eventuallyList("Trash", "trashed*")

	for query, want := range map[string]string{
		"invoice":                  "paid,plain,Versicherungsnummer,old",
		"nummer invoice":           "Versicherungsnummer", // one word in the subject, one in the text
		"invoice Größe":            "plain",
		`"invoice for"`:            "plain",
		"invoice -already":         "plain,Versicherungsnummer,old",
		"invoice -nummer":          "paid,plain,old",
		"invoice after:2026-07-02": "paid,plain,old",
		"invoice after:2026-07-02 before:2026-07-04": "plain",
		"invoice -before:2026-07-05":                 "old",
		"invoice in:archive":                         "old",
		"invoice in:trash":                           "trashed",
		"invoice from:bob is:unread subject:old":     "old",
		"invoice is:read":                            "",
		"nowhere":                                    "",
		`in"voice\`:                                  "",
	} {
		e.expectTexts(query, 0, want)
	}
	e.expectTexts("invoice", e.mailboxID("Trash"), "trashed")

	// Nothing to ask the servers for.
	for _, query := range []string{"", "is:unread", "-invoice", "from:bob"} {
		if s := e.startSearch(context.Background(), query, 0); len(s.Accounts) != 0 {
			t.Errorf("%q asks the server", query)
		}
	}
	q, _ := search.Parse("x in:nowhere", time.UTC)
	var wrong *invalid.Error
	if _, err := e.manager.SearchTexts(context.Background(), userID, userID, q, 0); !errors.As(err, &wrong) {
		t.Errorf("unknown folder: %v", err)
	}

	// Folders are only read.
	if got := e.list("INBOX"); strings.Count(got, "*") != 4 {
		t.Errorf("flags changed: %s", got)
	}
	// A message that is not cached, as during a first sync.
	_, err := e.db.Exec(`DELETE FROM messages WHERE subject = 'paid'`)
	e.must(err)
	got, done := e.result(e.startSearch(context.Background(), "invoice in:inbox", 0))
	if got != "plain,Versicherungsnummer" || !done[e.account.ID].Incomplete {
		t.Errorf("got %q %+v", got, done)
	}
	_, err = e.db.Exec(`UPDATE mailboxes SET uidvalidity = uidvalidity + 1 WHERE name = 'Archive'`)
	e.must(err)
	if got, done := e.result(e.startSearch(context.Background(), "invoice in:archive", 0)); got != "" || !done[e.account.ID].Incomplete {
		t.Errorf("replaced folder: got %q %+v", got, done)
	}
}

func TestSearchTextsLimit(t *testing.T) {
	e := newEnv(t)
	for i := range MaxTextHits + 5 {
		e.write("INBOX", fmt.Sprint("m", i), "invoice", 1+i%28)
	}
	e.start(password)
	e.eventuallyState(Idle)
	s := e.startSearch(context.Background(), "invoice", 0)
	hits := 0
	for event := range s.Events {
		hits += len(event.IDs)
	}
	if hits != MaxTextHits || !errors.Is(s.Err(), ErrLimit) {
		t.Errorf("%d hits, %v", hits, s.Err())
	}
}

// addAccount adds another account of the same user.
func (e *env) addAccount(port int, password string) int64 {
	e.t.Helper()
	a, err := e.store.Create(context.Background(), userID, accounts.Settings{Enabled: true, Mail: &accounts.MailSettings{Email: "other@example.test", Username: username, IMAPHost: "127.0.0.1", IMAPPort: port, IMAPSecurity: connect.None, SMTPHost: "127.0.0.1", SMTPPort: 25, SMTPSecurity: connect.None}}, accounts.MailPassword(password))
	e.must(err)
	_, err = e.db.Exec(`INSERT INTO mailboxes (account_id, name, role, uidvalidity) VALUES (?, 'INBOX', 'inbox', 1)`, a.ID)
	e.must(err)
	return a.ID
}

func TestSearchTextsPartialFailure(t *testing.T) {
	e := newEnv(t)
	e.write("INBOX", "one", "invoice", 1)
	e.manager.opts.TextTimeout = 300 * time.Millisecond
	e.start(password)
	e.eventuallyList("INBOX", "one*")

	// Accepts connections, but never says anything.
	silent, err := net.Listen("tcp", "127.0.0.1:0")
	e.must(err)
	defer silent.Close()
	refusing := e.addAccount(e.addr.Port, "wrong")
	closed := e.addAccount(1, "x")
	quiet := e.addAccount(silent.Addr().(*net.TCPAddr).Port, "x")
	s := e.startSearch(context.Background(), "invoice", 0)
	done := map[int64]TextEvent{}
	hits := 0
	for len(done) < 3 {
		event := <-s.Events
		hits += len(event.IDs)
		if event.Done {
			done[event.AccountID] = event
		}
	}
	if hits != 1 || done[e.account.ID].Error != nil || !strings.Contains(done[refusing].Error.String(), "refused the login") ||
		!strings.Contains(done[closed].Error.String(), "Nothing answers") {
		t.Errorf("%d hits, %+v", hits, done)
	}

	// The account that is still being searched is changed.
	e.must(e.manager.Change(quiet, func() error { return nil }))
	if event := <-s.Events; event.AccountID != quiet || !strings.Contains(event.Error.String(), "was changed") {
		t.Errorf("changed account: %+v", event)
	}

	// The server takes too long to search.
	block := make(chan struct{})
	defer close(block)
	e.onSearch = func(*imap.SearchCriteria) { <-block }
	_, done = e.result(e.startSearch(context.Background(), "invoice", e.mailboxID("INBOX")))
	if !strings.Contains(done[e.account.ID].Error.String(), "in time") {
		t.Errorf("slow server: %+v", done)
	}
}

func TestSearchTextsCancelAndReplace(t *testing.T) {
	e := newEnv(t)
	e.write("INBOX", "zero", "x", 1)
	e.write("INBOX", "one", "invoice", 1)
	started, block := make(chan struct{}, 10), make(chan struct{})
	var blocked atomic.Bool
	blocked.Store(true)
	e.onSearch = func(*imap.SearchCriteria) {
		started <- struct{}{}
		if blocked.Load() {
			<-block
		}
	}
	e.start(password)
	e.eventuallyList("INBOX", "one* zero*")
	e.eventuallyState(Idle)
	_, err := e.manager.Open(context.Background(), e.locate("zero"))
	e.must(err)
	goroutines := func() int { // of the search
		buf := make([]byte, 1<<20)
		stacks := string(buf[:runtime.Stack(buf, true)])
		return strings.Count(stacks, "(*Manager).SearchTexts") + strings.Count(stacks, "(*Manager).searchAccount")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	first := e.startSearch(ctx, "invoice", 0)
	<-started

	// Another message can be opened meanwhile.
	e.write("INBOX", "two", "x", 2)
	e.eventuallyList("INBOX", "two* one* zero*")
	_, err = e.manager.Open(context.Background(), e.locate("two"))
	e.must(err)

	second := e.startSearch(context.Background(), "invoice", 0)
	for range first.Events {
	}
	if !errors.Is(first.Err(), ErrReplaced) {
		t.Errorf("first search: %v", first.Err())
	}
	<-started
	second.Cancel()
	for range second.Events {
	}
	e.eventually("goroutines", func() string { return fmt.Sprint(goroutines()) }, "0")
	e.connMu.Lock()
	open := slices.Clone(e.conns[len(e.conns)-2:])
	e.connMu.Unlock()
	close(block)
	blocked.Store(false)
	for _, c := range open {
		// The server notices that the connection is closed, and closes it, too.
		e.eventually("connection", func() string {
			_, err := c.Write(nil)
			return fmt.Sprint(errors.Is(err, net.ErrClosed))
		}, "true")
	}

	if got, _ := e.result(e.startSearch(context.Background(), "invoice", 0)); got != "one" {
		t.Errorf("after cancelling: %q", got)
	}
	e.manager.StopSearches()
	q, _ := search.Parse("invoice", time.UTC)
	if _, err := e.manager.SearchTexts(context.Background(), userID, userID, q, 0); err == nil {
		t.Error("a search started during shutdown")
	}
}

func TestSearchTextsOnRealServers(t *testing.T) {
	for _, s := range []struct {
		env, password string
		port          int
		parts         string // what "nummer" finds
	}{
		{"SCRINIUM_TEST_GREENMAIL", "x", 3143, "one"}, {"SCRINIUM_TEST_DOVECOT", "pass", 31143, ""},
	} {
		t.Run(s.env, func(t *testing.T) {
			if os.Getenv(s.env) == "" {
				t.Skip("not running")
			}
			e := newEnv(t)
			user := fmt.Sprint("texts", time.Now().UnixNano())
			server := connect.Server{Host: "localhost", Port: s.port, Security: connect.None, Username: user, Password: s.password}
			c, err := connect.IMAP(context.Background(), server, nil)
			e.must(err)
			defer c.Close()
			// What is searched for is behind the preview, as in write.
			before := strings.Repeat("Good morning. ", mime.SnippetLength/10) + "\r\n"
			for _, m := range []string{
				"Subject: one\r\n\r\n" + before + "Versicherungsnummer invoice\r\n",
				"Subject: Kundennummer\r\n\r\n" + before + "your invoice\r\n",
				"Subject: three\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n" +
					base64.StdEncoding.EncodeToString([]byte(before+"Größe invoice paid")) + "\r\n",
			} {
				a := c.Append("INBOX", int64(len(m)), nil)
				_, err := a.Write([]byte(m))
				e.must(err)
				e.must(a.Close())
				_, err = a.Wait()
				e.must(err)
			}
			e.addr.Port = s.port
			e.startAs(user, s.password)
			e.eventuallyList("INBOX", "three* Kundennummer* one*")
			e.eventuallyState(Idle)
			find := func(query string) string {
				got, done := e.result(e.startSearch(context.Background(), query, 0))
				if d := done[e.account.ID]; d.Error != nil || d.Incomplete {
					t.Errorf("%q: %+v", query, d)
				}
				list := strings.Split(got, ",")
				slices.Sort(list)
				return strings.Join(list, ",")
			}
			for query, want := range map[string]string{
				"invoice": "Kundennummer,one,three", "invoice -paid": "Kundennummer,one", "größe": "three",
				"your invoice nummer": "Kundennummer", "nummer": s.parts, `"invoice paid"`: "three", "nothing": "",
			} {
				if find(query) != want {
					t.Errorf("%q: got %q, want %q", query, find(query), want)
				}
			}
		})
	}
}
