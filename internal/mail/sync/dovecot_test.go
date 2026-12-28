package mailsync

import (
	"bufio"
	"fmt"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/mail/connect"
)

// TestDovecot runs against a server with CONDSTORE and SPECIAL-USE, which the
// in-memory server lacks. Needs `make services-up`.
func TestDovecot(t *testing.T) {
	const addr = "localhost:31143"
	if conn, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
		conn.Close()
	} else if os.Getenv("SCRINIUM_TEST_DOVECOT") == "" {
		t.Skip("Dovecot is not running, start it with: make services-up")
	}
	e := newEnv(t)
	user := fmt.Sprint("sync", time.Now().UnixNano()) // mailboxes outlive the test
	other, err := imapclient.DialInsecure(addr, nil)
	e.must(err)
	defer other.Close()
	e.must(other.Login(user, "pass").Wait())
	if !other.Caps().Has(imap.CapCondStore) {
		t.Fatal("no CONDSTORE")
	}
	deliver := func(mailbox, subject string) {
		t.Helper()
		body := "From: bob@example.test\r\nSubject: " + subject + "\r\n\r\nHello\r\n"
		cmd := other.Append(mailbox, int64(len(body)), nil)
		_, err := cmd.Write([]byte(body))
		e.must(err)
		e.must(cmd.Close())
		_, err = cmd.Wait()
		e.must(err)
	}
	flag := func(uid imap.UID, f imap.Flag) {
		t.Helper()
		e.must(other.Store(imap.UIDSetNum(uid), &imap.StoreFlags{Op: imap.StoreFlagsAdd, Flags: []imap.Flag{f}}, nil).Close())
	}

	e.must(other.Create("Work", nil).Wait())
	for _, s := range []string{"one", "two", "three"} {
		deliver("INBOX", s)
		deliver("Work", s)
	}
	a, err := e.store.Create(t.Context(), userID, accounts.Settings{Enabled: true, Mail: &accounts.MailSettings{Email: "x@example.test", Username: user, IMAPHost: "localhost", IMAPPort: 31143, IMAPSecurity: connect.None, SMTPHost: "localhost", SMTPPort: 25, SMTPSecurity: connect.None}}, accounts.MailPassword("pass"))
	e.must(err)
	e.account = a
	e.must(e.manager.Start())
	t.Cleanup(e.manager.Close)
	e.eventuallyList("INBOX", "three* two* one*")
	e.eventuallyList("Work", "three* two* one*")
	e.eventuallyState(Idle)

	for _, mailbox := range []string{"INBOX", "Work"} { // IDLE, and STATUS polling
		_, err := other.Select(mailbox, nil).Wait()
		e.must(err)
		flag(1, imap.FlagSeen)
		e.eventuallyList(mailbox, "three* two* one")
		flag(2, imap.FlagDeleted)
		e.must(other.Expunge().Close())
		e.eventuallyList(mailbox, "three* one")
		deliver(mailbox, "four")
		e.eventuallyList(mailbox, "four* three* one")
	}

	e.must(other.Unselect().Wait())
	e.must(other.Rename("Work", "Office", nil).Wait())
	e.eventuallyList("Office", "four* three* one")
	e.eventuallyList("Work", "")

	var roles string
	e.must(e.db.QueryRow(`SELECT group_concat(name || '=' || role, ' ') FROM (SELECT * FROM mailboxes WHERE role IS NOT NULL ORDER BY name)`).Scan(&roles))
	if !strings.Contains(roles, "Junk=junk") || !strings.Contains(roles, "Sent=sent") {
		t.Errorf("roles = %s", roles)
	}
}

// TestDovecotFolderNames is about names outside ASCII and those with "&". If one cannot be read, the
// whole account does not sync.
func TestDovecotFolderNames(t *testing.T) {
	const addr = "localhost:31143"
	if conn, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
		conn.Close()
	} else if os.Getenv("SCRINIUM_TEST_DOVECOT") == "" {
		t.Skip("Dovecot is not running, start it with: make services-up")
	}
	e := newEnv(t)
	user := fmt.Sprint("names", time.Now().UnixNano())
	c, err := connect.IMAP(t.Context(), connect.Server{Host: "localhost", Port: 31143, Security: connect.None, Username: user, Password: "pass"}, nil)
	e.must(err)
	defer c.Close()
	// Some come from another program, as it writes them.
	conn, err := net.Dial("tcp", addr)
	e.must(err)
	defer conn.Close()
	other := bufio.NewReader(conn)
	ask := func(command string) (answer string) {
		t.Helper()
		_, err := fmt.Fprintf(conn, "x %s\r\n", command)
		e.must(err)
		for {
			line, err := other.ReadString('\n')
			e.must(err)
			if answer += line; strings.HasPrefix(line, "x ") {
				if !strings.HasPrefix(line, "x OK") {
					t.Fatalf("%s: %s", command, line)
				}
				return answer
			}
		}
	}
	ask("LOGIN " + user + " pass")
	ask(`CREATE "Rock &- Roll"`)
	ask(`CREATE "Caf&AOk-"`)
	names := []string{"Rock & Roll", "Café", "Büro & Co", "日本", "&AOk-"}
	for _, name := range names[2:] {
		e.must(c.Create(name, nil).Wait())
	}
	list := ask(`LIST "" "*"`)
	for _, name := range []string{`"B&APw-ro &- Co"`, `&ZeVnLA-`, `&-AOk-`} {
		if !strings.Contains(list, name) {
			t.Errorf("others do not see %s:\n%s", name, list)
		}
	}
	e.account, err = e.store.Create(t.Context(), userID, accounts.Settings{Enabled: true, Mail: &accounts.MailSettings{Email: "x@example.test", Username: user, IMAPHost: "localhost", IMAPPort: 31143, IMAPSecurity: connect.None, SMTPHost: "localhost", SMTPPort: 25, SMTPSecurity: connect.None}}, accounts.MailPassword("pass"))
	e.must(err)
	e.must(e.manager.Start())
	t.Cleanup(e.manager.Close)
	e.eventuallyState(Idle)
	for _, name := range names {
		e.box(name) // it is there
	}
}
