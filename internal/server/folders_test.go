package server

import (
	"fmt"
	"slices"
	"testing"

	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/shares"
)

// TestFolders goes through the life of a folder that bob gets to change.
func TestFolders(t *testing.T) {
	t.Parallel()
	s, ids := openServer(t, mailWith("one"), mailWith("two"))
	account := s.folders(s.alice)["INBOX"].AccountID
	create := func(body string, status int) createdFolder {
		t.Helper()
		rec := s.call(s.alice, "POST", fmt.Sprintf("/api/v1/accounts/%d/mailboxes", account), body, status)
		if status != 201 {
			return createdFolder{}
		}
		return decode[createdFolder](t, rec)
	}
	work := create(`{"name":"Work"}`, 201).ID
	inside := create(fmt.Sprintf(`{"name":"Bills","parentId":%d}`, work), 201).ID
	create(`{"name":"Work"}`, 400)
	create(`{"name":"a/b"}`, 400)
	if r := create(`{"name":"Trash"}`, 201); r.Role != cache.Trash {
		t.Errorf("trash: %+v", r)
	}
	s.act(s.alice, "move", work, ids...)
	share := fmt.Sprintf("/api/v1/shares/mailbox/%d", inside)
	s.call(s.alice, "PUT", share+"/2", `{"permission":"write"}`, 204)

	path := fmt.Sprint("/api/v1/mailboxes/", inside)
	for _, c := range [][3]string{{"PATCH", path, `{"name":"x"}`}, {"DELETE", path, ""}, {"GET", path + "/contents", ""}, {"POST", path + "/empty", `{"uidValidity":1,"uidNext":9}`}} {
		s.call(s.bob, c[0], c[1], c[2], 403)
	}
	s.call(s.alice, "POST", path+"/empty", `{"uidValidity":1,"uidNext":9}`, 400) // no trash
	s.call(s.alice, "POST", path+"/empty", `{"uidValidity":-1,"uidNext":9}`, 400)
	s.call(s.alice, "POST", path+"/empty", `{"uidValidity":1,"uidNext":4294967296}`, 400)

	s.call(s.alice, "PATCH", path, fmt.Sprintf(`{"name":"Paid","parentId":%d}`, work), 200)
	if b := s.folders(s.bob)["Work/Paid"]; b.ID != inside || !b.Shared {
		t.Errorf("bob's folders: %+v", s.folders(s.bob))
	}
	path = fmt.Sprint("/api/v1/mailboxes/", work)
	c := decode[folderContents](t, s.call(s.alice, "GET", path+"/contents", "", 200))
	if c.Messages != 2 || !slices.Equal(c.Inside, []string{"Paid"}) || !slices.Equal(c.SharedWith, []string{"bob"}) || c.KeepsMessages || c.UIDNext == 0 {
		t.Errorf("contents: %+v", c)
	}
	s.call(s.alice, "DELETE", path, "", 409)
	if left := decode[folderProgress](t, s.call(s.alice, "DELETE", path+"?withMessages=1", "", 200)).Left; left != 0 {
		t.Errorf("%d are left", left)
	}
	s.call(s.alice, "GET", path+"/contents", "", 404)
	if len(s.folders(s.bob)) != 0 || len(s.folders(s.alice)) != 2 {
		t.Errorf("folders: %+v and %+v", s.folders(s.alice), s.folders(s.bob))
	}

	trash := s.folders(s.alice)["Trash"].ID
	path = fmt.Sprint("/api/v1/mailboxes/", trash)
	c = decode[folderContents](t, s.call(s.alice, "GET", path+"/contents", "", 200))
	if c.Messages != 2 {
		t.Errorf("the trash: %+v", c)
	}
	s.call(s.alice, "POST", path+"/empty", fmt.Sprintf(`{"uidValidity":%d,"uidNext":%d}`, c.UIDValidity, c.UIDNext), 200)
	if c = decode[folderContents](t, s.call(s.alice, "GET", path+"/contents", "", 200)); c.Messages != 0 {
		t.Errorf("the trash: %+v", c)
	}
}

const offer = `From: Shop <shop@x.test>
To: alice@example.test
Subject: Offer
Authentication-Results: localhost; dkim=pass header.d=x.test; dmarc=pass header.from=x.test
Content-Type: text/html

<p>Buy <img src="https://x.test/seen.png"></p>`

// TestNotJunk has bob say it about a message in the junk folder, which is all that he gets.
func TestNotJunk(t *testing.T) {
	t.Parallel()
	s, ids := openServer(t, offer)
	message := func() messageResponse {
		return decode[messageResponse](t, s.call(s.alice, "GET", fmt.Sprint("/api/v1/messages/", ids[0]), "", 200))
	}
	s.call(s.alice, "POST", "/api/v1/image-senders", `{"address":"shop@x.test"}`, 204)
	if m := message(); !m.SenderListed || m.RemoteImages != 1 {
		t.Errorf("in the inbox: %+v", m)
	}
	s.act(s.alice, "junk", 0, ids[0])
	if message().SenderListed {
		t.Error("images are loaded in the junk folder")
	}
	folders := s.folders(s.alice)
	junk, inbox := folders["Junk"].ID, folders["INBOX"].ID
	path := fmt.Sprintf("/api/v1/shares/mailbox/%d", junk)
	s.call(s.alice, "PUT", path+"/2", `{"permission":"read"}`, 204)
	if r := s.act(s.bob, "notJunk", 0, ids[0])[0]; r.OK || r.Error[0].Code != "onlyReading" {
		t.Errorf("only reading: %+v", r)
	}
	s.call(s.alice, "PUT", path+"/2", fmt.Sprintf(`{"permission":%q}`, shares.Write), 204)
	r := s.act(s.bob, "notJunk", 0, ids[0])[0]
	if !r.OK || r.MovedFrom != junk || message().MailboxID != inbox {
		t.Errorf("not junk: %+v, in %d", r, message().MailboxID)
	}
	if r := s.act(s.bob, "move", junk, ids[0])[0]; !r.OK || message().MailboxID != junk {
		t.Errorf("taken back: %+v", r)
	}
	if got := s.entries(path); got != "notJunk 1 in Junk, restore 1 in Junk" {
		t.Errorf("log: %s", got)
	}
}
