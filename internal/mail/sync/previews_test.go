package mailsync

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/mail/imaptest"
	"github.com/juggle55/scrinium/internal/mail/mime"
)

// preview returns the cached one of a message, and "-" if nobody has looked for it.
func (e *env) preview(subject string) string {
	e.t.Helper()
	var text string
	e.must(e.db.QueryRow(`SELECT COALESCE((SELECT COALESCE(snippet, '-') FROM messages WHERE subject = ?), 'no message')`, subject).Scan(&text))
	return text
}

func (e *env) eventuallyPreview(subject, want string) {
	e.t.Helper()
	e.eventually("preview of "+subject, func() string { return e.preview(subject) }, want)
}

// previewed counts the messages in a folder that have one, even if it is empty.
func (e *env) previewed(mailbox string) string {
	e.t.Helper()
	var n int
	e.must(e.db.QueryRow(`SELECT COUNT(*) FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id WHERE b.name = ? AND m.snippet IS NOT NULL`, mailbox).Scan(&n))
	return fmt.Sprint(n)
}

// mail is a message with a text, on a day of a month.
func mail(subject, header, body string) string {
	return "From: Bob <bob@example.test>\r\nTo: alice@example.test\r\nSubject: " + subject + "\r\nMIME-Version: 1.0\r\n" + header + "\r\n" + body
}

func (e *env) put(mailbox, raw string, at time.Time) {
	e.t.Helper()
	_, err := e.user.Append(mailbox, literal{strings.NewReader(raw), int64(len(raw))}, &imap.AppendOptions{Time: at})
	e.must(err)
}

// startThrough starts syncing with the server in memory, over something in between.
func (e *env) startThrough(port int, readOnly bool) {
	e.t.Helper()
	e.startAt(port, username, password, readOnly)
}

func (e *env) startAt(port int, user, pass string, readOnly bool) {
	e.t.Helper()
	var err error
	e.account, err = e.store.Create(context.Background(), userID, accounts.Settings{
		Email: "alice@example.test", Username: user, Enabled: true, ReadOnly: readOnly,
		IMAPHost: "127.0.0.1", IMAPPort: port, IMAPSecurity: connect.None,
		SMTPHost: "127.0.0.1", SMTPPort: 25, SMTPSecurity: connect.None,
	}, pass)
	e.must(err)
	e.must(e.manager.Start())
	e.t.Cleanup(func() { e.manager.Close() })
}

const multipart = "Content-Type: multipart/%s; boundary=b\r\n"

// samples are messages with the previews they should get.
func samples() (list []struct{ subject, raw, want string }) {
	add := func(subject, header, body, want string) {
		list = append(list, struct{ subject, raw, want string }{subject, mail(subject, header, body), want})
	}
	of := func(kind string) string { return fmt.Sprintf(multipart, kind) }
	long := strings.Repeat("Größe ", 5000)
	first200 := strings.TrimSpace(string([]rune(long)[:mime.SnippetLength]))
	wrapped := func(s string) string {
		var out strings.Builder
		for s = base64.StdEncoding.EncodeToString([]byte(s)); len(s) > 76; s = s[76:] {
			out.WriteString(s[:76] + "\r\n")
		}
		return out.String() + s + "\r\n"
	}
	style := "<html><head><style>" + strings.Repeat("p { color: red }\r\n", 1000) + "</style></head><body>"

	add("plain", "", "Hello\r\n  there\r\n", "Hello there")
	add("latin", "Content-Type: text/plain; charset=iso-8859-1\r\nContent-Transfer-Encoding: quoted-printable\r\n", "Gr=FC=DFe\r\n", "Grüße")
	add("long", "Content-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n", wrapped(long), first200)
	add("long-html", "Content-Type: text/html; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n", wrapped("<p>"+long+"</p>"), first200)
	add("alternative", of("alternative"), "--b\r\nContent-Type: text/plain\r\n\r\nPlain\r\n--b\r\nContent-Type: text/html\r\n\r\n<p>Formatted</p>\r\n--b--\r\n", "Plain")
	add("blank-plain", of("alternative"), "--b\r\nContent-Type: text/plain\r\n\r\n \r\n\r\n--b\r\nContent-Type: text/html\r\n\r\n<p>Formatted</p>\r\n--b--\r\n", "Formatted")
	add("nested", of("mixed"), "--b\r\nContent-Type: multipart/alternative; boundary=c\r\n\r\n--c\r\nContent-Type: text/plain\r\n\r\nInside\r\n--c--\r\n"+
		"--b\r\nContent-Type: text/plain; name=a.txt\r\nContent-Disposition: attachment; filename=a.txt\r\n\r\nattached\r\n--b--\r\n", "Inside")
	add("style", "Content-Type: text/html\r\n", style+"<p>Sale</p></body></html>\r\n", "Sale")
	add("answer", "", "Ann wrote:\r\n"+strings.Repeat("> earlier\r\n", 1000)+"\r\nYes\r\n", "Yes")
	add("only-files", of("mixed"), "--b\r\nContent-Type: text/plain\r\nContent-Disposition: attachment; filename=a.txt\r\n\r\nattached\r\n--b--\r\n", "")
	add("forwarded", of("mixed"), "--b\r\nContent-Type: message/rfc822\r\n\r\nSubject: inner\r\n\r\ninside\r\n--b--\r\n", "")
	add("encrypted", "Content-Type: multipart/encrypted; protocol=\"application/pgp-encrypted\"; boundary=b\r\n",
		"--b\r\nContent-Type: application/pgp-encrypted\r\n\r\nVersion: 1\r\n--b\r\nContent-Type: application/octet-stream\r\n\r\n-----BEGIN PGP MESSAGE-----\r\n--b--\r\n", "")
	add("armored", "", "-----BEGIN PGP MESSAGE-----\r\n\r\nhQEMA\r\n-----END PGP MESSAGE-----\r\n", "")
	add("smime", "Content-Type: application/pkcs7-mime; smime-type=enveloped-data; name=smime.p7m\r\nContent-Transfer-Encoding: base64\r\n", "MIAG\r\n", "")
	add("empty", "", "", "")
	return list
}

// onEachServer runs a test with the server in memory and the real ones. put stores a
// message there like another program.
func onEachServer(t *testing.T, test func(e *env, log *commandLog, user, pass string, other *imapclient.Client, put func(mailbox, raw string))) {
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
		test(e, log, user, pass, other, func(mailbox, raw string) {
			t.Helper()
			cmd := other.Append(mailbox, int64(len(raw)), nil)
			_, err := io.WriteString(cmd, raw)
			e.must(err)
			e.must(cmd.Close())
			_, err = cmd.Wait()
			e.must(err)
		})
	}
	t.Run("in memory", func(t *testing.T) { run(t, "", username, password) })
	for _, s := range []struct{ env, addr, pass string }{
		{"SCRINIUM_TEST_GREENMAIL", "localhost:3143", "x"}, {"SCRINIUM_TEST_DOVECOT", "localhost:31143", "pass"},
	} {
		t.Run(s.env, func(t *testing.T) {
			if os.Getenv(s.env) == "" {
				t.Skip("not running")
			}
			run(t, s.addr, fmt.Sprint("previews", time.Now().UnixNano()), s.pass)
		})
	}
}

var partial = regexp.MustCompile(`^UID FETCH \S+ \(UID BODY\.PEEK\[[0-9.]*(TEXT)?\]<(\d+)\.(\d+)>\)$`)

// onlyBeginnings checks that no text was loaded completely, and nothing marked as read.
func (l *commandLog) onlyBeginnings(t *testing.T) {
	t.Helper()
	previews := 0
	for _, c := range l.Commands() {
		if !strings.Contains(c, "BODY") || strings.Contains(c, "HEADER.FIELDS") || strings.HasSuffix(c, "(UID BODYSTRUCTURE)") {
			continue
		}
		previews++
		var from, size int
		if m := partial.FindStringSubmatch(c); m == nil {
			t.Errorf("the server was asked for %s", c)
		} else if fmt.Sscan(m[2]+" "+m[3], &from, &size); from+size > 4*previewHTML {
			t.Errorf("too much: %s", c)
		}
	}
	if previews == 0 {
		t.Error("no preview was loaded")
	}
}

func TestPreviews(t *testing.T) {
	onEachServer(t, func(e *env, log *commandLog, user, pass string, other *imapclient.Client, put func(mailbox, raw string)) {
		t := e.t
		list := samples()
		half := len(list) / 2
		for _, s := range list[:half] { // one half is there before
			put("INBOX", s.raw)
		}
		e.startAt(log.Port, user, pass, true)
		for _, s := range list[:half] {
			e.eventuallyPreview(s.subject, s.want)
		}
		for _, s := range list[half:] {
			put("INBOX", s.raw)
		}
		for _, s := range list[half:] {
			e.eventuallyPreview(s.subject, s.want)
		}
		log.OnlyRead(t)
		log.onlyBeginnings(t)
		_, err := other.Select("INBOX", &imap.SelectOptions{ReadOnly: true}).Wait()
		e.must(err)
		if seen, err := searchUIDs(other, &imap.SearchCriteria{Flag: []imap.Flag{imap.FlagSeen}}); err != nil || len(seen) > 0 {
			t.Errorf("%d messages are marked as read, %v", len(seen), err)
		}

		// When they are opened, the result is the same.
		_, err = e.db.Exec(`UPDATE messages SET snippet = NULL`)
		e.must(err)
		e.manager.Close()
		for _, s := range list {
			_, err := e.db.Exec(`UPDATE messages SET snippet = NULL WHERE subject = ?`, s.subject)
			e.must(err)
			_, err = e.manager.Open(t.Context(), e.locate(s.subject))
			e.must(err)
			// It is satisfied with a blank text, where the sync looks at the next one.
			if got := e.preview(s.subject); got != s.want && s.subject != "blank-plain" {
				t.Errorf("%s, opened: %q", s.subject, got)
			}
		}
	})
}

// Only the newest messages get their preview unasked, in the order of their dates. The
// others do when a list shows them.
func TestOlderPreviewsWaitForAList(t *testing.T) {
	e := newEnv(t)
	e.must(e.user.Create("Work", nil))
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	const older = 30
	for i := range inboxPreviews + older {
		e.put("INBOX", mail(fmt.Sprint("in", i), "", "Hello\r\n"), start.Add(time.Duration(i)*time.Minute))
	}
	for i := range otherPreviews + older {
		e.put("Work", mail(fmt.Sprint("work", i), "", "Hello\r\n"), start.Add(time.Duration(i)*time.Minute))
	}
	log := recordCommands(t, e.addr.String())
	e.startThrough(log.Port, false)
	e.eventually("inbox", func() string { return e.previewed("INBOX") }, fmt.Sprint(inboxPreviews))
	e.eventually("work", func() string { return e.previewed("Work") }, fmt.Sprint(otherPreviews))
	for subject, want := range map[string]string{
		fmt.Sprint("in", older-1): "-", fmt.Sprint("in", older): "Hello", fmt.Sprint("work", older-1): "-", fmt.Sprint("work", older): "Hello",
	} {
		if got := e.preview(subject); got != want {
			t.Errorf("%s: %q, want %q", subject, got, want)
		}
	}
	// The newest ones came first.
	var first []string
	for _, c := range log.Commands() {
		if partial.MatchString(c) && len(first) < 2 {
			first = append(first, strings.Fields(c)[2])
		}
	}
	if want := []string{"181:230", "131:180"}; !slices.Equal(first, want) {
		t.Errorf("loaded %q first, want %q", first, want)
	}

	// Two rounds later, nothing more was asked for.
	rounds := func() (n int) {
		for _, c := range log.Commands() {
			if strings.HasPrefix(c, "LIST") {
				n++
			}
		}
		return n
	}
	waitFor := rounds() + 3
	e.eventually("rounds", func() string { return fmt.Sprint(rounds() >= waitFor) }, "true")
	if a, b := e.previewed("INBOX"), e.previewed("Work"); a != fmt.Sprint(inboxPreviews) || b != fmt.Sprint(otherPreviews) {
		t.Errorf("%s and %s have one without being shown", a, b)
	}

	show := func(name string, before string) string {
		t.Helper()
		p, err := e.cache.Messages(t.Context(), userID, e.mailboxID(name), false, before, 100)
		e.must(err)
		e.manager.ShowPreviews(p.Messages)
		return p.NextCursor
	}
	show("Work", "")
	e.eventually("work, shown", func() string { return e.previewed("Work") }, fmt.Sprint(otherPreviews+older))
	show("INBOX", show("INBOX", show("INBOX", "")))
	e.eventually("inbox, shown", func() string { return e.previewed("INBOX") }, fmt.Sprint(inboxPreviews+older))
}

// Browsers load the list again, and nothing else, because of an event of its own.
func TestPreviewsAreAnnounced(t *testing.T) {
	e := newEnv(t)
	updates, cancel := e.hub.Subscribe(userID)
	defer cancel()
	e.deliver("INBOX", "one", "")
	e.start(password)
	e.eventuallyPreview("one", "Hello")
	for {
		select {
		case event := <-updates:
			if event.Type != events.TypePreviewsLoaded {
				continue
			}
			if want := (events.MailboxChanged{AccountID: e.account.ID, MailboxID: e.mailboxID("INBOX")}); event.Data != want {
				t.Errorf("event = %+v, want %+v", event.Data, want)
			}
			return
		case <-time.After(10 * time.Second):
			t.Fatal("no event")
		}
	}
}

// brokenServer stands in front of a mail server and spoils what it is asked for.
type brokenServer struct {
	port int
	// spoil decides what happens to a command: "" passes it on, "hang up" and "silence"
	// do what they say, and everything else is the answer.
	spoil atomic.Pointer[func(command string) string]

	received, previews atomic.Int64 // bytes from the server: all, and those for previews
}

func newBrokenServer(t *testing.T, server string) *brokenServer {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	b := &brokenServer{port: l.Addr().(*net.TCPAddr).Port}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			client, err := l.Accept()
			if err != nil {
				return
			}
			go b.pass(client, server)
		}
	}()
	return b
}

func (b *brokenServer) pass(client net.Conn, server string) {
	defer client.Close()
	to, err := net.Dial("tcp", server)
	if err != nil {
		return
	}
	defer to.Close()
	var forPreviews atomic.Bool // the command that is answered
	go func() {
		defer client.Close()
		chunk := make([]byte, 32<<10)
		for {
			n, err := to.Read(chunk)
			b.received.Add(int64(n))
			if forPreviews.Load() {
				b.previews.Add(int64(n))
			}
			if _, writeErr := client.Write(chunk[:n]); err != nil || writeErr != nil {
				return
			}
		}
	}()
	var buf []byte
	chunk := make([]byte, 32<<10)
	for {
		n, err := client.Read(chunk)
		if err != nil {
			return
		}
		buf = append(buf, chunk[:n]...)
		for {
			end := bytes.IndexByte(buf, '\n') + 1
			if end == 0 {
				break
			}
			line := buf[:end]
			buf = buf[end:]
			forPreviews.Store(partial.Match(bytes.TrimSpace(bytes.TrimLeft(line, "T0123456789"))) || bytes.Contains(line, []byte("(UID BODYSTRUCTURE)")))
			if f := b.spoil.Load(); f != nil {
				if m := imaptest.Tagged.FindSubmatch(line); m != nil {
					switch what := (*f)(string(m[1])); what {
					case "":
					case "hang up":
						return
					case "silence":
						continue
					default:
						tag, _, _ := strings.Cut(string(line), " ")
						fmt.Fprintf(client, "%s %s\r\n", tag, what)
						continue
					}
				}
			}
			if _, err := to.Write(line); err != nil {
				return
			}
		}
	}
}

// names reports whether a command asks for the text of a message, by its UID.
func names(command string, uid uint32) bool {
	m := partial.FindStringSubmatch(command)
	if m == nil {
		return false
	}
	for r := range strings.SplitSeq(strings.Fields(command)[2], ",") {
		var from, to uint32
		if n, _ := fmt.Sscanf(r, "%d:%d", &from, &to); n == 1 {
			to = from
		}
		if from <= uid && uid <= to {
			return true
		}
	}
	return false
}

// One message whose text cannot be loaded costs neither the others their previews nor the
// sync its connection to the inbox, and is given up after the second time.
func TestFailedPreviews(t *testing.T) {
	for _, how := range []string{"NO not now", "BAD what?", "hang up", "silence"} {
		t.Run(how, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			broken := newBrokenServer(t, e.addr.String())
			var asked atomic.Int32
			spoil := func(command string) string {
				if names(command, 2) {
					asked.Add(1)
					return how
				}
				return ""
			}
			broken.spoil.Store(&spoil)
			if how == "silence" {
				e.manager.opts.PreviewTimeout = 200 * time.Millisecond
			}
			for _, s := range []string{"one", "two", "three"} {
				e.deliver("INBOX", s, "")
			}
			states, cancel := e.hub.Subscribe(userID)
			defer cancel()
			e.startThrough(broken.port, false)
			e.eventuallyPreview("one", "Hello")
			e.eventuallyPreview("three", "Hello")
			e.eventuallyPreview("two", "")
			e.deliver("INBOX", "four", "")
			e.eventuallyPreview("four", "Hello")
			if n := asked.Load(); n != 2 {
				t.Errorf("asked %d times", n)
			}
			for len(states) > 0 {
				if s, ok := (<-states).Data.(Status); ok && s.LastError != nil {
					t.Errorf("reported as an error: %+v", s)
				}
			}

			// Lists do not ask again, but opening the message fills the line.
			p, err := e.cache.Messages(t.Context(), userID, e.mailboxID("INBOX"), false, "", 100)
			e.must(err)
			for _, m := range p.Messages {
				if m.NeedsPreview() {
					t.Errorf("%s still needs one", m.Subject)
				}
			}
			_, err = e.manager.Open(t.Context(), e.locate("two"))
			e.must(err)
			if got := e.preview("two"); got != "Hello" {
				t.Errorf("after opening: %q", got)
			}
		})
	}
}

// A server that never answers such requests is not asked over and over again, and the
// rest of the sync does not notice.
func TestServerWithoutPreviews(t *testing.T) {
	e := newEnv(t)
	broken := newBrokenServer(t, e.addr.String())
	var asked atomic.Int32
	spoil := func(command string) string {
		if partial.MatchString(command) {
			asked.Add(1)
			return "hang up"
		}
		return ""
	}
	broken.spoil.Store(&spoil)
	e.must(e.user.Create("Work", nil))
	const n = 5
	for i := range n {
		e.deliver("INBOX", fmt.Sprint("m", i), "")
	}
	e.startThrough(broken.port, false)
	e.eventually("given up", func() string { return e.previewed("INBOX") }, fmt.Sprint(n))
	if got := asked.Load(); got != 1+n { // once together, then each of them
		t.Errorf("asked %d times", got)
	}
	e.deliver("INBOX", "new", "")
	e.deliver("Work", "elsewhere", "")
	e.eventually("new mail", func() string { return strings.Fields(e.list("INBOX"))[0] }, "new*")
	e.eventuallyList("Work", "elsewhere*")
}

// While previews are loaded, everything else goes on: new mail, flags and opening.
func TestPreviewsDoNotHoldUpOthers(t *testing.T) {
	e := newEnv(t)
	broken := newBrokenServer(t, e.addr.String())
	release, started := make(chan struct{}), make(chan struct{}, 100)
	spoil := func(command string) string {
		if partial.MatchString(command) {
			started <- struct{}{}
			<-release
		}
		return ""
	}
	broken.spoil.Store(&spoil)
	e.deliver("INBOX", "one", "")
	e.startThrough(broken.port, false)
	<-started

	e.deliver("INBOX", "two", "")
	e.eventuallyList("INBOX", "two* one*")
	c := e.client("INBOX")
	e.must(c.Store(imap.UIDSetNum(1), &imap.StoreFlags{Op: imap.StoreFlagsAdd, Flags: []imap.Flag{imap.FlagSeen}}, nil).Close())
	e.eventuallyList("INBOX", "two* one")
	_, err := e.manager.Open(t.Context(), e.locate("two"))
	e.must(err)
	if one, two := e.preview("one"), e.preview("two"); one != "-" || two != "Hello" {
		t.Errorf("previews %q and %q", one, two)
	}
	close(release)
	e.eventuallyPreview("one", "Hello")
}

// During a long first sync, what someone looks at does not wait for the end.
func TestShownPreviewsInterruptTheFirstSync(t *testing.T) {
	e := newEnv(t)
	e.manager.opts.Poll = time.Hour
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	const n = 4 * batchSize
	for i := range n {
		e.put("INBOX", mail(fmt.Sprint("m", i), "", "Hello\r\n"), start.Add(time.Duration(i)*time.Minute))
	}
	broken := newBrokenServer(t, e.addr.String())
	paused, goOn := make(chan struct{}), make(chan struct{})
	envelopes := 0
	spoil := func(command string) string {
		if strings.Contains(command, "ENVELOPE") {
			if envelopes++; envelopes == 3 { // the newest ones, the first older ones, and now the next
				close(paused)
				<-goOn
			}
		}
		return ""
	}
	broken.spoil.Store(&spoil)
	e.startThrough(broken.port, false)
	<-paused
	// This one was loaded with the first older messages.
	shown := fmt.Sprint("m", n-batchSize-1)
	if got := e.preview(shown); got != "-" {
		t.Fatalf("%s has the preview %q already", shown, got)
	}
	p, err := e.cache.Messages(t.Context(), userID, e.mailboxID("INBOX"), false, "", 2*batchSize)
	e.must(err)
	e.manager.ShowPreviews(p.Messages)
	atThatTime := make(chan string, 1)
	second := func(command string) string {
		if strings.Contains(command, "ENVELOPE") {
			select {
			case atThatTime <- e.preview(shown):
			default:
			}
		}
		return ""
	}
	broken.spoil.Store(&second)
	close(goOn)
	if got := <-atThatTime; got != "Hello" {
		t.Errorf("older messages came before the preview of what is shown: %q", got)
	}
	e.eventuallyState(Idle)
	if got := len(strings.Fields(e.list("INBOX"))); got != n {
		t.Errorf("%d messages, want %d", got, n)
	}
}

// What a message says is never logged, neither if all goes well nor if it does not.
func TestPreviewsAreNotLogged(t *testing.T) {
	var out bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(before)
	e := newEnv(t)
	broken := newBrokenServer(t, e.addr.String())
	spoil := func(command string) string {
		if names(command, 2) {
			return "NO cannot read very-private"
		}
		return ""
	}
	broken.spoil.Store(&spoil)
	for _, s := range []string{"one", "two"} {
		e.put("INBOX", mail(s, "", "very-private\r\n"), time.Now())
	}
	e.startThrough(broken.port, false)
	e.eventuallyPreview("one", "very-private")
	e.eventuallyPreview("two", "")
	e.manager.Close()
	if text := out.String(); strings.Contains(text, "very-private") || !strings.Contains(text, "cannot load previews") {
		t.Errorf("log:\n%s", text)
	}
}

// Some servers hang up on the connection for previews while nothing happens.
func TestPreviewsAfterSilence(t *testing.T) {
	e := newEnv(t)
	e.manager.opts.Poll = time.Hour
	e.start(password)
	e.eventuallyState(Idle)
	e.connMu.Lock()
	e.conns[1].Close() // the first one watches the inbox
	e.connMu.Unlock()
	e.deliver("INBOX", "later", "")
	e.eventuallyPreview("later", "Hello")
}

func TestPreviewQueue(t *testing.T) {
	q := previewQueue{wake: make(chan struct{}, 1)}
	q.add(&q.arrived, []int64{3, 2, 1})
	q.add(&q.shown, []int64{8, 7})
	q.add(&q.arrived, []int64{4, 2})
	if got := q.take(4); !slices.Equal(got, []int64{8, 7, 4, 2}) {
		t.Errorf("first %v", got)
	}
	if got := q.take(4); !slices.Equal(got, []int64{3, 1}) || !q.empty() {
		t.Errorf("then %v", got)
	}
	many := make([]int64, 2*maxWanted)
	for i := range many {
		many[i] = int64(i)
	}
	q.add(&q.shown, many)
	if len(q.shown) != maxWanted || q.shown[0] != 0 {
		t.Errorf("%d are waiting", len(q.shown))
	}
}

// TestMeasurePreviews says what the previews of 1000 new messages cost. It needs
// SCRINIUM_MEASURE=1, and -v to show the numbers.
func TestMeasurePreviews(t *testing.T) {
	if os.Getenv("SCRINIUM_MEASURE") == "" {
		t.Skip("only on request")
	}
	const n = 1000
	text := strings.Repeat("The quick brown fox jumps over the lazy dog. ", 45) // 2 KB
	html := "<html><head><style>" + strings.Repeat("td { padding: 0 }\r\n", 600) + "</style></head><body>" + strings.Repeat("<p>"+text+"</p>\r\n", 15) + "</body></html>"
	file := strings.Repeat(strings.Repeat("A", 76)+"\r\n", 2500)
	of := func(i int) string {
		subject := fmt.Sprint("m", i)
		switch {
		case i%10 < 4:
			return mail(subject, "Content-Type: text/plain; charset=utf-8\r\n", text)
		case i%10 < 7:
			return mail(subject, fmt.Sprintf(multipart, "alternative"), "--b\r\nContent-Type: text/plain\r\n\r\n"+text+"\r\n--b\r\nContent-Type: text/html\r\n\r\n"+html+"\r\n--b--\r\n")
		case i%10 < 9:
			return mail(subject, "Content-Type: text/html; charset=utf-8\r\n", html)
		}
		return mail(subject, fmt.Sprintf(multipart, "mixed"), "--b\r\nContent-Type: text/plain\r\n\r\n"+text+"\r\n--b\r\nContent-Type: application/pdf; name=a.pdf\r\nContent-Transfer-Encoding: base64\r\n\r\n"+file+"\r\n--b--\r\n")
	}
	onEachServer(t, func(e *env, log *commandLog, user, pass string, _ *imapclient.Client, put func(mailbox, raw string)) {
		t := e.t
		e.manager.opts.Poll = time.Hour
		broken := newBrokenServer(t, fmt.Sprint("127.0.0.1:", log.Port))
		put("INBOX", mail("first", "", "x\r\n"))
		e.startAt(broken.port, user, pass, false)
		e.eventuallyPreview("first", "x")
		e.manager.Close()
		size := 0
		for i := range n {
			raw := of(i)
			size += len(raw)
			put("INBOX", raw)
		}
		t.Logf("%.1f MB of messages", float64(size)/1e6)
		for _, delay := range []time.Duration{0, 50 * time.Millisecond} {
			_, err := e.db.Exec(`DELETE FROM messages WHERE subject <> 'first'`)
			e.must(err)
			_, err = e.db.Exec(`UPDATE mailboxes SET uidnext = (SELECT MAX(uid) + 1 FROM messages), highestmodseq = NULL WHERE name = 'INBOX'`)
			e.must(err)
			spoil := func(string) string { time.Sleep(delay); return "" }
			broken.spoil.Store(&spoil)
			before := len(log.Commands())
			broken.received.Store(0)
			broken.previews.Store(0)
			e.manager = NewManager(e.store, e.cache, e.hub, Options{Poll: time.Hour})
			start := time.Now()
			e.must(e.manager.Start())
			var listed, first time.Duration
			for {
				var all, done int
				e.must(e.db.QueryRow(`SELECT COUNT(*), COUNT(snippet) FROM messages`).Scan(&all, &done))
				if listed == 0 && all > n {
					listed = time.Since(start)
				}
				if first == 0 && done > 1 {
					first = time.Since(start)
				}
				if done > n {
					break
				}
				if time.Since(start) > 2*time.Minute {
					t.Fatal("takes too long")
				}
				time.Sleep(5 * time.Millisecond)
			}
			took := time.Since(start)
			e.manager.Close()
			var empty int
			e.must(e.db.QueryRow(`SELECT COUNT(*) FROM messages WHERE snippet = ''`).Scan(&empty))
			if empty > 0 {
				t.Errorf("%d are empty", empty)
			}
			previews := 0
			for _, c := range log.Commands()[before:] {
				if partial.MatchString(c) || strings.Contains(c, "(UID BODYSTRUCTURE)") {
					previews++
				}
			}
			t.Logf("each command takes %v more: listed after %v, first previews after %v, all after %v; %d commands for them; received %.2f MB, of which %.2f MB for them",
				delay, listed.Round(time.Millisecond), first.Round(time.Millisecond), took.Round(time.Millisecond),
				previews, float64(broken.received.Load())/1e6, float64(broken.previews.Load())/1e6)
		}
		log.onlyBeginnings(t)
	})
}
