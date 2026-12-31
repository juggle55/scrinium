package mailsync

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/imaptest"
)

// eachServer runs a test with everything a server can offer for moving.
func eachServer(t *testing.T, test func(t *testing.T, e *env)) {
	for name, caps := range map[string][]imap.Cap{
		"move and uidplus": {imap.CapMove, imap.CapUIDPlus},
		"move":             {imap.CapMove},
		"uidplus":          {imap.CapUIDPlus},
		"neither":          {},
	} {
		t.Run(name, func(t *testing.T) { test(t, newEnvWith(t, caps...)) })
	}
}

// ids finds cached messages by their subjects.
func (e *env) ids(subjects ...string) (ids []int64) {
	e.t.Helper()
	for _, s := range subjects {
		ids = append(ids, e.locate(s).ID)
	}
	return ids
}

func (e *env) act(r Request) []Result {
	e.t.Helper()
	r.UserID = userID
	results, err := e.manager.Act(context.Background(), r)
	e.must(err)
	return results
}

// mustAct expects every message to succeed.
func (e *env) mustAct(r Request) []Result {
	e.t.Helper()
	results := e.act(r)
	for _, r := range results {
		e.must(r.Err)
	}
	return results
}

func (e *env) box(name string) (id int64) {
	e.t.Helper()
	e.must(e.db.QueryRow(`SELECT id FROM mailboxes WHERE name = ?`, name).Scan(&id))
	return id
}

// onServer lists a folder as another mail program sees it, oldest first.
func (e *env) onServer(mailbox string) string {
	e.t.Helper()
	c := e.client(mailbox)
	defer c.Close()
	return subjectsIn(e, c, mailbox)
}

// subjectsIn opens a folder and lists it. It does not ask c.Mailbox(), because
// go-imap updates that only a moment after Select has returned.
func subjectsIn(e *env, c *imapclient.Client, mailbox string) string {
	e.t.Helper()
	sel, err := c.Select(mailbox, nil).Wait()
	e.must(err)
	if sel.NumMessages == 0 {
		return ""
	}
	list, err := c.Fetch(imap.SeqSet{{Start: 1, Stop: 0}}, &imap.FetchOptions{Envelope: true, Flags: true}).Collect()
	e.must(err)
	var out []string
	for _, m := range list {
		s := m.Envelope.Subject
		if slices.Contains(m.Flags, imap.FlagFlagged) {
			s += "!"
		}
		if !slices.Contains(m.Flags, imap.FlagSeen) {
			s += "*"
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

func (e *env) expect(mailbox, cached, onServer string) {
	e.t.Helper()
	if got := e.list(mailbox); got != cached {
		e.t.Errorf("cached %s = %q, want %q", mailbox, got, cached)
	}
	if got := e.onServer(mailbox); got != onServer {
		e.t.Errorf("%s on the server = %q, want %q", mailbox, got, onServer)
	}
}

func TestFlagActions(t *testing.T) {
	e := newEnv(t)
	for _, s := range []string{"one", "two", "three"} {
		e.deliver("INBOX", s, "")
	}
	e.start(password)
	e.eventuallyList("INBOX", "three* two* one*")
	e.eventuallyState(Idle)

	e.mustAct(Request{Action: Seen, IDs: e.ids("one", "three")})
	e.expect("INBOX", "three two* one", "one two* three")
	e.mustAct(Request{Action: Unseen, IDs: e.ids("one", "two")})
	e.expect("INBOX", "three two* one*", "one* two* three")
	e.mustAct(Request{Action: Flag, IDs: e.ids("two", "three")})
	e.expect("INBOX", "three two* one*", "one* two!* three!")
	e.mustAct(Request{Action: Unflag, IDs: e.ids("two")})
	e.expect("INBOX", "three two* one*", "one* two* three!")
	var flagged string
	e.must(e.db.QueryRow(`SELECT group_concat(subject) FROM messages WHERE flagged`).Scan(&flagged))
	if flagged != "three" {
		t.Errorf("flagged = %s", flagged)
	}
}

func TestMoveAndUndo(t *testing.T) {
	eachServer(t, func(t *testing.T, e *env) {
		e.must(e.user.Create("Archive", nil))
		e.deliver("Archive", "old", "")
		for _, s := range []string{"one", "two", "three"} {
			e.deliver("INBOX", s, "")
		}
		e.start(password)
		e.eventuallyList("INBOX", "three* two* one*")
		e.eventuallyList("Archive", "old*")
		e.eventuallyState(Idle)

		inbox, ids := e.box("INBOX"), e.ids("one", "three")
		results := e.mustAct(Request{Action: Archive, IDs: ids})
		e.expect("INBOX", "two*", "two*")
		e.expect("Archive", "three* one* old*", "old* one* three*")
		for i, r := range results {
			if r.ID != ids[i] || r.MovedFrom != inbox {
				t.Errorf("result %+v", r)
			}
		}
		if now := e.ids("one", "three"); !slices.Equal(now, ids) {
			t.Errorf("ids changed from %v to %v", ids, now)
		}
		// The ids still lead to the right messages.
		for _, s := range []string{"one", "three"} {
			m, err := e.manager.Open(context.Background(), e.locate(s))
			e.must(err)
			if m.Subject != s {
				t.Errorf("%s is now %s", s, m.Subject)
			}
		}

		e.mustAct(Request{Action: Move, MailboxID: inbox, IDs: ids})
		e.expect("INBOX", "three* one* two*", "two* one* three*")
		e.expect("Archive", "old*", "old*")

		// Nothing changes when the worker looks again.
		e.manager.Refresh(e.account.ID)
		e.eventuallyState(Idle)
		time.Sleep(250 * time.Millisecond)
		e.expect("INBOX", "three* one* two*", "two* one* three*")
		if now := e.ids("one", "three"); !slices.Equal(now, ids) {
			t.Errorf("ids changed from %v to %v", ids, now)
		}
	})
}

func TestTrashAndDelete(t *testing.T) {
	eachServer(t, func(t *testing.T, e *env) {
		for _, s := range []string{"one", "two", "three"} {
			e.deliver("INBOX", s, "")
		}
		e.start(password)
		e.eventuallyList("INBOX", "three* two* one*")
		e.eventuallyState(Idle)

		if r := e.act(Request{Action: Delete, IDs: e.ids("one")}); !errors.Is(r[0].Err, ErrNotInTrash) {
			t.Errorf("deleted outside the trash: %+v", r)
		}
		e.mustAct(Request{Action: Trash, IDs: e.ids("one", "two")}) // creates the folder
		e.expect("INBOX", "three*", "three*")
		e.expect("Trash", "two* one*", "one* two*")

		e.mustAct(Request{Action: Trash, IDs: e.ids("one")}) // is there already
		ids := e.ids("one")
		e.mustAct(Request{Action: Delete, IDs: ids})
		e.expect("Trash", "two*", "two*")
		if r := e.act(Request{Action: Delete, IDs: ids}); !errors.Is(r[0].Err, ErrGone) {
			t.Errorf("deleted twice: %+v", r)
		}
	})
}

func TestJunk(t *testing.T) {
	e := newEnv(t)
	for _, s := range []string{"one", "two"} {
		e.deliver("INBOX", s, "")
	}
	e.start(password)
	e.eventuallyList("INBOX", "two* one*")
	e.eventuallyState(Idle)

	inbox, id := e.box("INBOX"), e.ids("one")
	r := e.mustAct(Request{Action: Junk, IDs: id}) // creates the folder
	e.expect("INBOX", "two*", "two*")
	e.expect("Junk", "one*", "one*")
	if r[0].MovedFrom != inbox {
		t.Errorf("cannot be undone: %+v", r)
	}
	if r = e.mustAct(Request{Action: Junk, IDs: id}); r[0].MovedFrom != 0 { // is there already
		t.Errorf("moved again: %+v", r)
	}
	e.mustAct(Request{Action: Move, IDs: id, MailboxID: inbox})
	e.expect("INBOX", "one* two*", "two* one*")
}

// A plain EXPUNGE also removes what another program marked as deleted.
func TestOthersMarkedAsDeleted(t *testing.T) {
	e := newEnvWith(t)
	e.must(e.user.Create("Archive", nil))
	for _, s := range []string{"one", "two", "three"} {
		e.deliver("INBOX", s, "")
	}
	e.start(password)
	e.eventuallyList("INBOX", "three* two* one*")
	e.eventuallyState(Idle)
	other := e.client("INBOX")
	e.must(other.Store(imap.UIDSetNum(2), &imap.StoreFlags{Op: imap.StoreFlagsAdd, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close())

	var others *ErrOthersDeleted
	if r := e.act(Request{Action: Archive, IDs: e.ids("one")}); !errors.As(r[0].Err, &others) || others.Count != 1 {
		t.Fatalf("not asked: %+v", r)
	}
	e.expect("INBOX", "three* two* one*", "one* two* three*")
	e.expect("Archive", "", "")
	e.mustAct(Request{Action: Archive, IDs: e.ids("one"), AllowExpunge: true})
	e.expect("Archive", "one*", "one*")
	e.eventuallyList("INBOX", "three*")
}

func TestFailedActionsChangeNothing(t *testing.T) {
	eachServer(t, func(t *testing.T, e *env) {
		e.must(e.user.Create("Archive", nil))
		e.deliver("INBOX", "one", "")
		e.manager.opts.Poll = time.Hour
		e.start(password)
		e.eventuallyList("INBOX", "one*")
		e.eventuallyState(Idle)
		ids := e.ids("one")
		e.must(e.user.Delete("Archive")) // which Scrinium does not know yet

		var refused *imap.Error
		if r := e.act(Request{Action: Archive, IDs: ids}); !errors.As(r[0].Err, &refused) || r[0].MovedFrom != 0 {
			t.Errorf("got %+v", r)
		}
		e.expect("INBOX", "one*", "one*")

		e.must(e.srv.Close())
		for _, a := range []Action{Seen, Flag, Archive} {
			if r := e.act(Request{Action: a, IDs: ids}); r[0].Err == nil {
				t.Errorf("%s worked without a server", a)
			}
		}
		if got := e.list("INBOX"); got != "one*" {
			t.Errorf("cache = %s", got)
		}
	})
}

func TestActionsOnMissingMessages(t *testing.T) {
	e := newEnvWith(t, imap.CapMove, imap.CapUIDPlus)
	e.must(e.user.Create("Archive", nil))
	e.deliver("INBOX", "one", "")
	e.deliver("INBOX", "two", "")
	e.manager.opts.Poll = time.Hour
	e.start(password)
	e.eventuallyList("INBOX", "two* one*")
	e.eventuallyState(Idle)
	ids := append(e.ids("one", "two"), 999)
	_, err := e.db.Exec(`UPDATE messages SET uid = 77 WHERE subject = 'one'`)
	e.must(err)
	r := e.act(Request{Action: Archive, IDs: ids})
	if !errors.Is(r[0].Err, ErrGone) || r[1].Err != nil || !errors.Is(r[2].Err, ErrGone) {
		t.Errorf("got %+v", r)
	}
	if got := e.list("Archive"); got != "two*" {
		t.Errorf("archive = %s", got)
	}
	// Someone else's messages and folders do not exist.
	if r, err := e.manager.Act(t.Context(), Request{UserID: 2, Action: Seen, IDs: ids}); err != nil || !errors.Is(r[1].Err, ErrGone) {
		t.Errorf("another user: %+v %v", r, err)
	}
	if _, err := e.manager.Act(t.Context(), Request{UserID: 2, Action: Move, MailboxID: e.box("INBOX"), IDs: ids}); !errors.Is(err, cache.ErrNoFolder) {
		t.Errorf("another user's folder: %v", err)
	}
}

func TestPickArchive(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	e.must(e.user.Create("Keep", nil))
	e.deliver("INBOX", "one", "")
	e.start(password)
	e.eventuallyList("INBOX", "one*")
	e.eventuallyState(Idle)
	if r := e.act(Request{Action: Archive, IDs: e.ids("one")}); !errors.Is(r[0].Err, ErrNoArchive) {
		t.Fatalf("got %+v", r)
	}
	e.must(e.manager.SetArchive(ctx, userID, e.account.ID, e.box("Keep")))
	e.mustAct(Request{Action: Archive, IDs: e.ids("one")})
	e.expect("Keep", "one*", "one*")

	// It stays that way, even if a folder with a better name appears.
	e.must(e.user.Create("Archive", nil))
	roles := func() (s string) {
		e.must(e.db.QueryRow(`SELECT group_concat(name || '=' || COALESCE(role, ''), ' ') FROM (SELECT * FROM mailboxes ORDER BY name)`).Scan(&s))
		return s
	}
	e.eventually("roles", roles, "Archive= INBOX=inbox Keep=archive")
	// Unless it is gone.
	e.must(e.user.Delete("Keep"))
	e.eventually("roles", roles, "Archive=archive INBOX=inbox")

	e.must(e.user.Delete("Archive"))
	e.eventually("roles", roles, "INBOX=inbox")
	e.must(e.manager.CreateArchive(ctx, userID, e.account.ID))
	e.eventually("roles", roles, "Archive=archive INBOX=inbox")
}

func TestAllMailIsTheArchiveOfGmail(t *testing.T) {
	list := []*imap.ListData{{Mailbox: "INBOX"}, {Mailbox: "[Gmail]/All Mail", Attrs: []imap.MailboxAttr{imap.MailboxAttrAll}}}
	folders := toFolders(list)
	if folders[1].Role != "" {
		t.Error("only Gmail allows moving messages there")
	}
	useAllMail(folders, list)
	if folders[1].Role != cache.Archive {
		t.Errorf("got %+v", folders)
	}
}

func TestActionsOnRealServers(t *testing.T) {
	imaptest.EachServer(t, "act", func(t *testing.T, s imaptest.Server) {
		e := newEnv(t)
		c, err := imapclient.DialInsecure(s.Addr, nil)
		e.must(err)
		defer c.Close()
		e.must(c.Login(s.User, s.Password).Wait())
		for i := range 4 {
			body := fmt.Sprintf("From: bob@x.test\r\nMessage-ID: <%d@x.test>\r\nSubject: m%d\r\n\r\nHello\r\n", i, i)
			cmd := c.Append("INBOX", int64(len(body)), nil)
			_, err := cmd.Write([]byte(body))
			e.must(err)
			e.must(cmd.Close())
			_, err = cmd.Wait()
			e.must(err)
		}
		e.addr.Port = s.Port
		e.startAs(s.User, s.Password)
		e.eventuallyList("INBOX", "m3* m2* m1* m0*")
		e.eventuallyState(Idle)
		server := func(mailbox, want string) {
			t.Helper()
			if got := subjectsIn(e, c, mailbox); got != want {
				t.Errorf("%s = %q, want %q", mailbox, got, want)
			}
		}

		all, inbox := e.ids("m0", "m1", "m2", "m3"), e.box("INBOX")
		e.mustAct(Request{Action: Flag, IDs: all[:2]})
		e.mustAct(Request{Action: Seen, IDs: all[1:3]})
		server("INBOX", "m0!* m1! m2 m3*")
		// Tags are kept with the message, wherever it goes.
		tagged := func(want string) {
			t.Helper()
			ids, err := e.cache.TaggedWith(context.Background(), userID, "b&apw-ro")
			e.must(err)
			_, err = c.Select("INBOX", nil).Wait()
			e.must(err)
			found, err := c.UIDSearch(&imap.SearchCriteria{Flag: []imap.Flag{"b&apw-ro"}}, nil).Wait()
			e.must(err)
			if got := fmt.Sprint(ids, len(found.AllUIDs())); got != want {
				t.Errorf("tagged: %s, want %s", got, want)
			}
		}
		e.mustAct(Request{Action: Tag, Keyword: "b&apw-ro", IDs: []int64{all[0], all[2]}})
		tagged(fmt.Sprint(sorted(all[0], all[2]), 2))
		e.mustAct(Request{Action: Untag, Keyword: "b&apw-ro", IDs: all[1:3]})
		tagged(fmt.Sprint(sorted(all[0]), 1))
		for _, r := range e.mustAct(Request{Action: Trash, IDs: []int64{all[0], all[1], all[3]}}) {
			if r.MovedFrom != inbox {
				t.Errorf("cannot be undone: %+v", r)
			}
		}
		server("INBOX", "m2")
		server("Trash", "m0!* m1! m3*")
		e.mustAct(Request{Action: Delete, IDs: all[1:2]})
		server("Trash", "m0!* m3*")
		e.mustAct(Request{Action: Move, MailboxID: inbox, IDs: []int64{all[0], all[3]}})
		server("INBOX", "m2 m0!* m3*")
		tagged(fmt.Sprint(sorted(all[0]), 1)) // it was in the trash meanwhile
		e.must(e.manager.CreateArchive(context.Background(), userID, e.account.ID))
		e.mustAct(Request{Action: Archive, IDs: all[2:3]})
		server("Archive", "m2")
		e.eventuallyList("INBOX", "m3* m0*")
		if got := e.ids("m0", "m2", "m3"); !slices.Equal(got, []int64{all[0], all[2], all[3]}) {
			t.Errorf("ids changed: %v, before %v", got, all)
		}
	})
}

func sorted(ids ...int64) []int64 {
	slices.Sort(ids)
	return ids
}

// Some servers accept a keyword, and do not keep it.
func TestTagsWhereNoneAreKept(t *testing.T) {
	for _, c := range []struct {
		keeps []imap.Flag
		want  error
	}{
		{[]imap.Flag{imap.FlagSeen, imap.FlagWildcard}, nil},
		{[]imap.Flag{imap.FlagSeen, "Tax"}, nil},
		{[]imap.Flag{imap.FlagSeen}, ErrNoKeywords},
	} {
		conn := openConn{keeps: c.keeps}
		a := action{Request: Request{Action: Tag, Keyword: "tax"}}
		if _, err := a.flag(&conn); !errors.Is(err, c.want) {
			t.Errorf("%v: %v", c.keeps, err)
		}
		a.Action = Untag
		if _, err := a.flag(&conn); err != nil {
			t.Errorf("%v: %v", c.keeps, err)
		}
	}
}

func TestLookup(t *testing.T) {
	e := newEnv(t)
	e.must(e.user.Create("Archive", nil))
	for _, s := range []string{"one", "two", "twice", "twice"} {
		e.deliver("Archive", s, "")
	}
	e.start(password)
	e.eventuallyList("Archive", "twice* twice* two* one*")
	list := []cache.Location{{ID: 1, MessageID: "one@test"}, {ID: 2, MessageID: "two@test"}, {ID: 3, MessageID: "twice@test"}, {ID: 4}}
	for _, test := range []struct {
		name string
		dest []imap.UID
		want string
	}{
		{"by Message-ID", nil, "map[1:1 2:2]"},
		{"as the server says", []imap.UID{1, 2, 3, 4}, "map[1:1 2:2 3:3]"},
		{"mixed up", []imap.UID{2, 1, 3, 4}, "map[3:3]"},
	} {
		conn := e.manager.opener.account(e.account.ID)
		e.must(conn.do(t.Context(), cache.Location{}, func(*imapclient.Client) error {
			_, uids, err := lookup(conn, "Archive", list, test.dest)
			if got := fmt.Sprint(uids); got != test.want {
				t.Errorf("%s: got %s, want %s", test.name, got, test.want)
			}
			return err
		}))
	}
}

// TestMoveWhileAFolderIsMade is about the end of making a folder: the cache has it already, and the
// connections of the account end once more. Who moves a message at that moment waits, instead of
// using a connection that is about to end.
func TestMoveWhileAFolderIsMade(t *testing.T) {
	e := newEnv(t)
	e.deliver("INBOX", "one", "")
	e.deliver("INBOX", "two", "")
	e.start(password)
	e.eventuallyList("INBOX", "two* one*")
	e.mustAct(Request{IDs: e.ids("one"), Action: Trash}) // makes the folder

	made, end := make(chan struct{}), make(chan struct{})
	var all sync.WaitGroup
	all.Go(func() {
		e.manager.hold(e.account.ID, func() error { //nolint:errcheck // there is none
			close(made)
			<-end
			return nil
		})
	})
	<-made
	moved := make(chan []Result, 1)
	all.Go(func() { moved <- e.act(Request{IDs: e.ids("two"), Action: Trash}) })
	select {
	case <-moved:
		t.Error("it did not wait")
	case <-time.After(200 * time.Millisecond):
	}
	close(end)
	all.Wait()
	select {
	case results := <-moved:
		if results[0].Err != nil {
			t.Error(results[0].Err)
		}
	default:
	}
}
