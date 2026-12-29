package server

import (
	"fmt"
	"io"
	"log"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"

	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/mail/cache"
)

type literal struct {
	io.Reader
	size int64
}

func (l literal) Size() int64 { return l.size }

// openServer has an account of alice's whose inbox contains messages, and
// waits until they are synced.
func openServer(t *testing.T, messages ...string) (s *accountServer, ids []int64) {
	t.Helper()
	return openServerThrough(t, nil, func(addr string) int {
		_, port, _ := net.SplitHostPort(addr)
		n, _ := strconv.Atoi(port)
		return n
	}, messages...)
}

// openServerThrough connects to the port that through returns for the address of the server.
// caps is what the server can do, or nil for all that it knows.
func openServerThrough(t *testing.T, caps imap.CapSet, through func(addr string) int, messages ...string) (s *accountServer, ids []int64) {
	t.Helper()
	user := imapmemserver.NewUser("alice", mailPassword)
	if err := user.Create("INBOX", nil); err != nil {
		t.Fatal(err)
	}
	for _, raw := range messages {
		raw = strings.ReplaceAll(raw, "\n", "\r\n")
		if _, err := user.Append("INBOX", literal{strings.NewReader(raw), int64(len(raw))}, &imap.AppendOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	mem := imapmemserver.New()
	mem.AddUser(user)
	srv := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return mem.NewSession(), nil, nil
		},
		Caps: caps, InsecureAuth: true, Logger: log.New(io.Discard, "", 0),
	})
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(l) //nolint:errcheck
	t.Cleanup(func() { srv.Close() })

	port := through(l.Addr().String()) // before the sync, so that it ends after it
	s = newAccountServer(t, testBox(t))
	if err := s.opts.Sync.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.opts.Sync.Close)
	s.call(s.alice, "POST", "/api/v1/accounts", withoutPassword(0, map[string]any{
		"password": mailPassword, "imapHost": "127.0.0.1", "imapPort": port, "imapSecurity": "none",
	}), 201)
	for deadline := time.Now().Add(10 * time.Second); len(ids) < len(messages); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the messages were not synced")
		}
		ids = nil
		for _, m := range s.inbox() {
			ids = append([]int64{m.ID}, ids...)
		}
	}
	return s, ids
}

func (s *accountServer) inbox() []cache.Message {
	s.t.Helper()
	return decode[cache.Page](s.t, s.call(s.alice, "GET", "/api/v1/views/inbox?account=0", "", 200)).Messages
}

func (s *accountServer) seen(id int64) bool {
	s.t.Helper()
	for _, m := range s.inbox() {
		if m.ID == id {
			return m.Seen
		}
	}
	s.t.Fatalf("no message %d", id)
	return false
}

const withParts = `From: Bob <bob@example.test>
To: alice@example.test
Subject: Parts
Date: Mon, 21 Dec 2026 10:00:00 +0100
Content-Type: multipart/related; boundary=b

--b
Content-Type: text/html

<script>alert(1)</script><p>Hi <img src="cid:pic"><img src="http://127.0.0.1:1/x.png"></p>
--b
Content-Type: image/png
Content-ID: <pic>
Content-Transfer-Encoding: base64

iVBORw0KGgo=
--b
Content-Type: image/png; name=page.png

<html><script>alert(1)</script></html>
--b
Content-Type: text/html
Content-Disposition: attachment; filename="B` + "\u00fc" + `ro.html"

<script>alert(1)</script>
--b--
`

func TestOpenMessage(t *testing.T) {
	t.Parallel()
	s, ids := openServer(t, withParts, "Subject: second\n\ntext\n")
	path := fmt.Sprint("/api/v1/messages/", ids[0])

	m := decode[messageResponse](t, s.call(s.alice, "GET", path, "", 200))
	if m.Subject != "Parts" || len(m.From) != 1 || m.From[0].Addr != "bob@example.test" || m.Date != "2026-12-21T09:00:00Z" ||
		strings.TrimSpace(m.HTML) != `<p>Hi <img src="part:2"><img src="remote:0"></p>` || m.Text != "Hi" || m.RemoteImages != 1 {
		t.Errorf("message = %+v", m)
	}
	if len(m.Attachments) != 2 || m.Attachments[0].ID != "3" || m.Attachments[1].Name != "Büro.html" {
		t.Errorf("attachments = %+v", m.Attachments)
	}
	if s.seen(ids[0]) {
		t.Error("a GET request changed the message")
	}
	s.call(s.bob, "POST", path+"/opened", "", 404)
	s.call(s.alice, "POST", path+"/opened", "", 204)
	if !s.seen(ids[0]) || s.seen(ids[1]) {
		t.Error("opening should mark exactly this message as read")
	}
	s.call(s.alice, "POST", path+"/opened", "", 204) // again

	// The type comes from the data, never from the message.
	for part, want := range map[string]string{
		"2": "image/png inline; filename=part-2.png",
		"3": "application/octet-stream attachment; filename=page.png",
		"4": "application/octet-stream attachment; filename*=utf-8''B%C3%BCro.html",
	} {
		h := s.call(s.alice, "GET", path+"/parts/"+part, "", 200).Header()
		if got := h.Get("Content-Type") + " " + h.Get("Content-Disposition"); got != want {
			t.Errorf("part %s: %s, want %s", part, got, want)
		}
		if h.Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") {
			t.Errorf("part %s: headers %v", part, h)
		}
	}
	s.call(s.alice, "GET", path+"/parts/1", "", 404) // the text itself
	s.call(s.alice, "GET", path+"/parts/9", "", 404)

	// The image points into our own network.
	s.call(s.alice, "GET", path+"/images/0", "", 502)
	for _, n := range []string{"1", "-1", "x"} {
		s.call(s.alice, "GET", path+"/images/"+n, "", 404)
	}

	for _, p := range []string{path, path + "/parts/2", path + "/images/0"} {
		s.call(s.bob, "GET", p, "", 404)
		s.call(nil, "GET", p, "", 401)
	}
	s.call(s.alice, "GET", "/api/v1/messages/999", "", 404)
	s.call(s.alice, "GET", "/api/v1/messages/x", "", 404)
}

func TestPreferences(t *testing.T) {
	t.Parallel()
	s, ids := openServer(t, "Subject: one\n\ntext\n")
	const prefs = "/api/v1/preferences"
	if p := decode[auth.Preferences](t, s.call(s.alice, "GET", prefs, "", 200)); !p.MarkSeenOnOpen {
		t.Error("should be on by default")
	}
	s.call(s.alice, "PATCH", prefs, `{"markSeenOnOpen":false}`, 200)
	s.call(s.alice, "PATCH", prefs, `{}`, 200) // changes nothing
	s.call(s.alice, "PATCH", prefs, `{"markSeenOnOpen":"x"}`, 400)
	if p := decode[auth.Preferences](t, s.call(s.bob, "GET", prefs, "", 200)); !p.MarkSeenOnOpen {
		t.Error("alice changed bob's preference")
	}
	s.call(s.alice, "PATCH", prefs, `{"language":"xx"}`, 400)
	s.call(s.alice, "PATCH", prefs, `{"language":"de"}`, 200)
	if p := decode[auth.Preferences](t, s.call(s.alice, "GET", prefs, "", 200)); p.MarkSeenOnOpen || p.Language != "de" {
		t.Errorf("preferences = %+v", p)
	}
	if p := decode[auth.Preferences](t, s.call(s.bob, "GET", prefs, "", 200)); p.Theme != "" || p.ColorMode != auth.ModeSystem {
		t.Errorf("the default is theme %q, mode %q", p.Theme, p.ColorMode)
	}
	s.call(s.alice, "PATCH", prefs, `{"theme":"neutral","colorMode":"dark"}`, 200)
	s.call(s.alice, "PATCH", prefs, `{"theme":"../x"}`, 400)
	s.call(s.alice, "PATCH", prefs, `{"colorMode":"blue"}`, 400)
	if p := decode[auth.Preferences](t, s.call(s.alice, "GET", prefs, "", 200)); p.Theme != "neutral" || p.ColorMode != auth.ModeDark {
		t.Errorf("theme %q, mode %q", p.Theme, p.ColorMode)
	}
	if p := decode[auth.Preferences](t, s.call(s.bob, "GET", prefs, "", 200)); p.SyncFoldersMinutes != 5 || p.SyncDAVMinutes != 2 || p.SyncFeedsMinutes != 0 {
		t.Errorf("by default, Scrinium looks %+v", p)
	}
	s.call(s.alice, "PATCH", prefs, `{"syncFoldersMinutes":1,"syncDavMinutes":60,"syncFeedsMinutes":1440}`, 200)
	s.opts.Accounts.SetMinPace(15)
	for _, bad := range []string{`{"syncFoldersMinutes":5}`, `{"syncDavMinutes":2}`, `{"syncDavMinutes":45}`, `{"syncFeedsMinutes":15}`, `{"syncFoldersMinutes":0}`} {
		s.call(s.alice, "PATCH", prefs, bad, 400)
	}
	// What was chosen before the limit does not get in the way of anything else.
	s.call(s.alice, "PATCH", prefs, `{"theme":""}`, 200)
	s.call(s.alice, "PATCH", prefs, `{"syncDavMinutes":15}`, 200)
	if p := decode[auth.Preferences](t, s.call(s.alice, "GET", prefs, "", 200)); p.SyncFoldersMinutes != 1 || p.SyncDAVMinutes != 15 || p.SyncFeedsMinutes != 1440 {
		t.Errorf("chosen: %+v", p)
	}
	if n := decode[statusResponse](t, s.call(s.alice, "GET", "/api/v1/status", "", 200)).MinSyncMinutes; n != 15 {
		t.Errorf("the page learns of %d minutes", n)
	}
	path := fmt.Sprint("/api/v1/messages/", ids[0], "/opened")
	s.call(s.alice, "POST", path, "", 204)
	if s.seen(ids[0]) {
		t.Error("marked as read although it is switched off")
	}
	s.call(s.alice, "PATCH", prefs, `{"markSeenOnOpen":true}`, 200)
	s.call(s.alice, "POST", path, "", 204)
	if !s.seen(ids[0]) {
		t.Error("not marked as read")
	}
}
