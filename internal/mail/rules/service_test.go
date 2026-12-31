package rules

import (
	"bufio"
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/mail/managesieve"
	"github.com/juggle55/scrinium/internal/secrets"
)

const userID = 1

// bench is an account of Dovecot, with a service.
type bench struct {
	*testing.T
	db      *sql.DB
	store   *accounts.Store
	service *Service
	user    string
	account int64
	folders *folders
	imap    *imapclient.Client // the test itself, as another program
}

// folders are what Scrinium knows of those on the server.
type folders struct {
	mu    sync.Mutex
	names map[string]int64
}

func (f *folders) FolderIDs(context.Context, int64) (map[string]int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.names, nil
}

func (f *folders) RoleTarget(context.Context, int64, cache.Role) (cache.Target, error) {
	return cache.Target{Name: "Trash"}, nil
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// newAccounts returns a store with an account with these settings.
func newAccounts(t *testing.T, in accounts.Settings, password string) (*sql.DB, *accounts.Store, int64) {
	t.Helper()
	database, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	must(t, err)
	t.Cleanup(func() { database.Close() })
	_, err = database.Exec(`INSERT INTO users (id, name, password_hash) VALUES (1, 'ann', 'x')`)
	must(t, err)
	box, err := secrets.New(make([]byte, 32))
	must(t, err)
	store := accounts.NewStore(database, box)
	in.Mail.SMTPHost, in.Mail.SMTPPort, in.Mail.SMTPSecurity, in.Enabled = "localhost", 25, connect.None, true
	a, err := store.Create(t.Context(), userID, in, accounts.MailPassword(password))
	must(t, err)
	return database, store, a.ID
}

func newBench(t *testing.T, names ...string) *bench {
	t.Helper()
	if os.Getenv("SCRINIUM_TEST_DOVECOT") == "" {
		t.Skip("not running")
	}
	b := &bench{T: t, user: fmt.Sprintf("rules%d", time.Now().UnixNano()), folders: &folders{names: map[string]int64{"INBOX": 1, "Trash": 2}}}
	b.db, b.store, b.account = newAccounts(t, accounts.Settings{Mail: &accounts.MailSettings{Email: b.user + "@example.test", Username: b.user, IMAPHost: "localhost", IMAPPort: 31143, IMAPSecurity: connect.None, SievePort: 24190}}, "pass")
	b.service = NewService(b.store, b.folders, events.NewHub())
	t.Cleanup(b.service.Close)
	b.imap = login(t, "localhost:31143", b.user, "pass")
	for _, n := range names {
		b.create(n)
	}
	return b
}

func login(t *testing.T, addr, user, password string) *imapclient.Client {
	t.Helper()
	host, _, _ := net.SplitHostPort(addr)
	var port int
	fmt.Sscan(addr[len(host)+1:], &port) //nolint:errcheck
	c, err := connect.IMAP(t.Context(), connect.Server{Host: host, Port: port, Security: connect.None, Username: user, Password: password}, nil)
	must(t, err)
	t.Cleanup(func() { c.Close() })
	return c
}

func (b *bench) create(name string) {
	b.Helper()
	must(b.T, b.imap.Create(name, nil).Wait())
	b.folders.mu.Lock()
	defer b.folders.mu.Unlock()
	b.folders.names[name] = int64(len(b.folders.names) + 1)
}

func (b *bench) load() Page {
	b.Helper()
	p, err := b.service.Load(b.Context(), userID, b.account)
	must(b.T, err)
	if p.Problem != nil {
		b.Fatal(p.Problem)
	}
	return p
}

func (b *bench) save(c Content) Page {
	b.Helper()
	p, err := b.service.Save(b.Context(), userID, b.account, Change{Version: b.load().Version, Content: c})
	must(b.T, err)
	return p
}

// sieve is another program that changes scripts.
func (b *bench) sieve(use func(c *managesieve.Client) error) {
	b.Helper()
	c, err := connect.Sieve(b.Context(), connect.Server{Host: "localhost", Port: 24190, Security: connect.None, Username: b.user, Password: "pass"})
	must(b.T, err)
	defer c.Close()
	must(b.T, use(c))
}

// encode writes a text for a header.
func encode(s string) string {
	var words []string
	for part := range slices.Chunk([]rune(s), 10) {
		words = append(words, "=?utf-8?b?"+base64.StdEncoding.EncodeToString([]byte(string(part)))+"?=")
	}
	return strings.Join(words, "\r\n ")
}

// deliver hands over a message as the mail server does that receives it.
func (b *bench) deliver(from, headers, body string) {
	b.Helper()
	conn, err := tls.Dial("tcp", "localhost:31024", &tls.Config{InsecureSkipVerify: true}) // made up by the container
	must(b.T, err)
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(20 * time.Second)) //nolint:errcheck
	in := bufio.NewReader(conn)
	expect := func(code string) {
		for {
			line, err := in.ReadString('\n')
			must(b.T, err)
			if !strings.HasPrefix(line, code) {
				b.Fatal(line)
			}
			if line[3] == ' ' {
				return
			}
		}
	}
	expect("220")
	for _, x := range [][2]string{{"LHLO test", "250"}, {"MAIL FROM:<" + from + ">", "250"}, {"RCPT TO:<" + b.user + ">", "250"}, {"DATA", "354"},
		{fmt.Sprintf("From: Bob <%s>\r\nTo: %s@example.test\r\nMessage-ID: <%d@x.test>\r\n%s\r\n\r\n%s\r\n.", from, b.user, rand.Int64(), headers, body), "250"}} {
		fmt.Fprintf(conn, "%s\r\n", x[0])
		expect(x[1])
	}
}

// in lists what is in a folder: the subjects, with "." if read, "*" with a star and "+" with the tag of the test.
func in(t *testing.T, c *imapclient.Client, folder string) (out []string) {
	t.Helper()
	sel, err := c.Select(folder, &imap.SelectOptions{ReadOnly: true}).Wait()
	must(t, err)
	if sel.NumMessages == 0 {
		return nil
	}
	list, err := c.Fetch(imap.SeqSet{{Start: 1}}, &imap.FetchOptions{Envelope: true, Flags: true}).Collect()
	must(t, err)
	for _, m := range list {
		s := m.Envelope.Subject
		if slices.Contains(m.Flags, imap.FlagSeen) {
			s += "."
		}
		if slices.Contains(m.Flags, imap.FlagFlagged) {
			s += "*"
		}
		if slices.ContainsFunc(m.Flags, func(f imap.Flag) bool { return strings.EqualFold(string(f), "b&apw-ro") }) {
			s += "+"
		}
		out = append(out, s)
	}
	return out
}

func (b *bench) has(folder string, want ...string) {
	b.Helper()
	if got := in(b.T, b.imap, folder); !slices.Equal(got, want) {
		b.Errorf("%s: %q, want %q", folder, got, want)
	}
}

func TestRulesSortMail(t *testing.T) {
	b := newBench(t, "Büro", "Büro/2026", "News", "Files")
	p := b.load()
	if p.Version != "" || p.Active || p.Rules == nil || p.Features != (Features{true, true, true, true, true, true, true}) {
		t.Fatalf("%+v", p)
	}
	stop := func(t Then) Then { t.Stop = true; return t }
	p = b.save(Content{Rules: []Rule{
		rule(Condition{Field: Sender, Match: Is, Text: "boss@x.test"}, stop(Then{Folder: "Büro/2026", Star: true, Tag: "b&apw-ro"})),
		rule(Condition{Field: Sender, Match: Begins, Text: "bob <shop"}, stop(Then{Folder: "News", Read: true})),
		rule(Condition{Field: Recipient, Match: Contains, Text: "nobody"}, stop(Then{Trash: true})),
		rule(Condition{Field: List, Match: Is, Text: "News.x.test"}, stop(Then{Folder: "News"})),
		rule(Condition{Field: List, Match: Begins, Text: "dev."}, stop(Then{Folder: "Büro"})),
		rule(Condition{Field: Attachment}, stop(Then{Folder: "Files"})),
		rule(Condition{Field: Larger, Size: 100}, stop(Then{Trash: true})),
		{If: []Condition{{Field: Subject, Match: Contains, Text: "grüße"}, {Field: Subject, Match: Begins, Text: "viele"}}, Then: Then{Read: true}},
		{Any: true, If: []Condition{{Field: Subject, Match: Is, Text: "one"}, {Field: Subject, Match: Is, Text: "viele grüße"}}, Then: Then{Star: true}},
		{Off: true, If: []Condition{{Field: Subject, Match: Contains, Text: "e"}}, Then: Then{Trash: true}},
	}})
	if !p.Active || p.Version == "" || len(p.Rules) != 10 || p.ByHand != "" || len(p.Missing) != 0 {
		t.Fatalf("%+v", p)
	}
	if a, err := b.store.Get(t.Context(), userID, b.account); err != nil || !a.Mail.HasRules || a.Mail.AutoReply != nil {
		t.Errorf("%+v, %v", a, err)
	}
	b.deliver("boss@x.test", "Subject: work", "x")
	b.deliver("shop@x.test", "Subject: sale", "x")
	b.deliver("a@x.test", "Cc: nobody@x.test\r\nSubject: copy", "x")
	b.deliver("a@x.test", "List-Id: The news <news.x.test>\r\nSubject: letter", "x")
	b.deliver("a@x.test", "List-Id: Developers <dev.x.test>\r\nSubject: patch", "x")
	b.deliver("a@x.test", "Subject: file\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=X", "--X\r\nContent-Type: text/plain\r\n\r\nhi\r\n--X\r\nContent-Type: application/pdf\r\nContent-Disposition: attachment; filename=a.pdf\r\n\r\nx\r\n--X--")
	b.deliver("a@x.test", "Subject: picture\r\nMIME-Version: 1.0\r\nContent-Type: multipart/related; boundary=X", "--X\r\nContent-Type: text/plain\r\n\r\nhi\r\n--X\r\nContent-Type: image/png\r\nContent-Disposition: inline; filename=attachment.png\r\n\r\nx\r\n--X--")
	b.deliver("a@x.test", "Subject: large", strings.Repeat(strings.Repeat("x", 70)+"\r\n", 2000))
	b.deliver("a@x.test", "Subject: "+encode("Viele Grüße"), "x")
	b.deliver("a@x.test", "Subject: one", "x")
	b.deliver("a@x.test", "Subject: else", "x")
	b.has("Büro/2026", "work*+")
	b.has("News", "sale.", "letter")
	b.has("Trash", "copy", "large")
	b.has("Büro", "patch")
	b.has("Files", "file")
	b.has("INBOX", "picture", "Viele Grüße.*", "one*", "else")
}

// The server finds exactly what was typed, whatever it is.
func TestRandomTextsOnTheServer(t *testing.T) {
	var texts []string
	r := rand.New(rand.NewPCG(5, uint64(time.Now().UnixNano())))
	for len(texts) < 60 {
		c := rule(Condition{Field: Subject, Match: []Match{Is, Begins}[len(texts)%2], Text: random(r)}, Then{Star: true})
		// Servers may see white space of other kinds as the end of a header.
		if text := c.If[0].Text; c.check() == nil && text == c.If[0].Text && !strings.ContainsAny(text, "\u0085\u2028\u2029") && !slices.ContainsFunc(texts, func(x string) bool {
			return strings.HasPrefix(strings.ToLower(x), strings.ToLower(text)) || strings.HasPrefix(strings.ToLower(text), strings.ToLower(x))
		}) {
			texts = append(texts, text)
		}
	}
	b := newBench(t)
	var all []Rule
	for i, text := range texts {
		b.create(fmt.Sprint("r", i))
		all = append(all, rule(Condition{Field: Subject, Match: []Match{Is, Begins}[i%2], Text: text}, Then{Folder: fmt.Sprint("r", i)}))
	}
	b.save(Content{Rules: all})
	for i, text := range texts {
		b.deliver("a@x.test", "Subject: "+encode(text+[]string{"", "zz"}[i%2]), "x")
	}
	for i, text := range texts {
		if got := in(t, b.imap, fmt.Sprint("r", i)); len(got) != 1 {
			t.Errorf("%q (%s): %q", text, all[i].If[0].Match, got)
		}
	}
	b.has("INBOX")
}

func TestReply(t *testing.T) {
	if os.Getenv("SCRINIUM_TEST_GREENMAIL") == "" {
		t.Skip("GreenMail gets the replies")
	}
	b := newBench(t)
	who := func(name string) (string, *imapclient.Client) {
		addr := fmt.Sprintf("%s%d@example.test", name, time.Now().UnixNano())
		return addr, login(t, "localhost:3143", addr, "x")
	}
	bob, bobs := who("bob")
	name, other := `Ann "A" Müller, \o/`, "info"+b.user+"@example.test"
	a, err := b.store.Get(t.Context(), userID, b.account)
	must(t, err)
	_, err = b.store.ChangeSender(t.Context(), userID, b.account, a.Senders()[0].ID, accounts.SenderChange{Name: &name})
	must(t, err)
	day := func(d int) string { return time.Now().AddDate(0, 0, d).Format(time.RFC3339) }
	reply := Reply{On: true, From: day(-1), Until: day(1), Subject: "Grüße; \"away\"", Text: "Back soon.\n.\n..dots \"quoted\" \\ ${subject}\n\nAnn"}
	b.save(Content{Reply: reply, Rules: []Rule{rule(Condition{Field: Subject, Match: Contains, Text: "a"}, Then{Trash: true, Stop: true})}})
	a, err = b.store.Get(t.Context(), userID, b.account)
	if err != nil || a.Mail.AutoReply == nil || a.Mail.AutoReply.Until != reply.Until {
		t.Errorf("%+v, %v", a.Mail.AutoReply, err)
	}
	wait := func(c *imapclient.Client, n int) {
		t.Helper()
		end := time.Now().Add(5 * time.Second)
		for len(in(t, c, "INBOX")) < n && time.Now().Before(end) {
			time.Sleep(50 * time.Millisecond)
		}
		if got := in(t, c, "INBOX"); len(got) != n {
			t.Errorf("%q, want %d", got, n)
		}
	}
	// Also for what a rule moves, but only once, and not for a list or a program.
	b.deliver(bob, "Subject: a", "x")
	b.deliver(bob, "Subject: b", "x")
	list, lists := who("list")
	b.deliver(list, "List-Id: <x>\r\nPrecedence: list\r\nSubject: c", "x")
	program, programs := who("program")
	b.deliver(program, "Auto-Submitted: auto-generated\r\nSubject: d", "x")
	wait(bobs, 1)
	got, err := bobs.Fetch(imap.SeqSetNum(1), &imap.FetchOptions{Envelope: true, BodySection: []*imap.FetchItemBodySection{{Specifier: imap.PartSpecifierText}}}).Collect()
	must(t, err)
	e, text := got[0].Envelope, strings.TrimRight(string(got[0].BodySection[0].Bytes), "\r\n")
	if e.Subject != reply.Subject || e.From[0].Name != name || e.From[0].Addr() != a.Mail.Email || text != strings.ReplaceAll(reply.Text, "\n", "\r\n") {
		t.Errorf("%+v\n%q", e, text)
	}
	// With other words, it is still the same one.
	reply.Text = "Later"
	b.save(Content{Reply: reply})
	b.deliver(bob, "Subject: e", "x")
	wait(bobs, 1)

	// The account gets another address.
	cy, cys := who("cy")
	_, err = b.store.AddSender(t.Context(), userID, b.account, accounts.NewSender{Address: other})
	must(t, err)
	b.service.SendersChanged(userID, b.account)
	b.service.wg.Wait()
	b.sieve(func(c *managesieve.Client) error {
		script, err := c.Get(scriptName)
		if !strings.Contains(script, `", "`+other+`"]`) {
			t.Errorf("without the new address: %s", script)
		}
		return err
	})
	// Before and after the period, there is none.
	for _, period := range [][2]string{{day(1), day(2)}, {day(-2), day(-1)}} {
		reply.From, reply.Until = period[0], period[1]
		b.save(Content{Reply: reply})
		b.deliver(cy, "Subject: g", "x")
	}
	// A new period is a new reply.
	reply.From, reply.Until = day(-1), ""
	b.save(Content{Reply: reply})
	b.deliver(cy, "Subject: h", "x")
	b.deliver(bob, "Subject: i", "x")
	wait(cys, 1)
	wait(bobs, 2)
	wait(lists, 0)
	wait(programs, 0)
	reply.On = false
	b.save(Content{Reply: reply})
	if a, err := b.store.Get(t.Context(), userID, b.account); err != nil || a.Mail.AutoReply != nil {
		t.Errorf("%+v, %v", a.Mail.AutoReply, err)
	}
}

func TestScriptOfSomeoneElse(t *testing.T) {
	b := newBench(t, "Hand", "Ours")
	b.sieve(func(c *managesieve.Client) error {
		return errors.Join(c.Put(`my "own"`, "require \"fileinto\";\r\nif header :contains \"subject\" \"hand\" { fileinto \"Hand\"; }"), c.Activate(`my "own"`))
	})
	p := b.load()
	if p.Other != `my "own"` || p.Active || p.Version != "" {
		t.Fatalf("%+v", p)
	}
	content := Content{Rules: []Rule{rule(Condition{Field: Subject, Match: Contains, Text: "ours"}, Then{Folder: "Ours"})}}
	var other *OtherError
	if _, err := b.service.Save(t.Context(), userID, b.account, Change{Content: content}); !errors.As(err, &other) || other.Name != `my "own"` {
		t.Fatal(err)
	}
	b.deliver("a@x.test", "Subject: ours 1", "x")
	content.Include = `my "own"`
	p = b.save(content)
	if !p.Active || p.Include != `my "own"` || p.Other != "" {
		t.Errorf("%+v", p)
	}
	b.deliver("a@x.test", "Subject: ours 2", "x")
	b.deliver("a@x.test", "Subject: hand 2", "x")
	// Without it, it stays on the server.
	content.Include = ""
	b.save(content)
	b.deliver("a@x.test", "Subject: hand 3", "x")
	b.has("INBOX", "ours 1", "hand 3")
	b.has("Ours", "ours 2")
	b.has("Hand", "hand 2")
	// The other program takes over again.
	b.sieve(func(c *managesieve.Client) error { return c.Activate(`my "own"`) })
	if p = b.load(); p.Active || p.Other == "" || len(p.Rules) != 1 {
		t.Errorf("%+v", p)
	}
	if _, err := b.service.Save(t.Context(), userID, b.account, Change{Version: p.Version, Content: content, ReplaceOther: true}); err != nil {
		t.Fatal(err)
	}
	b.sieve(func(c *managesieve.Client) error {
		list, err := c.List()
		if len(list) != 2 {
			t.Error(list)
		}
		return err
	})
	content.Include = "gone"
	if _, err := b.service.Save(t.Context(), userID, b.account, Change{Version: b.load().Version, Content: content}); !errors.Is(err, ErrChanged) {
		t.Error(err)
	}
}

func TestSomeoneChangesOurs(t *testing.T) {
	b := newBench(t, "Work", "Work/Old")
	content := Content{Rules: []Rule{rule(Condition{Field: Subject, Match: Contains, Text: "x"}, Then{Folder: "Work/Old"})}}
	p := b.save(content)

	// Two pages, one after the other and at the same time.
	if _, err := b.service.Save(t.Context(), userID, b.account, Change{Version: "", Content: content}); !errors.Is(err, ErrChanged) {
		t.Error(err)
	}
	var all sync.WaitGroup
	errs := make([]error, 5)
	for i := range errs {
		all.Go(func() {
			c := content
			c.Reply.Subject = fmt.Sprint(i)
			_, errs[i] = b.service.Save(t.Context(), userID, b.account, Change{Version: p.Version, Content: c})
		})
	}
	all.Wait()
	won := 0
	for _, err := range errs {
		if err == nil {
			won++
		} else if !errors.Is(err, ErrChanged) {
			t.Error(err)
		}
	}
	if won != 1 {
		t.Errorf("%d have won", won)
	}

	rename := func(old, name string) error {
		return b.service.FolderRenamed(t.Context(), userID, b.account, cache.Folder{Name: old, Delimiter: "/"}, name)
	}
	must(t, rename("Work", "Büro"))
	if p = b.load(); p.Rules[0].Then.Folder != "Büro/Old" || !slices.Equal(p.Missing, []string{"Büro/Old"}) {
		t.Errorf("%+v", p)
	}
	must(t, rename("Bür", "Other"))
	if q := b.load(); q.Version != p.Version {
		t.Error("changed for another folder")
	}

	b.sieve(func(c *managesieve.Client) error {
		script, err := c.Get(scriptName)
		return errors.Join(err, c.Put(scriptName, script+"keep;\r\n"))
	})
	if p = b.load(); p.ByHand == "" || len(p.Rules) != 1 || !p.Active {
		t.Errorf("%+v", p)
	}
	if err := rename("Büro", "Work"); !errors.Is(err, ErrByHand) {
		t.Error(err)
	}
	if _, err := b.service.Save(t.Context(), userID, b.account, Change{Version: p.Version, Content: p.Content}); !errors.Is(err, ErrByHand) {
		t.Error(err)
	}
	if p, err := b.service.Save(t.Context(), userID, b.account, Change{Version: p.Version, Content: p.Content, ReplaceByHand: true}); err != nil || p.ByHand != "" {
		t.Errorf("%+v, %v", p, err)
	}
}

// A rule whose folder is gone must not keep the others from working.
func TestFolderIsGone(t *testing.T) {
	b := newBench(t, "Next")
	p := b.save(Content{Rules: []Rule{
		rule(Condition{Field: Subject, Match: Contains, Text: "x"}, Then{Folder: "Gone", Read: true, Stop: true}),
		rule(Condition{Field: Subject, Match: Contains, Text: "xy"}, Then{Folder: "Next"}),
	}})
	if !slices.Equal(p.Missing, []string{"Gone"}) {
		t.Error(p.Missing)
	}
	b.deliver("a@x.test", "Subject: x", "x")
	b.deliver("a@x.test", "Subject: xy", "x")
	b.has("INBOX", "x")
	b.has("Next", "xy")
}

func TestNoRulesHere(t *testing.T) {
	silent, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	t.Cleanup(func() { silent.Close() }) // after the parts of this test
	imapd, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	t.Cleanup(func() { imapd.Close() })
	go func() {
		for {
			c, err := imapd.Accept()
			if err != nil {
				return
			}
			io.WriteString(c, "* OK IMAP4rev1\r\n") //nolint:errcheck
			defer c.Close()
		}
	}()
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	closed.Close()
	port := func(l net.Listener) int { return l.Addr().(*net.TCPAddr).Port }
	for name, x := range map[string]struct {
		in   accounts.Settings
		want string
	}{
		"Gmail":            {accounts.Settings{Mail: &accounts.MailSettings{IMAPHost: "imap.gmail.com"}}, "rulesOfProvider"},
		"Outlook":          {accounts.Settings{Mail: &accounts.MailSettings{IMAPHost: "outlook.office365.com"}}, "rulesOfProvider"},
		"nothing there":    {accounts.Settings{Mail: &accounts.MailSettings{IMAPHost: "127.0.0.1", SievePort: port(closed)}}, "rulesUnsupported"},
		"says nothing":     {accounts.Settings{Mail: &accounts.MailSettings{IMAPHost: "127.0.0.1", SievePort: port(silent)}}, "rulesUnsupported"},
		"something else":   {accounts.Settings{Mail: &accounts.MailSettings{IMAPHost: "127.0.0.1", SievePort: port(imapd)}}, "connectionFailed"},
		"another computer": {accounts.Settings{Mail: &accounts.MailSettings{IMAPHost: "imap.example.test", SieveHost: "127.0.0.1", SievePort: port(closed)}}, "rulesUnsupported"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			x.in.Mail.Email, x.in.Mail.Username, x.in.Mail.IMAPPort, x.in.Mail.IMAPSecurity = "ann@example.test", "ann", 143, connect.None
			_, store, id := newAccounts(t, x.in, "pass")
			s := NewService(store, &folders{}, events.NewHub())
			defer s.Close()
			s.timeout = time.Second
			p, err := s.Load(t.Context(), userID, id)
			if err != nil || len(p.Problem) == 0 || p.Problem[0].Code != x.want || p.Rules == nil {
				t.Errorf("%+v, %v", p, err)
			}
			if _, err := s.Save(t.Context(), userID, id, Change{Content: p.Content}); err == nil {
				t.Error("saved")
			}
			// Nobody has to wait for a server that has no rules.
			start := time.Now()
			if err := s.FolderRenamed(t.Context(), userID, id, cache.Folder{Name: "a"}, "b"); err != nil || time.Since(start) > time.Second/2 {
				t.Error(err, time.Since(start))
			}
			_, err = store.Update(t.Context(), userID, id, func(in *accounts.Settings) error { in.ReadOnly = true; return nil }, accounts.Passwords{})
			must(t, err)
			if _, err := s.Load(t.Context(), userID, id); !errors.Is(err, accounts.ErrReadOnly) {
				t.Error(err)
			}
		})
	}
}
