package server

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/images"
	"github.com/juggle55/scrinium/internal/mail/later"
	"github.com/juggle55/scrinium/internal/mail/pgp"
	"github.com/juggle55/scrinium/internal/mail/rules"
	"github.com/juggle55/scrinium/internal/mail/send"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
	"github.com/juggle55/scrinium/internal/mail/tags"
	"github.com/juggle55/scrinium/internal/mail/templates"
	"github.com/juggle55/scrinium/internal/mail/unsubscribe"
	"github.com/juggle55/scrinium/internal/publicnet"
	"github.com/juggle55/scrinium/internal/push"
	"github.com/juggle55/scrinium/internal/secrets"
	"github.com/juggle55/scrinium/internal/shares"
)

// withMail adds the mail parts. Neither syncing nor sending is started.
func withMail(opts Options) Options {
	opts.Mail, opts.Events, opts.Images = cache.NewStore(opts.DB), events.NewHub(), images.NewLoader()
	opts.Templates = templates.NewStore(opts.DB)
	opts.Tags = tags.NewStore(opts.DB)
	opts.Unsubscribe = unsubscribe.New(publicnet.Contains, nil)
	opts.Sync = mailsync.NewManager(opts.Accounts, opts.Mail, opts.Events, mailsync.Options{})
	box, err := secrets.New(make([]byte, 32))
	if err != nil {
		panic(err)
	}
	opts.PGP = pgp.New(opts.DB, box)
	opts.Send = send.NewService(opts.DB, opts.Accounts, opts.Sync, opts.PGP, opts.Events, send.Options{MaxUpload: 1000})
	opts.Devices = push.NewStore(opts.DB, box)
	opts.Shares = shares.NewStore(opts.DB)
	opts.Push = push.NewService(opts.Devices, opts.Mail, nil, opts.Events, push.Options{})
	opts.Later = later.NewService(opts.DB, opts.Mail, opts.Sync, opts.Push, opts.Events, later.Options{})
	opts.Rules = rules.NewService(opts.Accounts, opts.Mail, opts.Events)
	return opts
}

// addMail creates an account with an inbox and an archive, and n messages in
// the inbox. Every two messages share the same time.
func (s *accountServer) addMail(who *http.Cookie, name string, n int) (accountID, inbox int64) {
	s.t.Helper()
	ctx, store := context.Background(), cache.NewStore(s.db)
	a := decode[accounts.Account](s.t, s.call(who, "POST", "/api/v1/accounts", newAccount, 201))
	boxes, _, err := store.SyncFolders(ctx, a.ID, []cache.Folder{{Name: "INBOX", Delimiter: "/", Role: "inbox"}, {Name: "Archive", Role: "archive"}})
	if err != nil {
		s.t.Fatal(err)
	}
	var list []cache.Envelope
	for i := range n {
		e := cache.Envelope{UID: uint32(i + 1), Subject: fmt.Sprint(name, i), ReceivedAt: time.Unix(int64(i/2)*60, 0)}
		if i%3 == 0 {
			e.Flags = cache.Flags{`\Seen`}
		}
		list = append(list, e)
	}
	if _, err := store.Save(ctx, boxes[0].ID, list); err != nil {
		s.t.Fatal(err)
	}
	return a.ID, boxes[0].ID
}

// subjects reads a whole list page by page.
func (s *accountServer) subjects(who *http.Cookie, path string) (out []string) {
	s.t.Helper()
	cursor := ""
	for {
		p := decode[cache.Page](s.t, s.call(who, "GET", path+"&before="+cursor, "", 200))
		for _, m := range p.Messages {
			out = append(out, m.Subject)
		}
		if cursor = p.NextCursor; cursor == "" || len(out) > 100 {
			return out
		}
	}
}

func TestMessageLists(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	first, inbox := s.addMail(s.alice, "a", 5)
	second, _ := s.addMail(s.alice, "b", 4)
	_, bobs := s.addMail(s.bob, "bob", 2)

	list := fmt.Sprintf("/api/v1/messages?mailbox=%d&limit=2", inbox)
	if got := strings.Join(s.subjects(s.alice, list), " "); got != "a4 a3 a2 a1 a0" {
		t.Errorf("messages = %s", got)
	}
	unified := "/api/v1/views/inbox?account=0&limit=2"
	if got := strings.Join(s.subjects(s.alice, unified), " "); got != "a4 b3 b2 a3 a2 b1 b0 a1 a0" {
		t.Errorf("unified inbox = %s", got)
	}
	if got := strings.Join(s.subjects(s.bob, unified), " "); got != "bob1 bob0" {
		t.Errorf("bob's unified inbox = %s", got)
	}

	boxes := decode[[]cache.Mailbox](t, s.call(s.alice, "GET", "/api/v1/mailboxes", "", 200))
	if len(boxes) != 4 || boxes[1].Role != "inbox" || boxes[1].Unread != 3 || boxes[1].AccountID != first {
		t.Errorf("mailboxes = %+v", boxes)
	}

	// Paused accounts are left out of the unified inbox, their folders stay.
	s.call(s.alice, "PATCH", fmt.Sprint("/api/v1/accounts/", second), `{"enabled":false}`, 200)
	if got := s.subjects(s.alice, unified); len(got) != 5 {
		t.Errorf("unified inbox with a paused account = %v", got)
	}

	s.call(s.alice, "GET", fmt.Sprint("/api/v1/messages?mailbox=", bobs), "", 404)
	s.call(s.alice, "GET", "/api/v1/messages", "", 400)
	for _, bad := range []string{"limit=0", "limit=x", "before=x", "before=eHx5", "until=x", "places=x", "places=0", "places=10"} {
		s.call(s.alice, "GET", fmt.Sprintf("/api/v1/messages?mailbox=%d&%s", inbox, bad), "", 400)
		s.call(s.alice, "GET", "/api/v1/views/inbox?account=0&"+bad, "", 400)
	}
}

func TestViewsAPI(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	first, _ := s.addMail(s.alice, "a", 5)
	second, _ := s.addMail(s.alice, "b", 4)
	bobs, _ := s.addMail(s.bob, "bob", 2)
	views := func() []cache.ViewSummary {
		t.Helper()
		return decode[[]cache.ViewSummary](t, s.call(s.alice, "GET", "/api/v1/views", "", 200))
	}
	if got, want := fmt.Sprint(views()), fmt.Sprintf("[{inbox 5 [{%d 3} {%d 2}] []} {starred 0 [{%d 0} {%d 0}] []} {archive 0 [{%d 0} {%d 0}] []}]", first, second, first, second, first, second); got != want {
		t.Errorf("views:\ngot  %s\nwant %s", got, want)
	}
	if got := strings.Join(s.subjects(s.alice, fmt.Sprintf("/api/v1/views/inbox?account=%d&limit=2", second)), " "); got != "b3 b2 b1 b0" {
		t.Errorf("one account: %s", got)
	}
	for path, status := range map[string]int{
		"nothing?account=0": 400, "INBOX?account=0": 400, "inbox": 400, "inbox?account=x": 400, "sent?account=0": 200,
		fmt.Sprint("inbox?account=", bobs): 404, "inbox?account=999": 404, "starred?account=0&before=x": 400,
	} {
		s.call(s.alice, "GET", "/api/v1/views/"+path, "", status)
	}

	find := func(body string, status int) string {
		t.Helper()
		var out []string
		rec := s.call(s.alice, "POST", "/api/v1/search", body, status)
		if status == 200 {
			for _, m := range decode[cache.Page](t, rec).Messages {
				out = append(out, m.Subject)
			}
		}
		return strings.Join(out, " ")
	}
	if got := find(`{"query":"is:read","view":"inbox"}`, 200); got != "b3 a3 b0 a0" {
		t.Errorf("read messages in all inboxes: %s", got)
	}
	if got := find(fmt.Sprintf(`{"query":"is:read","view":"inbox","accountId":%d}`, first), 200); got != "a3 a0" {
		t.Errorf("read messages in one inbox: %s", got)
	}
	find(`{"query":"is:read","view":"x"}`, 400)
	find(fmt.Sprintf(`{"query":"is:read","view":"inbox","accountId":%d}`, bobs), 404)

	s.call(s.alice, "POST", "/api/v1/accounts/refresh", "", 204)
	s.call(nil, "POST", "/api/v1/accounts/refresh", "", 401)
}

func TestAnotherServerClearsTheCache(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	id, _ := s.addMail(s.alice, "a", 3)
	path := fmt.Sprint("/api/v1/accounts/", id)
	s.call(s.alice, "PATCH", path, `{"name":"x","mail":{"smtpHost":"other.example.test"},"password":"mail-password-2"}`, 200)
	if got := s.subjects(s.alice, "/api/v1/views/inbox?account=0&limit=9"); len(got) != 3 {
		t.Errorf("after a harmless change: %v", got)
	}
	s.call(s.alice, "PATCH", path, `{"mail":{"username":"other"},"password":"mail-password-2"}`, 200)
	if got := s.subjects(s.alice, "/api/v1/views/inbox?account=0&limit=9"); len(got) != 0 {
		t.Errorf("messages of the old mailbox are still there: %v", got)
	}
}

func TestAccountStatus(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	id, _ := s.addMail(s.alice, "a", 1)
	path := fmt.Sprintf("/api/v1/accounts/%d/status", id)
	if st := decode[mailsync.Status](t, s.call(s.alice, "GET", path, "", 200)); st.AccountID != id || st.State != mailsync.Syncing {
		t.Errorf("status = %+v", st)
	}
	s.call(s.bob, "GET", path, "", 404)
}

func TestEventStream(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	hub := events.NewHub()
	opts := withMail(s.opts)
	opts.Events = hub
	srv := httptest.NewServer(New(opts))
	defer srv.Close()

	req, _ := http.NewRequest("GET", srv.URL+"/api/v1/events", nil)
	req.AddCookie(s.alice)
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if ct := res.Header.Get("Content-Type"); res.StatusCode != 200 || ct != "text/event-stream" {
		t.Fatalf("%d %s", res.StatusCode, ct)
	}
	lines := bufio.NewScanner(res.Body)
	next := func() string {
		if !lines.Scan() {
			return "end"
		}
		return lines.Text()
	}
	state := func() string {
		return do(srv.Config.Handler, "GET", "/api/v1/preferences", "", s.alice).Header().Get("Scrinium-State")
	}
	first := state()
	if got := next() + "|" + next() + "|" + next() + next(); got != "event: hello|id: "+first+"|data: {}" {
		t.Errorf("start = %q with %q", got, first)
	}
	// Users are numbered in the order they were added.
	hub.Publish(2, events.Event{Type: "for.bob"})
	hub.Publish(1, events.Event{Type: events.TypeMailboxChanged, Data: events.MailboxChanged{AccountID: 3, MailboxID: 4}})
	got := next() + "|" + next() + "|" + next() + "|" + next()
	then := state()
	if want := "event: mailbox.changed|id: " + then + `|data: {"accountId":3,"mailboxId":4}|`; got != want || then == first {
		t.Errorf("event = %q, want %q after %q", got, want, first)
	}
	hub.Close()
	if got := next(); got != "end" {
		t.Errorf("after Close: %q", got)
	}
}

func TestConversationsAPI(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	_, inbox := s.addMail(s.alice, "a", 1)
	list := []cache.Envelope{{UID: 11, MessageID: "x", ThreadKey: "x", Subject: "one", ReceivedAt: time.Unix(9000, 0)},
		{UID: 12, MessageID: "y", InReplyTo: "x", ThreadKey: "x", Subject: "two", ReceivedAt: time.Unix(9060, 0)}}
	if _, err := cache.NewStore(s.db).Save(context.Background(), inbox, list); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{fmt.Sprintf("/api/v1/messages?mailbox=%d", inbox), "/api/v1/views/inbox?account=0&limit=9"} {
		grouped := decode[cache.Page](t, s.call(s.alice, "GET", path+"&grouped=1", "", 200))
		if len(grouped.Messages) != 2 || grouped.Messages[0].Subject != "two" || grouped.Messages[0].Conversation.Count != 2 || len(grouped.Messages[0].Conversation.Members) != 2 {
			t.Errorf("%s: %+v", path, grouped)
		}
		if single := decode[cache.Page](t, s.call(s.alice, "GET", path, "", 200)); len(single.Messages) != 3 {
			t.Errorf("%s: %+v", path, single)
		}
	}
	id := decode[cache.Page](t, s.call(s.alice, "GET", "/api/v1/views/inbox?account=0&limit=9", "", 200)).Messages[0].ID
	path := fmt.Sprintf("/api/v1/messages/%d/conversation", id)
	if c := decode[[]cache.ConversationMessage](t, s.call(s.alice, "GET", path, "", 200)); len(c) != 2 || c[0].Subject != "one" {
		t.Errorf("conversation: %+v", c)
	}
	s.call(s.bob, "GET", path, "", 404)
	s.call(s.alice, "PATCH", "/api/v1/preferences", `{"conversations":false}`, 200)
}

// Every list asks for the previews that are missing in it, and so does a conversation.
func TestListsAskForPreviews(t *testing.T) {
	t.Parallel()
	s, ids := openServer(t, "Subject: first\n\nHello\n")
	state := func() (text string) {
		t.Helper()
		if err := s.opts.DB.QueryRow(`SELECT COALESCE(snippet, '-') FROM messages`).Scan(&text); err != nil {
			t.Fatal(err)
		}
		return text
	}
	loaded := func(after string) {
		t.Helper()
		for deadline := time.Now().Add(10 * time.Second); state() != "Hello"; time.Sleep(5 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("%s: the preview is %q", after, state())
			}
		}
	}
	loaded("the first sync")
	mailbox := decode[[]cache.Mailbox](t, s.call(s.alice, "GET", "/api/v1/mailboxes", "", 200))[0].ID
	for _, call := range []struct{ method, path, body string }{
		{"GET", fmt.Sprint("/api/v1/messages?mailbox=", mailbox), ""},
		{"GET", fmt.Sprint("/api/v1/messages?grouped=1&mailbox=", mailbox), ""},
		{"GET", "/api/v1/views/inbox?account=0", ""},
		{"POST", "/api/v1/search", `{"query":"first"}`},
		{"GET", fmt.Sprintf("/api/v1/messages/%d/conversation", ids[0]), ""},
	} {
		if _, err := s.opts.DB.Exec(`UPDATE messages SET snippet = NULL`); err != nil {
			t.Fatal(err)
		}
		// Nobody else looks for five minutes.
		if rec := s.call(s.alice, call.method, call.path, call.body, 200); strings.Contains(rec.Body.String(), "noPreview") {
			t.Errorf("%s: %s", call.path, rec.Body)
		}
		loaded(call.path)
	}
}
