package send

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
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
	"github.com/juggle55/scrinium/internal/mail/imaptest"
	"github.com/juggle55/scrinium/internal/mail/mime"
	"github.com/juggle55/scrinium/internal/mail/pgp"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
	"github.com/juggle55/scrinium/internal/secrets"
)

// box is an IMAP server with the drafts of one user. Copying only happens when
// the test calls run.
type box struct {
	*env
	manager *mailsync.Manager
	addr    string
	user    string
	pass    string
	folder  string // where drafts are

	// breaks closes the connection once, at a step of the server.
	breaks atomic.Pointer[string]
	// rename changes Message-IDs, as some servers do, and redate the date.
	rename, redate atomic.Bool
	uidPlus        bool
	// selecting runs before the server opens a folder.
	selecting atomic.Pointer[func(mailbox string)]
}

// hooked is a session that breaks when the test wants it to.
type hooked struct {
	imapserver.Session
	box  *box
	conn *imapserver.Conn
}

func (h hooked) at(step string) bool {
	if want := h.box.breaks.Load(); want != nil && *want == step {
		h.box.breaks.Store(nil)
		h.conn.NetConn().Close()
		return true
	}
	return false
}

var errBroken = errors.New("broken")

func (h hooked) Select(mailbox string, options *imap.SelectOptions) (*imap.SelectData, error) {
	if f := h.box.selecting.Load(); f != nil {
		(*f)(mailbox)
	}
	return h.Session.Select(mailbox, options)
}

func (h hooked) Append(mailbox string, r imap.LiteralReader, options *imap.AppendOptions) (*imap.AppendData, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	if want := h.box.breaks.Load(); want != nil && *want == "refuse" {
		h.box.breaks.Store(nil)
		return nil, &imap.Error{Type: imap.StatusResponseTypeNo, Text: "Quota exceeded"}
	}
	if h.at("before append") {
		return nil, errBroken
	}
	if h.box.rename.Load() {
		raw = bytes.Replace(raw, []byte("Message-Id: <"), []byte("Message-Id: <new-"), 1)
	}
	if h.box.redate.Load() {
		raw = bytes.Replace(raw, []byte("\nDate: "), []byte("\nDate: Tue, 1 Dec 2026 10:00:00 +0000\r\nX-Old: "), 1)
	}
	data, err := h.Session.Append(mailbox, literal{bytes.NewReader(raw), int64(len(raw))}, options)
	if h.at("after append") {
		return nil, errBroken
	}
	if !h.box.uidPlus { // the library would name it anyway
		data = nil
	}
	return data, err
}

func (h hooked) Store(w *imapserver.FetchWriter, set imap.NumSet, flags *imap.StoreFlags, o *imap.StoreOptions) error {
	if h.at("before mark") {
		return errBroken
	}
	return h.Session.Store(w, set, flags, o)
}

func (h hooked) Expunge(w *imapserver.ExpungeWriter, uids *imap.UIDSet) error {
	if h.at("before expunge") {
		return errBroken
	}
	err := h.Session.Expunge(w, uids)
	if h.at("after expunge") {
		return errBroken
	}
	return err
}

func (h hooked) Move(w *imapserver.MoveWriter, set imap.NumSet, dest string) error {
	return h.Session.(imapserver.SessionMove).Move(w, set, dest)
}

type literal struct {
	io.Reader
	size int64
}

func (l literal) Size() int64 { return l.size }

// newBox starts a server in memory.
func newBox(t *testing.T, caps ...imap.Cap) *box {
	t.Helper()
	b := &box{user: "alice", pass: password, folder: "Drafts", uidPlus: slices.Contains(caps, imap.CapUIDPlus)}
	user := imapmemserver.NewUser(b.user, b.pass)
	if err := user.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}
	mem := imapmemserver.New()
	mem.AddUser(user)
	set := imap.CapSet{imap.CapIMAP4rev1: {}, imap.CapIdle: {}}
	for _, c := range caps {
		set[c] = struct{}{}
	}
	srv := imapserver.New(&imapserver.Options{
		NewSession: func(c *imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return hooked{mem.NewSession(), b, c}, nil, nil
		},
		Caps: set, InsecureAuth: true, Logger: log.New(io.Discard, "", 0),
	})
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(gmailLike{l, slices.Contains(caps, "X-GM-EXT-1")}) //nolint:errcheck
	t.Cleanup(func() { srv.Close() })
	b.addr = l.Addr().String()
	b.connect(t)
	return b
}

// gmailLike makes the server say that it is Gmail, which the library does not.
type gmailLike struct {
	net.Listener
	on bool
}

func (g gmailLike) Accept() (net.Conn, error) {
	c, err := g.Listener.Accept()
	if err == nil && g.on {
		c = gmailConn{c}
	}
	return c, err
}

type gmailConn struct{ net.Conn }

func (c gmailConn) Write(b []byte) (int, error) {
	_, err := c.Conn.Write(bytes.ReplaceAll(b, []byte("CAPABILITY IMAP4rev1"), []byte("CAPABILITY IMAP4rev1 X-GM-EXT-1")))
	return len(b), err
}

// connect sets up Scrinium for the server.
func (b *box) connect(t *testing.T) {
	t.Helper()
	e := &env{t: t, hub: events.NewHub()}
	b.env = e
	var err error
	e.db, err = db.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	e.must(err)
	t.Cleanup(func() { e.db.Close() })
	_, err = e.db.Exec(`INSERT INTO users (id, name, password_hash) VALUES (1, 'alice', 'x'), (2, 'bob', 'x')`)
	e.must(err)
	key, err := secrets.New(make([]byte, 32))
	e.must(err)
	e.store, e.keys = accounts.NewStore(e.db, key), pgp.New(e.db, key)
	host, port, err := net.SplitHostPort(b.addr)
	e.must(err)
	var n int
	fmt.Sscan(port, &n) //nolint:errcheck
	a, err := e.store.Create(context.Background(), userID, accounts.Settings{Enabled: true, Mail: &accounts.MailSettings{Email: "alice@example.test", Username: b.user, SaveSent: true, SaveDrafts: true, IMAPHost: host, IMAPPort: n, IMAPSecurity: connect.None, SMTPHost: "127.0.0.1", SMTPPort: 1, SMTPSecurity: connect.None}}, accounts.MailPassword(b.pass))
	e.must(err)
	e.account, e.sender = a.ID, a.Senders()[0].ID
	b.manager = mailsync.NewManager(e.store, cache.NewStore(e.db), e.hub, mailsync.Options{Poll: 50 * time.Millisecond, MinBackoff: 10 * time.Millisecond})
	e.must(b.manager.Start())
	t.Cleanup(b.manager.Close)
	e.service = NewService(e.db, e.store, b.manager, e.keys, e.hub, Options{MaxUpload: 10_000, MinBackoff: time.Millisecond, CopyDelay: time.Nanosecond})
}

// run does what is due now, one after the other, and compares all drafts.
func (b *box) run() (err error) {
	b.t.Helper()
	s := b.service
	s.copies.mu.Lock()
	s.copies.look[b.account] = true
	clear(s.copies.paused)
	s.copies.mu.Unlock()
	type job struct {
		account int64
		drafts  []int64
	}
	var jobs []job
	_, dispatchErr := s.dispatchCopies(context.Background(), func(account int64, drafts []int64) { jobs = append(jobs, job{account, drafts}) })
	b.must(dispatchErr)
	for _, j := range jobs {
		one := s.syncCopies(context.Background(), j.account, j.drafts)
		s.finishCopies(context.Background(), j.account, one)
		err = errors.Join(err, one)
	}
	return err
}

func (b *box) mustRun() { b.t.Helper(); b.must(b.run()) }

// other logs in like another mail program.
func (b *box) other() *imapclient.Client {
	b.t.Helper()
	c, err := imapclient.DialInsecure(b.addr, nil)
	b.must(err)
	b.must(c.Login(b.user, b.pass).Wait())
	return c
}

type stored struct {
	uid imap.UID
	*mime.Message
	raw   string
	flags []imap.Flag
}

// onServer returns the drafts there that are not marked as deleted, oldest first.
func (b *box) onServer() (list []stored) {
	b.t.Helper()
	c := b.other()
	defer c.Close()
	sel, err := c.Select(b.folder, nil).Wait()
	if err != nil {
		return nil // no such folder
	}
	if sel.NumMessages == 0 {
		return nil
	}
	body := &imap.FetchItemBodySection{Peek: true}
	all, err := c.Fetch(imap.SeqSet{{Start: 1, Stop: 0}}, &imap.FetchOptions{UID: true, Flags: true, BodySection: []*imap.FetchItemBodySection{body}}).Collect()
	b.must(err)
	for _, m := range all {
		if !slices.Contains(m.Flags, imap.FlagDeleted) {
			raw := m.FindBodySection(body)
			list = append(list, stored{m.UID, mime.Parse(raw), string(raw), m.Flags})
		}
	}
	return list
}

func (b *box) subjects() string {
	b.t.Helper()
	var out []string
	for _, m := range b.onServer() {
		out = append(out, m.Subject)
	}
	return strings.Join(out, ", ")
}

func (b *box) expect(want string) {
	b.t.Helper()
	if got := b.subjects(); got != want {
		b.t.Errorf("on the server: %q, want %q", got, want)
	}
}

// put stores a message like another program.
func (b *box) put(raw string) {
	b.t.Helper()
	c := b.other()
	defer c.Close()
	c.Create(b.folder, nil).Wait() //nolint:errcheck // usually it is there
	raw = strings.ReplaceAll(strings.ReplaceAll(raw, "\r\n", "\n"), "\n", "\r\n")
	cmd := c.Append(b.folder, int64(len(raw)), &imap.AppendOptions{Flags: []imap.Flag{imap.FlagDraft}})
	_, err := cmd.Write([]byte(raw))
	b.must(err)
	b.must(cmd.Close())
	_, err = cmd.Wait()
	b.must(err)
}

func (b *box) mark(uid imap.UID, expunge bool) {
	b.t.Helper()
	c := b.other()
	defer c.Close()
	_, err := c.Select(b.folder, nil).Wait()
	b.must(err)
	b.must(c.Store(imap.UIDSetNum(uid), &imap.StoreFlags{Op: imap.StoreFlagsAdd, Silent: true, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close())
	if expunge {
		b.must(c.Expunge().Close())
	}
}

// synced waits until the cache has the same drafts as the server, and knows that
// these are all: messages are there a moment before the sync is over.
func (b *box) synced() {
	b.t.Helper()
	b.manager.Poke(b.account)
	var got, want string
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		want = fmt.Sprint(b.uids(), " before ", b.uidNext())
		var list sql.NullString
		var next uint32
		b.must(b.db.QueryRow(`SELECT (SELECT group_concat(uid, ' ') FROM (SELECT uid FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id
			WHERE b.role = 'drafts' AND flags NOT LIKE '%\Deleted%' ORDER BY uid)),
			(SELECT COALESCE(MAX(uidnext), 0) FROM mailboxes WHERE role = 'drafts')`).Scan(&list, &next))
		if got = fmt.Sprint("["+list.String+"]", " before ", next); got == want {
			return
		}
	}
	b.t.Fatalf("cached drafts %s, want %s", got, want)
}

// uidNext is 0 if there is no folder.
func (b *box) uidNext() uint32 {
	b.t.Helper()
	c := b.other()
	defer c.Close()
	status, err := c.Status(b.folder, &imap.StatusOptions{UIDNext: true}).Wait()
	if err != nil {
		return 0
	}
	return uint32(status.UIDNext)
}

func (b *box) uids() (out []imap.UID) {
	for _, m := range b.onServer() {
		out = append(out, m.uid)
	}
	return out
}

func (b *box) write(subject string) int64 {
	b.t.Helper()
	d, err := b.service.CreateDraft(context.Background(), userID, b.sender, mime.Outgoing{})
	b.must(err)
	b.change(d.ID, subject)
	return d.ID
}

func (b *box) change(id int64, subject string) {
	b.t.Helper()
	b.must(b.service.UpdateDraft(context.Background(), userID, id, Content{SenderID: b.sender, To: "bob@x.test", Subject: subject, Text: "Hello"}))
}

func (b *box) list() (out []string) {
	b.t.Helper()
	all, err := b.service.Drafts(context.Background(), userID)
	b.must(err)
	for _, d := range all {
		line := d.Subject
		if d.ID == 0 {
			line += " elsewhere"
		}
		if d.Notice != "" {
			line += " " + string(d.Notice)
		}
		out = append(out, line)
	}
	slices.Sort(out)
	return out
}

func (b *box) expectList(want ...string) {
	b.t.Helper()
	slices.Sort(want)
	if got := b.list(); !slices.Equal(got, want) {
		b.t.Errorf("drafts = %q, want %q", got, want)
	}
}

// foreignVersion is what another program makes of a draft.
func foreignVersion(id, subject string) string {
	return "Message-ID: <" + id + ">\nFrom: Alice <alice@example.test>\nTo: Carol <carol@x.test>\nSubject: " + subject +
		"\nDate: Tue, 1 Dec 2026 10:00:00 +0000\n\nFrom elsewhere\n"
}

// eachServer runs a test with the ways to delete, and on the real servers.
func eachServer(t *testing.T, test func(t *testing.T, b *box)) {
	t.Run("uidplus", func(t *testing.T) { test(t, newBox(t, imap.CapUIDPlus)) })
	t.Run("without uidplus", func(t *testing.T) { test(t, newBox(t)) })
	imaptest.EachServer(t, "drafts", func(t *testing.T, s imaptest.Server) {
		b := &box{addr: s.Addr, user: s.User, pass: s.Password, folder: "Drafts"}
		b.connect(t)
		test(t, b)
	})
}

func TestCopyIsMadeReplacedAndDeleted(t *testing.T) {
	eachServer(t, func(t *testing.T, b *box) {
		ctx := context.Background()
		id := b.write("one")
		b.must(b.service.UpdateDraft(ctx, userID, id, Content{SenderID: b.sender, To: "bob@x.test", Cc: "car", Bcc: "secret@x.test", Subject: "one", Text: "Hello"}))
		_, err := b.service.AddUpload(ctx, userID, id, mime.Attachment{Name: "a.txt", Type: "text/plain", Data: []byte("file")})
		b.must(err)
		b.mustRun()
		list := b.onServer()
		if len(list) != 1 {
			t.Fatalf("%d copies", len(list))
		}
		m := list[0]
		if !slices.Contains(m.flags, imap.FlagDraft) || !slices.Contains(m.flags, imap.FlagSeen) {
			t.Errorf("flags = %v", m.flags)
		}
		u, err := mime.ReadDraft([]byte(m.raw))
		b.must(err)
		if u.Typed != (mime.Recipients{To: "bob@x.test", Cc: "car", Bcc: "secret@x.test"}) || u.Text != "Hello" || len(u.Attachments) != 1 || string(u.Attachments[0].Data) != "file" {
			t.Errorf("copy = %+v", u)
		}
		first := m.MessageID

		b.mustRun() // nothing to do
		if again := b.onServer(); len(again) != 1 || again[0].uid != m.uid {
			t.Error("stored again without a change")
		}
		b.change(id, "two")
		b.mustRun()
		list = b.onServer()
		if len(list) != 1 || list[0].Subject != "two" || list[0].MessageID != first {
			t.Fatalf("after a change: %q %q, want the id %q", b.subjects(), list[0].MessageID, first)
		}
		b.synced()
		b.expectList("two")

		b.must(b.service.DeleteDraft(ctx, userID, id))
		b.mustRun()
		b.expect("")
		b.expectList()
		var left int
		b.must(b.db.QueryRow(`SELECT COUNT(*) FROM draft_copies`).Scan(&left))
		if left != 0 {
			t.Errorf("%d copies are remembered", left)
		}
	})
}

func TestNothingButASignatureIsNotCopied(t *testing.T) {
	b := newBox(t, imap.CapUIDPlus)
	d, err := b.service.CreateDraft(context.Background(), userID, b.sender, mime.Outgoing{Text: ""})
	b.must(err)
	b.must(b.service.UpdateDraft(context.Background(), userID, d.ID, d.Content))
	b.mustRun()
	b.expect("")
	b.change(d.ID, "x")
	b.mustRun()
	b.expect("x")
	b.must(b.service.UpdateDraft(context.Background(), userID, d.ID, Content{SenderID: b.sender})) // emptied
	b.mustRun()
	b.expect("")
}

func TestCopyWaitsAMoment(t *testing.T) {
	b := newBox(t, imap.CapUIDPlus)
	b.service.opts.CopyDelay = time.Hour
	id := b.write("x")
	b.mustRun()
	b.expect("")
	b.must(b.service.CloseDraft(context.Background(), userID, id))
	b.mustRun()
	b.expect("x")
}

// Whatever breaks, there are one or two versions, and one in the end.
func TestCopyBreaksAtEveryStep(t *testing.T) {
	for _, step := range []string{"before append", "after append", "before mark", "before expunge", "after expunge"} {
		for name, caps := range map[string][]imap.Cap{"uidplus": {imap.CapUIDPlus}, "without uidplus": nil} {
			t.Run(step+" "+name, func(t *testing.T) {
				b := newBox(t, caps...)
				id := b.write("one")
				b.mustRun()
				b.change(id, "two")
				b.breaks.Store(&step)
				if err := b.run(); err == nil {
					t.Fatal("nothing broke")
				}
				if n := len(b.onServer()); n < 1 || n > 2 {
					t.Errorf("%d versions after the break: %q", n, b.subjects())
				}
				b.change(id, "three")
				b.mustRun()
				b.expect("three")
				b.synced()
				b.expectList("three")
			})
		}
	}
}

func TestInterruptedCopyIsFoundAgain(t *testing.T) {
	b := newBox(t, imap.CapUIDPlus)
	step := "after append"
	b.breaks.Store(&step)
	id := b.write("one")
	if b.run() == nil {
		t.Fatal("nothing broke")
	}
	uid := b.onServer()[0].uid
	b.must(b.service.DeleteDraft(context.Background(), userID, id)) // before the next try
	b.mustRun()
	if left := b.onServer(); len(left) != 0 {
		t.Errorf("the copy %d of a discarded draft stays", uid)
	}
}

func TestRefusedCopy(t *testing.T) {
	b := newBox(t, imap.CapUIDPlus)
	id := b.write("one")
	step := "refuse"
	b.breaks.Store(&step)
	b.mustRun()
	b.expect("")
	b.expectList("one copyRefused")
	b.mustRun() // not again, until it changes
	b.expect("")
	b.change(id, "two")
	b.mustRun()
	b.expect("two")
	b.expectList("two")
}

func TestOthersAreMarkedAsDeleted(t *testing.T) {
	b := newBox(t) // no UIDPLUS
	b.put(foreignVersion("theirs@x", "theirs"))
	b.mark(b.onServer()[0].uid, false)
	id := b.write("one")
	b.mustRun()
	b.change(id, "two")
	b.mustRun()
	b.expect("two") // the old one is only marked
	c := b.other()
	defer c.Close()
	sel, err := c.Select(b.folder, nil).Wait()
	b.must(err)
	if sel.NumMessages != 3 {
		t.Fatalf("%d messages, want theirs and two versions", sel.NumMessages)
	}
	// They change their mind, so ours can go.
	b.must(c.Store(imap.UIDSetNum(1), &imap.StoreFlags{Op: imap.StoreFlagsDel, Silent: true, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close())
	b.change(id, "three")
	b.mustRun()
	b.expect("theirs, three")
}

func TestChangedElsewhere(t *testing.T) {
	eachServer(t, func(t *testing.T, b *box) {
		ctx := context.Background()
		id := b.write("ours")
		b.mustRun()
		ours := b.onServer()[0]
		b.put(foreignVersion(ours.MessageID, "theirs"))
		b.mark(ours.uid, true)
		b.synced()
		b.mustRun()
		b.expect("theirs")
		b.expectList("theirs changedElsewhere")
		d, err := b.service.Draft(ctx, userID, id) // a link from before
		b.must(err)
		if d.ID == id || d.Subject != "theirs" || d.To != "Carol <carol@x.test>" || d.Text != "From elsewhere" || d.SenderID != b.sender {
			t.Errorf("draft = %+v", d)
		}

		// A window that still has the old one open goes on writing.
		b.change(id, "ours again")
		b.mustRun()
		b.expect("theirs, ours again")
		b.synced()
		b.expectList("ours again changedTwice", "theirs changedTwice")
		b.must(b.service.CloseDraft(ctx, userID, id))
		b.expectList("ours again", "theirs changedTwice")
	})
}

func TestChangedInBothPlaces(t *testing.T) {
	eachServer(t, func(t *testing.T, b *box) {
		id := b.write("ours")
		b.mustRun()
		copied := b.onServer()[0]
		b.put(foreignVersion(copied.MessageID, "theirs"))
		b.mark(copied.uid, true)
		b.change(id, "ours, changed")
		b.mustRun() // the sync may not have noticed yet
		b.expect("theirs, ours, changed")
		b.synced()
		b.expectList("ours, changed changedTwice", "theirs changedTwice")
		list := b.onServer()
		if list[0].MessageID == list[1].MessageID {
			t.Error("two drafts with the same id")
		}
		b.mustRun()
		b.expect("theirs, ours, changed")
	})
}

func TestDeletedElsewhere(t *testing.T) {
	eachServer(t, func(t *testing.T, b *box) {
		id := b.write("ours")
		b.mustRun()
		copied := b.onServer()[0]
		b.synced()
		b.mark(copied.uid, true)
		b.synced()
		b.mustRun()
		b.expectList("ours notOnServer")
		b.mustRun()
		b.expect("") // not again

		b.put(copied.raw) // back from the trash
		b.synced()
		b.mustRun()
		b.expectList("ours")
		b.expect("ours")
		b.mark(b.onServer()[0].uid, true)
		b.synced()
		b.mustRun()
		b.change(id, "changed")
		b.mustRun()
		b.expect("changed")
		b.expectList("changed")
	})
}

func TestServerWithItsOwnMessageIDs(t *testing.T) {
	for name, caps := range map[string][]imap.Cap{"uidplus": {imap.CapUIDPlus}, "without uidplus": nil} {
		t.Run(name, func(t *testing.T) {
			b := newBox(t, caps...)
			b.rename.Store(true)
			id := b.write("one")
			b.mustRun()
			b.change(id, "two")
			b.mustRun()
			b.expect("two")
			b.synced()
			b.expectList("two")

			// Then an interruption cannot be told from another program: two, not none.
			step := "after append"
			b.breaks.Store(&step)
			b.change(id, "three")
			if b.run() == nil {
				t.Fatal("nothing broke")
			}
			b.mustRun()
			if n := len(b.onServer()); n < 1 || n > 2 {
				t.Errorf("%d versions: %q", n, b.subjects())
			}
		})
	}
}

// Nothing tells which one is ours, so there is one copy that stays old.
func TestServerThatHidesCopies(t *testing.T) {
	b := newBox(t)
	b.rename.Store(true)
	b.redate.Store(true)
	id := b.write("one")
	b.mustRun()
	b.change(id, "two")
	b.mustRun()
	b.expect("one")
	if got := b.list(); !slices.Contains(got, "two copyUnknown") {
		t.Errorf("drafts = %q", got)
	}
}

// In Gmail, what is deleted in a folder stays in "All Mail".
func TestGmailDeletesInTheTrash(t *testing.T) {
	b := newBox(t, imap.CapUIDPlus, imap.CapMove, "X-GM-EXT-1")
	c := b.other()
	defer c.Close()
	b.must(c.Create("Trash", nil).Wait())
	id := b.write("one")
	b.mustRun()
	b.change(id, "two")
	b.mustRun()
	b.expect("two")
	b.folder = "Trash"
	b.expect("one")
}

func TestDraftsFolder(t *testing.T) {
	b := newBox(t, imap.CapUIDPlus)
	b.folder = "Entwürfe"
	c := b.other()
	defer c.Close()
	b.must(c.Create(b.folder, nil).Wait())
	id := b.write("one")
	b.mustRun()
	b.expect("one")

	// Another name, and all UIDs mean something else.
	b.must(c.Rename(b.folder, "Drafts", nil).Wait())
	b.folder = "Drafts"
	b.synced()
	b.mustRun()
	b.change(id, "two")
	b.mustRun()
	b.expect("two")
	b.must(c.Delete(b.folder).Wait())
	b.change(id, "three")
	b.mustRun()
	b.expect("three")
}

// While Scrinium looks for the old copy, the sync notices that another program has given the folder a new name. The old copy is where the
// sync says, and must not be taken for gone: nobody would ever delete it.
func TestFolderIsRenamedMeanwhile(t *testing.T) {
	for what, change := range map[string]struct {
		do   func(b *box, id int64)
		want string
	}{
		"a new version": {func(b *box, id int64) { b.change(id, "two") }, "two"},
		"discarded":     {func(b *box, id int64) { b.must(b.service.DeleteDraft(context.Background(), userID, id)) }, ""},
	} {
		t.Run(what, func(t *testing.T) {
			// Sometimes the sync is faster than the test, and has noticed the new name before.
			for range 20 {
				if renamedMeanwhile(t, change.do, change.want) {
					return
				}
			}
			t.Error("the sync was always faster")
		})
	}
}

// renamedMeanwhile tells whether the folder got its new name in the right moment.
func renamedMeanwhile(t *testing.T, change func(b *box, id int64), want string) bool {
	t.Helper()
	b := newBox(t, imap.CapUIDPlus)
	b.folder = "Entwürfe"
	c := b.other()
	defer c.Close()
	b.must(c.Create(b.folder, nil).Wait())
	id := b.write("one")
	b.mustRun()
	b.expect("one")
	b.synced()

	knows := func(name string) (n int) {
		b.must(b.db.QueryRow(`SELECT COUNT(*) FROM mailboxes WHERE name = ?`, name).Scan(&n))
		return n
	}
	var looked, inTime atomic.Bool
	notice := func(mailbox string) {
		if mailbox == "Entwürfe" && knows(mailbox) == 1 && looked.CompareAndSwap(false, true) {
			b.must(cache.NewStore(b.db).Rename(context.Background(), b.account, cache.Folder{Name: mailbox}, "Drafts"))
			inTime.Store(true)
		}
	}
	b.must(c.Rename(b.folder, "Drafts", nil).Wait())
	b.folder = "Drafts"
	change(b, id)
	b.selecting.Store(&notice)
	b.mustRun()
	b.selecting.Store(nil)
	b.mustRun()
	b.expect(want)
	var notices string
	b.must(b.db.QueryRow(`SELECT COALESCE(group_concat(notice), '') FROM draft_sync`).Scan(&notices))
	if notices != "" {
		t.Errorf("the user is told %q", notices)
	}
	return inTime.Load()
}

// The list compares places, so a message in the cache needs all of its place from
// the beginning. Otherwise a copy is shown next to its draft for a moment.
func TestFirstSyncKnowsPlaces(t *testing.T) {
	b := newBox(t, imap.CapUIDPlus)
	_, err := b.db.Exec(`CREATE TABLE early (uid INTEGER);
		CREATE TRIGGER too_early AFTER INSERT ON messages WHEN (SELECT uidvalidity FROM mailboxes WHERE id = NEW.mailbox_id) IS NULL
		BEGIN INSERT INTO early VALUES (NEW.uid); END`)
	b.must(err)
	b.write("one")
	b.mustRun()
	b.synced()
	b.expectList("one")
	var early int
	b.must(b.db.QueryRow(`SELECT COUNT(*) FROM early`).Scan(&early))
	if early != 0 {
		t.Errorf("%d messages were stored before the validity of their folder", early)
	}
}

func TestTurningCopiesOff(t *testing.T) {
	b := newBox(t, imap.CapUIDPlus)
	ctx := context.Background()
	b.write("one")
	b.mustRun()
	save := func(on bool) {
		t.Helper()
		_, err := b.store.Update(ctx, userID, b.account, func(s *accounts.Settings) error { s.Mail.SaveDrafts = on; return nil }, accounts.Passwords{})
		b.must(err)
	}
	b.put(foreignVersion("theirs@x", "theirs"))
	b.synced()
	b.expectList("one", "theirs elsewhere")
	theirs := b.continueDraft("theirs")
	save(false)
	b.mustRun()
	b.expect("theirs") // opened, but not changed
	b.write("two")
	b.change(theirs.ID, "theirs, changed")
	b.mustRun()
	b.expect("")
	b.expectList("one", "theirs, changed", "two")
	save(true)
	b.mustRun()
	if n := len(b.onServer()); n != 3 {
		t.Errorf("%d copies after turning it on again", n)
	}
}

func TestPausedAccountAndAnotherAccount(t *testing.T) {
	b := newBox(t, imap.CapUIDPlus)
	ctx := context.Background()
	id := b.write("one")
	b.mustRun()
	enable := func(on bool) {
		_, err := b.store.Update(ctx, userID, b.account, func(s *accounts.Settings) error { s.Enabled = on; return nil }, accounts.Passwords{})
		b.must(err)
	}
	enable(false)
	b.change(id, "two")
	b.mustRun()
	b.expect("one")
	enable(true)
	b.mustRun()
	b.expect("two")

	// The other account cannot be reached, so the old copy stays.
	a, err := b.store.Create(ctx, userID, accounts.Settings{Enabled: true, Mail: &accounts.MailSettings{Email: "b@example.test", Username: "b", SaveDrafts: true, IMAPHost: "127.0.0.1", IMAPPort: 1, IMAPSecurity: connect.None, SMTPHost: "127.0.0.1", SMTPPort: 1, SMTPSecurity: connect.None}}, accounts.MailPassword("x"))
	b.must(err)
	b.must(b.service.UpdateDraft(ctx, userID, id, Content{SenderID: a.Senders()[0].ID, Subject: "three"}))
	if b.run() == nil {
		t.Error("copied to nowhere")
	}
	b.expect("two")
	_, err = b.store.Update(ctx, userID, a.ID, func(s *accounts.Settings) error { s.Mail.SaveDrafts = false; return nil }, accounts.Passwords{})
	b.must(err)
	b.mustRun()
	b.expect("")
}

// continueDraft goes on with a message on the server, by its subject.
func (b *box) continueDraft(subject string) Draft {
	b.t.Helper()
	d, err := b.tryContinue(subject)
	b.must(err)
	return d
}

func (b *box) tryContinue(subject string) (Draft, error) {
	b.t.Helper()
	ctx := context.Background()
	var id int64
	b.must(b.db.QueryRow(`SELECT m.id FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id WHERE b.role = 'drafts' AND subject = ?`, subject).Scan(&id))
	l, err := cache.NewStore(b.db).Locate(ctx, userID, id)
	b.must(err)
	return b.service.Continue(ctx, userID, l.AccountID, mailsync.DraftPlace{Mailbox: l.Mailbox, UIDValidity: l.UIDValidity, UID: l.UID},
		func() (Loaded, error) { raw, err := b.manager.Source(ctx, l); return Loaded{Raw: raw}, err })
}

func TestGoingOnWithADraftFromElsewhere(t *testing.T) {
	eachServer(t, func(t *testing.T, b *box) {
		ctx := context.Background()
		b.put("References: <a@x> <b@x>\nIn-Reply-To: <b@x>\nBcc: hidden@x.test\n" + foreignVersion("theirs@x", "theirs"))
		b.synced()
		b.expectList("theirs elsewhere")
		d := b.continueDraft("theirs")
		if d.To != "Carol <carol@x.test>" || d.Bcc != "hidden@x.test" || d.Text != "From elsewhere" || d.SenderID != b.sender {
			t.Errorf("draft = %+v", d)
		}
		var refs string
		b.must(b.db.QueryRow(`SELECT in_reply_to || '|' || refs FROM drafts WHERE id = ?`, d.ID).Scan(&refs))
		if refs != "b@x|a@x b@x" {
			t.Errorf("references = %q", refs)
		}
		if again := b.continueDraft("theirs"); again.ID != d.ID {
			t.Error("a second draft of the same message")
		}
		b.expectList("theirs")
		uid := b.onServer()[0].uid
		b.mustRun()
		if now := b.onServer(); len(now) != 1 || now[0].uid != uid {
			t.Error("changed without a change")
		}
		b.change(d.ID, "ours now")
		b.mustRun()
		b.expect("ours now")
		if now := b.onServer()[0]; now.MessageID != "theirs@x" || !slices.Equal(now.References, []string{"a@x", "b@x"}) {
			t.Errorf("copy = %+v", now.Message)
		}
		b.synced()
		_, err := b.service.Queue(ctx, userID, 0, d.ID, When{At: time.Now().Add(time.Hour)})
		b.must(err)
		if _, err := b.tryContinue("ours now"); !errors.Is(err, ErrWaiting) {
			t.Errorf("opened while it waits: %v", err)
		}
		b.expectList()
		b.mustRun()
		b.expect("ours now") // until it is sent
	})
}

func TestNotWholeDraftsStayWhereTheyAre(t *testing.T) {
	b := newBox(t, imap.CapUIDPlus)
	b.put("Message-ID: <e@x>\nSubject: encrypted\nContent-Type: multipart/encrypted; protocol=\"application/pgp-encrypted\"; boundary=b\n\n--b\nContent-Type: application/pgp-encrypted\n\nVersion: 1\n--b--\n")
	b.synced()
	if _, err := b.tryContinue("encrypted"); !errors.Is(err, mime.ErrNotWhole) {
		t.Errorf("err = %v", err)
	}
	b.expectList("encrypted elsewhere")

	// The same in place of our copy: it stays, and ours goes on under another id.
	for name, theirs := range map[string]string{
		"locked":    "Content-Type: application/pkcs7-mime\n\nxxxx\n",
		"too large": "\n" + strings.Repeat("x", 100) + "\n",
	} {
		b := newBox(t, imap.CapUIDPlus)
		b.service.opts.MaxUpload = 50
		id := b.write("ours")
		b.mustRun()
		copied := b.onServer()[0]
		if name == "too large" {
			theirs = "Content-Type: application/pdf; name=x.pdf\n" + theirs
		}
		b.put("Message-ID: <" + copied.MessageID + ">\nSubject: " + name + "\n" + theirs)
		b.mark(copied.uid, true)
		b.synced()
		b.mustRun()
		b.expect(name + ", ours")
		b.synced()
		b.expectList(name+" elsewhere", "ours changedTwice")
		b.change(id, "ours, later")
		b.mustRun()
		b.expect(name + ", ours, later")
	}
}

// Several versions of others: each becomes a draft.
func TestSeveralVersionsElsewhere(t *testing.T) {
	b := newBox(t, imap.CapUIDPlus)
	b.write("ours")
	b.mustRun()
	copied := b.onServer()[0]
	b.put(foreignVersion(copied.MessageID, "first"))
	b.put(foreignVersion(copied.MessageID, "second"))
	b.mark(copied.uid, true)
	b.synced()
	b.mustRun()
	b.expectList("first changedElsewhere", "second changedElsewhere")
	b.expect("first, second")
}

func TestCopyOfASentMessageIsDeleted(t *testing.T) {
	b := newBox(t, imap.CapUIDPlus)
	ctx := context.Background()
	id := b.write("one")
	b.mustRun()
	item, err := b.service.Queue(ctx, userID, 0, id, When{})
	b.must(err)
	b.must(b.service.storeSuccess(ctx, message{id: item, userID: userID}, true))
	b.mustRun()
	b.expect("")
}

func TestCopiesInTheBackground(t *testing.T) {
	eachServer(t, func(t *testing.T, b *box) {
		var out bytes.Buffer
		old := slog.Default()
		slog.SetDefault(slog.New(slog.NewTextHandler(&lockedWriter{w: &out}, &slog.HandlerOptions{Level: slog.LevelDebug})))
		t.Cleanup(func() { slog.SetDefault(old) })
		b.must(b.service.Start())
		t.Cleanup(b.service.Close)
		until := func(want string) {
			t.Helper()
			for deadline := time.Now().Add(10 * time.Second); b.subjects() != want; time.Sleep(10 * time.Millisecond) {
				if time.Now().After(deadline) {
					t.Fatalf("on the server: %q, want %q", b.subjects(), want)
				}
			}
		}
		id := b.write("topsecret")
		until("topsecret")
		b.change(id, "topsecret 2")
		until("topsecret 2")
		b.synced()
		copied := b.onServer()[0]
		b.put(foreignVersion(copied.MessageID, "theirs"))
		b.mark(copied.uid, true)
		for deadline := time.Now().Add(10 * time.Second); !slices.Equal(b.list(), []string{"theirs changedElsewhere"}); time.Sleep(10 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("drafts = %q", b.list())
			}
		}
		b.service.Close()
		for _, word := range []string{"topsecret", "x.test", "example.test"} {
			if strings.Contains(out.String(), word) {
				t.Errorf("the log has %q:\n%s", word, out.String())
			}
		}
	})
}

type lockedWriter struct {
	w  io.Writer
	mu atomic.Bool
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	for !l.mu.CompareAndSwap(false, true) {
		time.Sleep(time.Microsecond)
	}
	defer l.mu.Store(false)
	return l.w.Write(p)
}
