package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/calendar"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/imaptest"
	"github.com/juggle55/scrinium/internal/mail/send"
	"github.com/juggle55/scrinium/internal/shares"
)

func mailWith(subject string) string {
	return fmt.Sprintf("From: anna@x.test\nTo: alice@example.test, team@x.test\nSubject: %s\nMessage-ID: <%s@x.test>\n\nText of %s", subject, subject, subject)
}

func (s *accountServer) received(who *http.Cookie) []shares.Received {
	s.t.Helper()
	return decode[[]shares.Received](s.t, s.call(who, "GET", "/api/v1/shared", "", 200))
}

// choose changes the only share of bob.
func (s *accountServer) choose(body string) {
	s.t.Helper()
	s.call(s.bob, "PATCH", fmt.Sprint("/api/v1/shared/", s.received(s.bob)[0].ID), body, 204)
}

func (s *accountServer) folders(who *http.Cookie) map[string]cache.Mailbox {
	s.t.Helper()
	out := map[string]cache.Mailbox{}
	for _, b := range decode[[]cache.Mailbox](s.t, s.call(who, "GET", "/api/v1/mailboxes", "", 200)) {
		out[b.Name] = b
	}
	return out
}

func (s *accountServer) act(who *http.Cookie, action string, mailbox int64, ids ...int64) []actionResult {
	s.t.Helper()
	list := strings.ReplaceAll(fmt.Sprint(ids), " ", ",")
	return decode[actionResults](s.t, s.call(who, "POST", "/api/v1/messages/actions", fmt.Sprintf(`{"ids":%s,"action":%q,"mailboxId":%d}`, list, action, mailbox), 200)).Results
}

// entries is the log as the owner sees it, the oldest first.
func (s *accountServer) entries(path string) string {
	s.t.Helper()
	var out []string
	for _, e := range decode[sharing](s.t, s.call(s.alice, "GET", path, "", 200)).Log {
		out = append([]string{fmt.Sprintf("%s %d in %s", e.Action, e.Count, e.Name)}, out...)
	}
	return strings.Join(out, ", ")
}

// TestReadingSharedMailChangesNothing records what the server is asked for.
func TestReadingSharedMailChangesNothing(t *testing.T) {
	t.Parallel()
	var log *imaptest.Log
	s, ids := openServerThrough(t, nil, func(addr string) int {
		log = imaptest.Record(t, addr)
		return log.Port
	}, withParts, mailWith("two")+strings.Repeat(" and more", 100)+" needle")
	s.shareInbox(shares.Mailbox, shares.Read)
	inbox := s.folders(s.bob)["INBOX"]
	if !inbox.Shared || !inbox.OnlyRead || inbox.Unread != 2 || len(s.folders(s.bob)) != 1 {
		t.Errorf("bob's folders: %+v", s.folders(s.bob))
	}
	for _, id := range ids {
		path := fmt.Sprint("/api/v1/messages/", id)
		s.call(s.bob, "GET", path, "", 200)
		s.call(s.bob, "GET", path+"/source", "", 200)
		s.call(s.bob, "GET", path+"/conversation", "", 200)
		s.call(s.bob, "POST", path+"/opened", "", 204)
	}
	part := decode[messageResponse](t, s.call(s.bob, "GET", fmt.Sprint("/api/v1/messages/", ids[0]), "", 200)).Attachments[0].ID
	s.call(s.bob, "GET", fmt.Sprintf("/api/v1/messages/%d/parts/%s", ids[0], part), "", 200)
	if got := s.textHits(s.bob, "needle", 0); got != fmt.Sprint([]int64{ids[1]}) {
		t.Errorf("found in texts: %s", got)
	}
	for _, action := range []string{"flag", "trash", "archive", "junk"} {
		if r := s.act(s.bob, action, 0, ids[0])[0]; r.OK || r.Error[0].Code != "onlyReading" {
			t.Errorf("%s: %+v", action, r)
		}
	}
	if n := s.folders(s.bob)["INBOX"].Unread; n != 0 {
		t.Errorf("bob has %d unread", n)
	}
	if n := s.folders(s.alice)["INBOX"].Unread; n != 2 {
		t.Errorf("alice has %d unread", n)
	}
	for _, c := range log.Commands() {
		// SELECT alone changes no flags. The account of alice is not read-only.
		if !imaptest.Harmless(c) && !strings.HasPrefix(c, "SELECT ") || strings.Contains(strings.ReplaceAll(c, "BODY.PEEK[", ""), "BODY[") {
			t.Errorf("the server was asked for %s", c)
		}
	}
	if len(s.entries(fmt.Sprintf("/api/v1/shares/mailbox/%d", inbox.ID))) != 0 {
		t.Error("reading is in the log")
	}
}

// textHits lets the server search texts, and returns the ids.
func (s *accountServer) textHits(who *http.Cookie, query string, mailbox int64) string {
	s.t.Helper()
	body := s.call(who, "POST", "/api/v1/search/texts", fmt.Sprintf(`{"query":%q,"mailboxId":%d}`, query, mailbox), 200).Body.String()
	var ids []int64
	for _, line := range strings.Split(strings.TrimSpace(body), "\n") {
		var x textLine
		if err := json.Unmarshal([]byte(line), &x); err != nil {
			s.t.Fatalf("%s: %v", line, err)
		}
		if x.Error != nil {
			return x.Error[0].Code
		}
		ids = append(ids, x.IDs...)
	}
	return fmt.Sprint(ids)
}

// TestUndoInASharedFolder moves messages where bob cannot follow them.
func TestUndoInASharedFolder(t *testing.T) {
	t.Parallel()
	s, ids := openServer(t, mailWith("one"), mailWith("two"), mailWith("three"))
	carol := s.addUser("carol")
	path := s.shareInbox(shares.Mailbox, shares.Write)
	inbox := s.folders(s.bob)["INBOX"].ID
	s.call(s.alice, "PUT", path+"/3", `{"permission":"write"}`, 204)
	gone := func(who *http.Cookie, action string, mailbox, id int64) {
		t.Helper()
		if r := s.act(who, action, mailbox, id)[0]; r.OK || r.Error[0].Code != "gone" {
			t.Errorf("%s: %+v", action, r)
		}
	}

	for _, action := range []string{"trash", "junk"} {
		if r := s.act(s.bob, action, 0, ids[0], ids[1]); !r[0].OK || !r[1].OK || r[0].MovedFrom != inbox {
			t.Fatalf("%s: %+v", action, r)
		}
		if n := len(s.folders(s.bob)); n != 1 {
			t.Errorf("%s: bob has %d folders", action, n)
		}
		s.call(s.bob, "GET", fmt.Sprint("/api/v1/messages/", ids[0]), "", 404)
		gone(s.bob, "flag", 0, ids[0]) // nothing but the way back
		gone(carol, "move", inbox, ids[0])
		for _, r := range s.act(s.bob, "move", inbox, ids[0], ids[1]) {
			if !r.OK {
				t.Errorf("%s: undo: %+v", action, r)
			}
		}
		gone(s.bob, "move", inbox, 999)
		s.call(s.bob, "GET", fmt.Sprint("/api/v1/messages/", ids[0]), "", 200)
	}
	want := "trash 2 in INBOX, restore 2 in INBOX, junk 2 in INBOX, restore 2 in INBOX"
	if got := s.entries(path); got != want {
		t.Errorf("log: %s", got)
	}

	// Not once alice has decided something else.
	s.act(s.bob, "trash", 0, ids[0])
	s.act(s.alice, "move", s.folders(s.alice)["Junk"].ID, ids[0])
	gone(s.bob, "move", inbox, ids[0])
	// Nor when the share has ended, or allows only reading.
	s.act(s.bob, "trash", 0, ids[1])
	s.call(s.alice, "PUT", path+"/2", `{"permission":"read"}`, 204)
	undo := fmt.Sprintf(`{"ids":[%d],"action":"move","mailboxId":%d}`, ids[1], inbox)
	s.call(s.bob, "POST", "/api/v1/messages/actions", undo, 403)
	s.call(s.alice, "DELETE", path+"/2", "", 204)
	s.call(s.bob, "POST", "/api/v1/messages/actions", undo, 404)

	// Only the owner chooses an archive, and a folder that bob does not have is no target.
	s.shareInbox(shares.Mailbox, shares.Write)
	if r := s.act(s.bob, "archive", 0, ids[2])[0]; r.OK || r.Code != "" || r.Error[0].Code != "ownerHasNoArchive" {
		t.Errorf("archive: %+v", r)
	}
	s.call(s.bob, "POST", "/api/v1/messages/actions", fmt.Sprintf(`{"ids":[%d],"action":"move","mailboxId":%d}`, ids[2], s.folders(s.alice)["Trash"].ID), 404)
	s.call(s.alice, "PUT", fmt.Sprintf("/api/v1/accounts/%d/archive", s.inbox()[0].AccountID), `{}`, 204)
	if r := s.act(s.bob, "archive", 0, ids[2])[0]; !r.OK {
		t.Errorf("archive: %+v", r)
	}
	if r := s.act(s.bob, "move", inbox, ids[2])[0]; !r.OK {
		t.Errorf("back from the archive: %+v", r)
	}

	// Deleting for good needs the trash.
	if r := s.act(s.bob, "delete", 0, ids[2])[0]; r.OK || r.Error[0].Code != "notInTrash" {
		t.Errorf("delete: %+v", r)
	}
	account := s.inbox()[0].AccountID
	s.act(s.bob, "trash", 0, ids[2])
	gone(s.bob, "delete", 0, ids[2])
	s.call(s.alice, "PUT", fmt.Sprintf("/api/v1/shares/account/%d/2", account), `{"permission":"write"}`, 204)
	if r := s.act(s.bob, "delete", 0, ids[2])[0]; !r.OK {
		t.Errorf("delete with the whole account: %+v", r)
	}
}

// TestUnreadAgainAfterMoreIsAllowed is about what bob has read before he could write.
func TestUnreadAgainAfterMoreIsAllowed(t *testing.T) {
	t.Parallel()
	s, ids := openServer(t, mailWith("one"))
	s.shareInbox(shares.Mailbox, shares.Read)
	s.call(s.bob, "POST", fmt.Sprintf("/api/v1/messages/%d/opened", ids[0]), "", 204)
	s.shareInbox(shares.Mailbox, shares.Write)
	if n := s.folders(s.bob)["INBOX"].Unread; n != 0 {
		t.Errorf("%d unread", n)
	}
	if r := s.act(s.bob, "unseen", 0, ids[0])[0]; !r.OK {
		t.Errorf("%+v", r)
	}
	if n := s.folders(s.bob)["INBOX"].Unread; n != 1 {
		t.Errorf("%d unread after marking it as unread", n)
	}
}

// TestSharedMailAmongOnesOwn is about the switches for all inboxes, and about hiding.
func TestSharedMailAmongOnesOwn(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	first, inbox := s.addMail(s.alice, "alice", 3)
	s.addMail(s.bob, "bob", 2)
	const all, starred = "/api/v1/views/inbox?account=0", "/api/v1/views/starred?account=0"
	if _, err := s.db.Exec(`UPDATE messages SET flagged = 1`); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/v1/shares/account/%d/2", first)
	s.call(s.alice, "PUT", path, `{"permission":"read"}`, 204)
	search := func() int {
		t.Helper()
		return len(decode[cache.Page](t, s.call(s.bob, "POST", "/api/v1/search", `{"query":"alice"}`, 200)).Messages)
	}
	unread := func() int {
		t.Helper()
		return decode[[]cache.ViewSummary](t, s.call(s.bob, "GET", "/api/v1/views", "", 200))[0].Unread
	}
	check := func(what string, inInbox, found, folders int) {
		t.Helper()
		if n := len(s.subjects(s.bob, all)); n != 2+inInbox {
			t.Errorf("%s: %d among all inboxes", what, n)
		}
		// Every third is read, beginning with the first.
		if n := unread(); n != 1+inInbox*2/3 {
			t.Errorf("%s: %d unread", what, n)
		}
		if n := len(s.subjects(s.bob, starred)); n != 2 {
			t.Errorf("%s: %d starred", what, n)
		}
		if n := search(); n != found {
			t.Errorf("%s: %d found", what, n)
		}
		n := 0
		for _, b := range decode[[]cache.Mailbox](t, s.call(s.bob, "GET", "/api/v1/mailboxes", "", 200)) {
			if b.Shared {
				n++
			}
		}
		if n != folders {
			t.Errorf("%s: %d shared folders", what, n)
		}
	}
	check("at first", 0, 3, 2)
	s.choose(`{"inInbox":true}`)
	check("among all inboxes", 3, 3, 2)
	// A folder that is also shared alone is there once.
	s.call(s.alice, "PUT", fmt.Sprintf("/api/v1/shares/mailbox/%d/2", inbox), `{"permission":"write"}`, 204)
	if _, err := s.db.Exec(`UPDATE shares SET in_inbox = 1`); err != nil {
		t.Fatal(err)
	}
	check("shared twice", 3, 3, 2)
	s.call(s.alice, "DELETE", fmt.Sprintf("/api/v1/shares/mailbox/%d/2", inbox), "", 204)
	s.choose(`{"hidden":true}`)
	if r := s.received(s.bob)[0]; !r.Hidden || !r.InInbox || !r.HasInbox || r.AccountID != first || r.MailboxID != 0 {
		t.Errorf("%+v", r)
	}
	check("hidden", 0, 0, 0)
	s.choose(`{"hidden":false}`)
	s.call(s.alice, "PATCH", fmt.Sprint("/api/v1/accounts/", first), `{"enabled":false}`, 200)
	check("paused", 0, 0, 2)
	if r := s.received(s.bob)[0]; r.State != shares.Paused {
		t.Errorf("%+v", r)
	}
	s.call(s.alice, "PATCH", fmt.Sprint("/api/v1/accounts/", first), `{"enabled":true}`, 200)
	s.call(s.alice, "PUT", "/api/v1/admin/users/2/locked", `{"locked":true}`, 204)
	s.call(s.alice, "PUT", "/api/v1/admin/users/2/locked", `{"locked":false}`, 204)
	s.bob = s.login("bob")
	s.call(s.alice, "DELETE", path, "", 204)
	check("ended", 0, 0, 0)
	s.call(s.bob, "GET", fmt.Sprint("/api/v1/messages?mailbox=", inbox), "", 404)
}

// TestAnsweringSharedMail is about whose name is on what bob writes.
func TestAnsweringSharedMail(t *testing.T) {
	t.Parallel()
	const invitation = "From: anna@x.test\nTo: alice@example.test\nSubject: Party\nMessage-ID: <p@x.test>\nContent-Type: text/calendar; method=REQUEST\n\n" +
		"BEGIN:VCALENDAR\nVERSION:2.0\nPRODID:x\nMETHOD:REQUEST\nBEGIN:VEVENT\nUID:p1\nDTSTAMP:20260101T000000Z\nDTSTART:20300101T100000Z\nDTEND:20300101T110000Z\nSUMMARY:Party\n" +
		"ORGANIZER:mailto:anna@x.test\nATTENDEE:mailto:alice@example.test\nEND:VEVENT\nEND:VCALENDAR\n"
	s, ids := openServer(t, mailWith("one"), invitation)
	s.shareInbox(shares.Account, shares.Write)
	s.call(s.bob, "POST", "/api/v1/accounts", strings.Replace(strings.Replace(newAccount, "alice@example.com", "bob@example.com", 1), "alice@example.test", "bob@example.test", 1), 201)
	bobs := decode[[]accounts.Account](t, s.call(s.bob, "GET", "/api/v1/accounts", "", 200))
	if len(bobs) != 1 {
		t.Fatalf("a shared account is not bob's: %+v", bobs)
	}
	for _, mode := range []string{"reply", "replyAll", "forward"} {
		d := decode[send.Draft](t, s.call(s.bob, "POST", "/api/v1/drafts", fmt.Sprintf(`{"mode":%q,"messageId":%d}`, mode, ids[0]), 201))
		if d.AccountID != bobs[0].ID || d.SenderID != bobs[0].Mail.Senders[0].ID {
			t.Errorf("%s: %+v", mode, d)
		}
		if mode == "replyAll" && !strings.Contains(d.To+d.Cc, "alice@example.test") {
			t.Errorf("alice hears nothing of it: %+v", d)
		}
	}
	for _, d := range decode[[]struct{ ID int64 }](t, s.call(s.alice, "GET", "/api/v1/drafts", "", 200)) {
		t.Errorf("alice has a draft: %+v", d)
	}

	path := fmt.Sprintf("/api/v1/messages/%d/invitation", ids[1])
	v := decode[calendar.Invitation](t, s.call(s.bob, "GET", path+inZone, "", 200))
	if v.State != calendar.InvitationShared || v.Event == nil || v.Event.Title != "Party" || v.CanAnswer || v.Mine != nil || v.SenderID != 0 {
		t.Errorf("%+v", v)
	}
	s.call(s.bob, "POST", path+inZone, `{"decision":"accept"}`, 403)
}

// TestTroubleOfTheOwner says to others only that there is some.
func TestTroubleOfTheOwner(t *testing.T) {
	logged := captureLog(t)
	s, ids := openServer(t, mailWith("one"))
	s.shareInbox(shares.Account, shares.Write)
	account := s.received(s.bob)[0].AccountID
	s.call(s.alice, "PATCH", fmt.Sprint("/api/v1/accounts/", account), `{"password":"wrong"}`, 200)
	for deadline := time.Now().Add(10 * time.Second); s.received(s.bob)[0].State != shares.Stopped; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%+v", s.received(s.bob))
		}
	}
	one := fmt.Sprint("/api/v1/messages/", ids[0])
	for what, got := range map[string]string{
		"open":    s.call(s.bob, "GET", one, "", 502).Body.String(),
		"source":  s.call(s.bob, "GET", one+"/source", "", 502).Body.String(),
		"opened":  s.call(s.bob, "POST", one+"/opened", "", 502).Body.String(),
		"flag":    s.act(s.bob, "flag", 0, ids[0])[0].Error[0].Code,
		"texts":   s.textHits(s.bob, "Text", 0),
		"account": fmt.Sprintf("%+v", s.received(s.bob)) + "ownerHasToConnect",
	} {
		if !strings.Contains(got, "ownerHasToConnect") || strings.Contains(got, "127.0.0.1") || strings.Contains(got, "Login") {
			t.Errorf("%s: %s", what, got)
		}
	}
	if got := logged.String(); !strings.Contains(got, "something shared does not work") {
		t.Errorf("the log says nothing about the cause: %s", got)
	}
	if got := s.call(s.alice, "GET", one, "", 502).Body.String(); strings.Contains(got, "ownerHasToConnect") {
		t.Errorf("alice needs to know more: %s", got)
	}
}

// captureLog returns what is logged during a test.
func captureLog(t *testing.T) *lockedBuffer {
	t.Helper()
	b, before := &lockedBuffer{}, slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(b, nil)))
	t.Cleanup(func() { slog.SetDefault(before) })
	return b
}

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// TestTheLogIsAnnouncedAlone keeps the browsers of the owner from loading everything again
// for each change of someone else.
func TestTheLogIsAnnouncedAlone(t *testing.T) {
	t.Parallel()
	s, ids := openServer(t, mailWith("one"))
	s.shareInbox(shares.Mailbox, shares.Write)
	ofAlice, cancel := s.opts.Events.Subscribe(1)
	defer cancel()
	s.act(s.bob, "flag", 0, ids[0])
	seen := map[events.Type]int{}
	for deadline := time.After(20 * time.Second); seen[events.TypeShareLogged] == 0; {
		select {
		case e := <-ofAlice:
			seen[e.Type]++
		case <-deadline:
			t.Fatalf("got %v", seen)
		}
	}
	if seen[events.TypeSharesChanged] != 0 || seen[events.TypeMailboxChanged] == 0 {
		t.Errorf("got %v", seen)
	}
}

// TestOthersDoNotRemoveWhatIsOnlyMarked has a server that can only remove everything at once that is
// marked as deleted. The owner can agree to that, and nobody else.
func TestOthersDoNotRemoveWhatIsOnlyMarked(t *testing.T) {
	t.Parallel()
	var addr string
	s, ids := openServerThrough(t, imap.CapSet{imap.CapIMAP4rev1: {}}, func(a string) int {
		addr = a
		_, port, _ := net.SplitHostPort(a)
		n, _ := strconv.Atoi(port)
		return n
	}, mailWith("one"), mailWith("two"))
	s.shareInbox(shares.Mailbox, shares.Write)
	other, err := imapclient.DialInsecure(addr, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if err := errors.Join(other.Login("alice", mailPassword).Wait(), func() error { _, err := other.Select("INBOX", nil).Wait(); return err }(),
		other.Store(imap.UIDSetNum(2), &imap.StoreFlags{Op: imap.StoreFlagsAdd, Flags: []imap.Flag{imap.FlagDeleted}}, nil).Close()); err != nil {
		t.Fatal(err)
	}
	trash := func(who *http.Cookie) actionResult {
		t.Helper()
		return decode[actionResults](t, s.call(who, "POST", "/api/v1/messages/actions", fmt.Sprintf(`{"ids":[%d],"action":"trash","allowExpunge":true}`, ids[0]), 200)).Results[0]
	}
	if r := trash(s.bob); r.OK || r.Code != "" || r.Error[0].Code != "ownerHasDeleted" {
		t.Errorf("bob: %+v", r)
	}
	if data, err := other.Select("INBOX", nil).Wait(); err != nil || data.NumMessages != 2 {
		t.Errorf("%+v, %v", data, err)
	}
	if r := trash(s.alice); !r.OK {
		t.Errorf("alice: %+v", r)
	}
}
