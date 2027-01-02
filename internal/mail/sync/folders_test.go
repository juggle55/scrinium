package mailsync

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/connect"
)

func (e *env) mustCreate(names ...string) {
	e.t.Helper()
	for _, name := range names {
		e.must(e.user.Create(name, nil))
	}
}

// folders lists the cached ones by name, except the inbox.
func (e *env) folders() string {
	e.t.Helper()
	ids, err := e.cache.FolderIDs(e.t.Context(), e.account.ID)
	e.must(err)
	var names []string
	for name := range ids {
		if name != "INBOX" {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return strings.Join(names, " ")
}

// asked returns what the server was told to do with folders since the last time.
func (e *env) asked() string {
	e.commands.Lock()
	defer e.commands.Unlock()
	all := strings.Join(e.commands.names, ", ")
	e.commands.names = nil
	return all
}

func (e *env) create(parent int64, name string) (int64, cache.Role, error) {
	return e.manager.CreateFolder(e.t.Context(), userID, e.account.ID, parent, name)
}

func (e *env) rename(folder string, parent int64, name string) error {
	e.t.Helper()
	return e.manager.RenameFolder(e.t.Context(), userID, e.box(folder), &parent, name)
}

// remove asks until the folder is gone, like the browser.
func (e *env) remove(folder string) (lefts []int, err error) {
	e.t.Helper()
	id := e.box(folder)
	for {
		left, err := e.manager.DeleteFolder(e.t.Context(), userID, id, false)
		if err != nil || left == 0 {
			return lefts, err
		}
		if lefts = append(lefts, left); len(lefts) > 50 {
			e.t.Fatalf("it does not end: %v", lefts)
		}
	}
}

func TestCreateFolder(t *testing.T) {
	e := newEnv(t)
	e.mustCreate("Work", "Papierkorb")
	e.start(password)
	e.eventuallyState(Idle)

	id, role, err := e.create(0, "  Reisen & Ämter \"2027\" ")
	e.must(err)
	if id != e.box(`Reisen & Ämter "2027"`) || role != "" {
		t.Errorf("id %d, role %q", id, role)
	}
	if got := e.asked(); got != `create Reisen & Ämter "2027", subscribe Reisen & Ämter "2027"` {
		t.Errorf("the server was asked for %q", got)
	}
	_, _, err = e.create(e.box("Work"), "Old")
	e.must(err)
	if got := e.folders(); got != `Papierkorb Reisen & Ämter "2027" Work Work/Old` {
		t.Errorf("folders = %q", got)
	}
	// Its name says what it is for, and there is none yet.
	if _, role, err := e.create(0, "Archive"); err != nil || role != cache.Archive {
		t.Errorf("role %q, %v", role, err)
	}

	e.asked()
	for name, want := range map[string]error{
		"": ErrFolderName, "  ": ErrFolderName, "a/b": ErrFolderName, "a\nb": ErrFolderName, "a\x00": ErrFolderName, "\xff": ErrFolderName, strings.Repeat("ä", 500): ErrFolderName,
		"Work": ErrFolderExists, " Work ": ErrFolderExists, "inbox": ErrFolderExists,
		"Trash": ErrNameHasRole, // there is a trash with another name
	} {
		if _, _, err := e.create(0, name); !errors.Is(err, want) {
			t.Errorf("%q: %v, want %v", name, err, want)
		}
	}
	if got := e.asked(); got != "" {
		t.Errorf("the server was asked for %q", got)
	}
	e.eventuallyState(Idle) // it goes on
	e.deliver("Work/Old", "later", "")
	e.eventuallyList("Work/Old", "later*")
}

// TestRenameFolder is about everything that has to stay as it is: ids, shares, what was read
// here, the archive, and the places of drafts.
func TestRenameFolder(t *testing.T) {
	e := newEnvWith(t, imap.CapMove, imap.CapUIDPlus)
	e.mustCreate("Work", "Work/Plans", "Work/Plans/Old", "Workshop", "Clients")
	e.deliver("Work", "one", "")
	e.deliver("Work/Plans/Old", "two", "")
	children := []string{"/Plans", "/Plans/Old"}
	e.onRename = func(from, to string) error { // the server in memory does not do that
		for _, c := range children {
			if err := e.user.Rename(from+c, to+c, nil); err != nil {
				return err
			}
		}
		return nil
	}
	e.start(password)
	e.eventuallyList("Work/Plans/Old", "two*")
	e.eventuallyState(Idle)

	work, plans, old := e.box("Work"), e.box("Work/Plans"), e.box("Work/Plans/Old")
	two := e.ids("two")[0]
	for _, statement := range []string{
		`INSERT INTO users (id, name, password_hash) VALUES (2, 'bob', 'x')`,
		fmt.Sprintf(`INSERT INTO shares (owner_id, grantee_id, kind, mailbox_id, permission, created_at) VALUES (1, 2, 'mailbox', %d, 'read', 1767225600000)`, old),
		fmt.Sprintf(`INSERT INTO seen_here (user_id, message_id) VALUES (2, %d)`, two),
		fmt.Sprintf(`INSERT INTO draft_copies (account_id, message_id, digest, mailbox) VALUES (%d, 'x', 'x', 'Work/Plans')`, e.account.ID),
	} {
		_, err := e.db.Exec(statement)
		e.must(err)
	}
	e.must(e.manager.SetArchive(t.Context(), userID, e.account.ID, plans))
	same := func(name string) {
		t.Helper()
		if e.box(name) != work || e.box(name+"/Plans") != plans || e.box(name+"/Plans/Old") != old || e.ids("two")[0] != two {
			t.Errorf("the ids have changed")
		}
		var left int
		var copies, archive string
		e.must(e.db.QueryRow(`SELECT (SELECT COUNT(*) FROM shares) + (SELECT COUNT(*) FROM seen_here), (SELECT mailbox FROM draft_copies), (SELECT archive_folder FROM mail_settings)`).Scan(&left, &copies, &archive))
		if left != 2 || copies != name+"/Plans" || archive != name+"/Plans" {
			t.Errorf("shares and marks %d, copies in %q, archive %q", left, copies, archive)
		}
		if target, err := e.cache.RoleTarget(t.Context(), e.account.ID, cache.Archive); err != nil || target.ID != plans {
			t.Errorf("archive %+v %v", target, err)
		}
		if _, err := e.manager.Open(t.Context(), e.locate("two")); err != nil {
			t.Errorf("an open message: %v", err)
		}
	}

	e.asked()
	e.must(e.rename("Work", 0, "Büro"))
	same("Büro")
	if got := e.folders(); got != "Büro Büro/Plans Büro/Plans/Old Clients Workshop" {
		t.Errorf("folders = %q", got)
	}
	if got := e.asked(); got != "rename Work to Büro, subscribe Büro, subscribe Büro/Plans, subscribe Büro/Plans/Old" {
		t.Errorf("the server was asked for %q", got)
	}
	e.must(e.rename("Büro", e.box("Clients"), "Büro"))
	same("Clients/Büro")
	e.must(e.rename("Clients/Büro", 0, "Work"))
	same("Work")
	e.must(e.rename("Work", 0, "Work")) // nothing to do

	e.eventuallyState(Idle)
	same("Work")
	e.deliver("Work/Plans/Old", "three", "")
	e.eventuallyList("Work/Plans/Old", "three* two*")

	e.asked()
	for _, x := range []struct {
		folder string
		parent int64
		name   string
		want   error
	}{
		{"INBOX", 0, "Other", ErrHasRole},
		{"Work/Plans", 0, "Other", ErrHasRole},
		{"Work", work, "Other", ErrFolderPlace},
		{"Work", old, "Other", ErrFolderPlace},
		{"Work", 0, "Clients", ErrFolderExists},
		{"Work", 0, "Trash", ErrNameHasRole},
		{"Work", 0, "a/b", ErrFolderName},
		{"Work", 12345, "x", cache.ErrNoFolder},
	} {
		if err := e.rename(x.folder, x.parent, x.name); !errors.Is(err, x.want) {
			t.Errorf("%+v: %v", x, err)
		}
	}
	if got := e.asked(); got != "" {
		t.Errorf("the server was asked for %q", got)
	}
	e.onRename = func(string, string) error { return &imap.Error{Type: imap.StatusResponseTypeNo, Text: "not today"} }
	var refused *imap.Error
	if err := e.rename("Work", 0, "Other"); !errors.As(err, &refused) || refused.Text != "not today" {
		t.Errorf("the server refuses: %v", err)
	}
	same("Work")
}

// TestRenameWithNewUIDs is a server that copies the messages to a new folder.
func TestRenameWithNewUIDs(t *testing.T) {
	e := newEnv(t)
	e.mustCreate("Work")
	e.deliver("Work", "one", "")
	e.start(password)
	e.eventuallyList("Work", "one*")
	id := e.box("Work")
	e.onRename = func(from, to string) error {
		e.must(e.user.Delete(from))
		e.mustCreate(from)
		e.deliver(from, "again", "")
		return nil
	}
	e.must(e.rename("Work", 0, "Office"))
	e.eventuallyList("Office", "again*")
	if e.box("Office") != id {
		t.Error("the folder has another id")
	}
}

// TestRenameBreaksOff loses the answer of the server.
func TestRenameBreaksOff(t *testing.T) {
	for _, done := range []bool{true, false} {
		e := newEnv(t)
		e.mustCreate("Work")
		e.deliver("Work", "one", "")
		e.start(password)
		e.eventuallyList("Work", "one*")
		id := e.box("Work")
		e.onRename = func(from, to string) error {
			if done {
				e.must(e.user.Rename(from, to, nil))
			}
			e.connMu.Lock()
			defer e.connMu.Unlock()
			for _, c := range e.conns {
				c.Close()
			}
			return errors.New("nobody hears that")
		}
		err := e.rename("Work", 0, "Office")
		name := "Office"
		if !done {
			name = "Work"
		}
		if (err == nil) != done || e.box(name) != id {
			t.Errorf("done %v: %v", done, err)
		}
	}
}

// TestRenameDuringSync renames while messages arrive, and while another account changes.
func TestRenameDuringSync(t *testing.T) {
	e := newEnv(t)
	e.mustCreate("a")
	e.start(password)
	e.eventually("folders", e.folders, "a")
	id := e.box("a")
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			select {
			case <-stop:
				return
			default:
				e.manager.Poke(e.account.ID)
				e.manager.SyncNow(userID)
				time.Sleep(time.Millisecond)
			}
		}
	}()
	for i := range 40 {
		from, to := "a", "b"
		if i%2 == 1 {
			from, to = to, from
		}
		if i%10 == 0 {
			go e.manager.Refresh(e.account.ID) // someone changes the account
		}
		e.must(e.rename(from, 0, to))
		if got := e.box(to); got != id {
			t.Fatalf("after %d times, the id is %d instead of %d", i, got, id)
		}
	}
	close(stop)
	<-stopped
	e.eventuallyState(Idle)
}

// TestHoldOnlyOne asks a server that does not answer, while others go on.
func TestHoldOnlyOne(t *testing.T) {
	e := newEnv(t)
	e.start(password)
	e.eventuallyState(Idle)
	inside, release, over := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(over)
		e.manager.hold(e.account.ID, func() error { //nolint:errcheck
			close(inside)
			<-release
			return nil
		})
	}()
	<-inside
	other := make(chan struct{})
	go func() {
		defer close(other)
		e.manager.SyncNow(userID)
		e.must(e.manager.Change(999, func() error { return nil }))
	}()
	select {
	case <-other:
	case <-time.After(5 * time.Second):
		t.Fatal("other accounts wait, too")
	}
	changed := make(chan struct{})
	go func() {
		defer close(changed)
		e.manager.Refresh(e.account.ID)
	}()
	select {
	case <-changed:
		t.Fatal("the account was changed meanwhile")
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	<-over
	<-changed
	e.deliver("INBOX", "later", "")
	e.eventuallyList("INBOX", "later*")
}

func TestDeleteFolder(t *testing.T) {
	eachServer(t, func(t *testing.T, e *env) {
		e.mustCreate("Work", "Work/Old", "Workshop", "Trash")
		n := 2*folderPart + 10
		if len(e.caps) == 2 {
			n = 3000
			e.patience = time.Minute // for the first sync, on a slow computer
		}
		for i := range n {
			e.deliver("Work", fmt.Sprint("m", i), "")
		}
		e.deliver("Work/Old", "old", "")
		e.start(password)
		e.eventuallyState(Idle)
		// Without UIDPLUS, the server removes all of these at once.
		marked := e.client("Work")
		e.must(marked.Store(imap.UIDSetNum(3, imap.UID(n)), &imap.StoreFlags{Op: imap.StoreFlagsAdd, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close())
		marked.Close()

		c, err := e.manager.FolderContents(t.Context(), userID, e.box("Work"))
		if err != nil || c.Messages != n+1 || fmt.Sprint(c.Inside) != "[Old]" || c.KeepsMessages {
			t.Errorf("contents %+v, %v", c, err)
		}
		lefts, err := e.remove("Work")
		e.must(err)
		if len(lefts) == 0 || !slices.IsSortedFunc(lefts, func(a, b int) int { return cmp.Compare(b, a) }) {
			t.Errorf("left %v", lefts)
		}
		if got := e.folders(); got != "Trash Workshop" {
			t.Errorf("folders = %q", got)
		}
		if got := len(strings.Fields(e.onServer("Trash"))); got != n+1 {
			t.Errorf("%d messages in the trash, want %d", got, n+1)
		}
		e.eventually("cached trash", func() string { return fmt.Sprint(len(strings.Fields(e.list("Trash")))) }, fmt.Sprint(n+1))
	})
}

func TestDeleteFolderStops(t *testing.T) {
	e := newEnvWith(t, imap.CapMove, imap.CapUIDPlus)
	e.mustCreate("Work", "Projects", "Projects/Archive", "New", "Full")
	for i := range folderPart + 5 {
		e.deliver("Work", fmt.Sprint("m", i), "")
	}
	e.deliver("Full", "one", "")
	e.start(password)
	e.eventuallyList("Full", "one*")
	e.eventuallyState(Idle)

	// The second part fails.
	calls := 0
	e.onMove = func() error {
		if calls++; calls == 2 {
			return &imap.Error{Type: imap.StatusResponseTypeNo, Text: "the trash is full"}
		}
		return nil
	}
	if lefts, err := e.remove("Work"); err == nil || fmt.Sprint(lefts) != "[5]" {
		t.Errorf("left %v, %v", lefts, err)
	}
	if got := len(strings.Fields(e.onServer("Work"))); got != 5 {
		t.Errorf("%d messages are left", got)
	}
	// There was no trash, so it was created.
	if got := len(strings.Fields(e.onServer("Trash"))); got != folderPart {
		t.Errorf("%d messages in the trash", got)
	}

	e.must(e.manager.SetArchive(t.Context(), userID, e.account.ID, e.box("Projects/Archive")))
	for folder, want := range map[string]error{"Projects": ErrRoleInside, "Projects/Archive": ErrHasRole, "Trash": ErrHasRole, "INBOX": ErrHasRole} {
		if _, err := e.remove(folder); !errors.Is(err, want) {
			t.Errorf("%s: %v", folder, err)
		}
	}
	// Taking back a new folder.
	if left, err := e.manager.DeleteFolder(t.Context(), userID, e.box("Full"), true); err != nil || left != 1 {
		t.Errorf("a folder with a message: %d, %v", left, err)
	}
	if left, err := e.manager.DeleteFolder(t.Context(), userID, e.box("New"), true); err != nil || left != 0 {
		t.Errorf("an empty folder: %d, %v", left, err)
	}
	if got := e.folders(); got != "Full Projects Projects/Archive Trash Work" {
		t.Errorf("folders = %q", got)
	}
}

// TestDeleteLabel is a server like Gmail, where moving messages to the trash would take them
// out of all other folders.
func TestDeleteLabel(t *testing.T) {
	e := newEnvWith(t, imap.CapMove, imap.CapUIDPlus)
	e.gmail.Store(true)
	e.mustCreate("Work", "Trash")
	e.deliver("Work", "one", "")
	e.start(password)
	e.eventuallyList("Work", "one*")
	if c, err := e.manager.FolderContents(t.Context(), userID, e.box("Work")); err != nil || !c.KeepsMessages || c.Messages != 1 {
		t.Fatalf("%+v %v", c, err)
	}
	if left, err := e.manager.DeleteFolder(t.Context(), userID, e.box("Work"), true); err != nil || left != 1 {
		t.Errorf("only if it is empty: %d, %v", left, err)
	}
	lefts, err := e.remove("Work")
	if err != nil || len(lefts) != 0 || e.folders() != "Trash" || e.onServer("Trash") != "" {
		t.Errorf("left %v, %v, folders %q", lefts, err, e.folders())
	}
}

func TestEmptyFolder(t *testing.T) {
	eachServer(t, func(t *testing.T, e *env) {
		e.mustCreate("Trash", "Junk", "Work")
		const n = folderPart + 20
		for i := range n {
			e.deliver("Trash", fmt.Sprint("m", i), "")
		}
		e.deliver("Junk", "win", "")
		e.start(password)
		e.eventuallyState(Idle)
		trash := e.box("Trash")
		c, err := e.manager.FolderContents(t.Context(), userID, trash)
		if err != nil || c.Messages != n {
			t.Fatalf("contents %+v, %v", c, err)
		}
		e.deliver("Trash", "late", "")
		empty := func(id int64, allow bool) (int, error) {
			return e.manager.EmptyFolder(t.Context(), userID, id, c.UIDValidity, c.UIDNext, allow)
		}
		if !slices.Contains(e.caps, imap.CapUIDPlus) {
			// Another program has marked the new one, and the server would remove it, too.
			other := e.client("Trash")
			mark := func(op imap.StoreFlagsOp) {
				e.must(other.Store(imap.UIDSetNum(imap.UID(c.UIDNext)), &imap.StoreFlags{Op: op, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close())
			}
			mark(imap.StoreFlagsAdd)
			var others *ErrOthersDeleted
			if _, err := empty(trash, false); !errors.As(err, &others) || others.Count != 1 {
				t.Errorf("others are marked: %v", err)
			}
			mark(imap.StoreFlagsDel)
			other.Close()
		}
		for _, want := range []int{20, 0, 0} {
			if left, err := empty(trash, false); err != nil || left != want {
				t.Errorf("left %d, %v, want %d", left, err, want)
			}
			e.deliver("Trash", "later", "")
		}
		if got := e.onServer("Trash"); got != "late* later* later* later*" {
			t.Errorf("trash = %q", got)
		}
		e.eventuallyList("Trash", "later* later* later* late*")

		for _, folder := range []string{"Work", "INBOX"} {
			if _, err := empty(e.box(folder), true); !errors.Is(err, ErrNotToEmpty) {
				t.Errorf("%s: %v", folder, err)
			}
		}
		if _, err := e.manager.EmptyFolder(t.Context(), userID, trash, c.UIDValidity+7, c.UIDNext, true); !errors.Is(err, ErrGone) {
			t.Errorf("another folder with this name: %v", err)
		}
		c, err = e.manager.FolderContents(t.Context(), userID, e.box("Junk"))
		e.must(err)
		if left, err := empty(e.box("Junk"), false); err != nil || left != 0 || e.onServer("Junk") != "" {
			t.Errorf("junk: %d, %v", left, err)
		}
	})
}

// keywords returns the flags of a message about junk.
func (e *env) keywords(mailbox string) string {
	e.t.Helper()
	c := e.client(mailbox)
	defer c.Close()
	list, err := c.Fetch(imap.SeqSet{{Start: 1, Stop: 0}}, &imap.FetchOptions{Flags: true}).Collect()
	e.must(err)
	var out []string
	for _, m := range list {
		for _, f := range m.Flags {
			if strings.Contains(strings.ToLower(string(f)), "junk") {
				out = append(out, strings.ToLower(string(f)))
			}
		}
	}
	return strings.Join(out, " ")
}

func TestNotJunk(t *testing.T) {
	eachServer(t, func(t *testing.T, e *env) {
		e.mustCreate("Junk", "Work", "Trash")
		e.deliver("Junk", "one", "")
		e.start(password)
		e.eventuallyList("Junk", "one*")
		e.eventuallyState(Idle)
		id := e.ids("one")

		moved := e.mustAct(Request{IDs: id, Action: NotJunk})[0]
		if moved.MovedFrom != e.box("Junk") {
			t.Errorf("moved from %d", moved.MovedFrom)
		}
		e.expect("INBOX", "one*", "one*")
		if got := e.keywords("INBOX"); got != "$notjunk" {
			t.Errorf("keywords %q", got)
		}
		e.mustAct(Request{IDs: id, Action: NotJunk}) // it is not there any more
		e.expect("INBOX", "one*", "one*")

		e.mustAct(Request{IDs: id, Action: Move, MailboxID: moved.MovedFrom}) // undo
		if got := e.keywords("Junk"); got != "$junk" {
			t.Errorf("keywords after undo %q", got)
		}
		e.mustAct(Request{IDs: id, Action: Trash}) // says nothing about it
		if got := e.keywords("Trash"); got != "$junk" {
			t.Errorf("keywords in the trash %q", got)
		}
	})
}

func TestTeachOnlyWhatIsKept(t *testing.T) {
	for _, x := range []struct {
		keeps string
		want  bool
	}{{`\Seen \Deleted`, false}, {`\Seen \*`, true}, {`$junk \Seen`, true}, {"", false}} {
		c := &openConn{}
		for _, f := range strings.Fields(x.keeps) {
			c.keeps = append(c.keeps, imap.Flag(f))
		}
		if got := c.canKeep(imap.FlagJunk); got != x.want {
			t.Errorf("%q: %v", x.keeps, got)
		}
	}
}

// TestFoldersOnServers does everything on real servers, where folders inside follow, and which
// have their own ideas about names. Needs `make services-up`.
func TestFoldersOnServers(t *testing.T) {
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
			user := fmt.Sprintf("folders%d@example.test", time.Now().UnixNano()) // mailboxes outlive the test
			other, err := connect.IMAP(t.Context(), connect.Server{Host: "localhost", Port: server.port, Security: connect.None, Username: user, Password: "pass"}, nil)
			e.must(err)
			defer other.Close()
			deliver := func(mailbox, subject string) {
				t.Helper()
				body := "From: bob@example.test\r\nMessage-ID: <" + subject + "@test>\r\nSubject: " + subject + "\r\n\r\nHello\r\n"
				cmd := other.Append(mailbox, int64(len(body)), nil)
				_, err := cmd.Write([]byte(body))
				e.must(err)
				e.must(cmd.Close())
				_, err = cmd.Wait()
				e.must(err)
			}
			e.account, err = e.store.Create(context.Background(), userID, accounts.Settings{Enabled: true, Mail: &accounts.MailSettings{Email: user, Username: user, IMAPHost: "localhost", IMAPPort: server.port, IMAPSecurity: connect.None, SMTPHost: "localhost", SMTPPort: 25, SMTPSecurity: connect.None}}, accounts.MailPassword("pass"))
			e.must(err)
			e.must(e.manager.Start())
			t.Cleanup(e.manager.Close)
			e.eventuallyState(Idle)

			work, _, err := e.create(0, "Arbeit & Büro")
			e.must(err)
			delimiter := func() (d string) {
				e.must(e.db.QueryRow(`SELECT delimiter FROM mailboxes WHERE id = ?`, work).Scan(&d))
				return d
			}()
			old, _, err := e.create(work, `Alt "2026" 100%`)
			e.must(err)
			nameOf := func(id int64) (name string) {
				e.db.QueryRow(`SELECT name FROM mailboxes WHERE id = ?`, id).Scan(&name) //nolint:errcheck // "" is what matters
				return name
			}
			for i := range 30 {
				deliver(nameOf(old), fmt.Sprint("m", i))
			}
			deliver(nameOf(work), "plan")
			e.manager.Poke(e.account.ID)
			e.eventuallyList(nameOf(work), "plan*")
			e.eventually("old", func() string { return fmt.Sprint(len(strings.Fields(e.list(nameOf(old))))) }, "30")
			plan := e.ids("plan")[0]

			e.must(e.manager.RenameFolder(t.Context(), userID, work, nil, "Büro"))
			if nameOf(work) != "Büro" || nameOf(old) != "Büro"+delimiter+`Alt "2026" 100%` {
				t.Errorf("renamed to %q and %q", nameOf(work), nameOf(old))
			}
			if _, err := e.manager.Open(t.Context(), e.locate("m7")); err != nil {
				t.Errorf("a message inside: %v", err)
			}
			e.eventuallyState(Idle)
			e.manager.Poke(e.account.ID)
			deliver(nameOf(work), "more")
			e.eventuallyList(nameOf(work), "more* plan*")
			if e.ids("plan")[0] != plan {
				t.Logf("the server gives other UIDs after a new name")
			}
			_, _, err = e.create(0, strings.Repeat("x", 250))
			t.Logf("a name with 250 characters: %v", err)

			lefts, err := func() (lefts []int, err error) {
				for {
					left, err := e.manager.DeleteFolder(t.Context(), userID, work, false)
					if lefts = append(lefts, left); err != nil || left == 0 || len(lefts) > 10 {
						return lefts, err
					}
				}
			}()
			if err != nil || nameOf(work) != "" || nameOf(old) != "" {
				t.Fatalf("deleting: %v %v, %q", lefts, err, e.folders())
			}
			trash, err := e.cache.RoleTarget(t.Context(), e.account.ID, cache.Trash)
			e.must(err)
			c, err := e.manager.FolderContents(t.Context(), userID, trash.ID)
			if err != nil || c.Messages != 32 {
				t.Fatalf("the trash has %+v, %v", c, err)
			}
			deliver(trash.Name, "late")
			if left, err := e.manager.EmptyFolder(t.Context(), userID, trash.ID, c.UIDValidity, c.UIDNext, false); err != nil || left != 0 {
				t.Errorf("emptying: %d, %v", left, err)
			}
			if got := subjectsIn(e, other, trash.Name); got != "late*" {
				t.Errorf("the trash has %q", got)
			}

			// Junk and back.
			deliver("INBOX", "offer")
			e.manager.SyncNow(userID)
			e.eventuallyList("INBOX", "offer*")
			from := e.mustAct(Request{IDs: e.ids("offer"), Action: Junk})[0]
			e.must(from.Err)
			e.mustAct(Request{IDs: e.ids("offer"), Action: NotJunk})
			if got := subjectsIn(e, other, "INBOX"); got != "offer*" {
				t.Errorf("the inbox has %q", got)
			}
		})
	}
}

func TestAround(t *testing.T) {
	for name, want := range map[string]string{"Work": "", "INBOX.Work": "", "INBOX.Work.Old": "INBOX.Work", "a.b": "a", "a.b.c": "a.b"} {
		if got := around(cache.Folder{Name: name, Delimiter: "."}); got != want {
			t.Errorf("%s is in %q, want %q", name, got, want)
		}
	}
	if got := around(cache.Folder{Name: "a.b"}); got != "" {
		t.Errorf("without folders in folders: %q", got)
	}
}

// TestCreatingTheTrashDuringSync has a sync that asked for the folders a moment before the
// trash was created. It must not take it away again.
func TestCreatingTheTrashDuringSync(t *testing.T) {
	e := newEnvWith(t, imap.CapMove, imap.CapUIDPlus)
	e.deliver("INBOX", "one", "")
	e.start(password)
	e.eventuallyList("INBOX", "one*")
	e.eventuallyState(Idle)
	asked, release := make(chan struct{}), make(chan struct{})
	hold := func() {
		close(asked)
		<-release
	}
	e.afterList.Store(&hold)
	e.manager.Poke(e.account.ID)
	<-asked

	e.mustAct(Request{IDs: e.ids("one"), Action: Trash})
	trash := e.box("Trash")
	close(release)
	for range 20 { // the old answer arrives now
		time.Sleep(5 * time.Millisecond)
		if ids, err := e.cache.FolderIDs(t.Context(), e.account.ID); err != nil || ids["Trash"] != trash {
			t.Fatalf("the trash was %d, and is %d now, %v", trash, ids["Trash"], err)
		}
	}
	e.eventuallyList("Trash", "one*")
}
