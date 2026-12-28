package server

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/mail/send"
)

func TestSendingLaterAPI(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	a := decode[accounts.Account](t, s.call(s.alice, "POST", "/api/v1/accounts", newAccount, 201))
	if !a.Mail.SaveDrafts {
		t.Error("copies of drafts should be on by default")
	}
	draft := func() int64 {
		d := decode[send.Draft](t, s.call(s.alice, "POST", "/api/v1/drafts", fmt.Sprintf(`{"accountId":%d}`, a.ID), 201))
		s.call(s.alice, "PUT", fmt.Sprint("/api/v1/drafts/", d.ID), fmt.Sprintf(`{"senderId":%d,"to":"bob@x.test","text":"x"}`, d.SenderID), 204)
		return d.ID
	}
	outbox := func() []send.Item { return decode[[]send.Item](t, s.call(s.alice, "GET", "/api/v1/outbox", "", 200)) }

	// Taking back, with the default and without.
	id := draft()
	sent := decode[sendResponse](t, s.call(s.alice, "POST", "/api/v1/messages/send", fmt.Sprintf(`{"draftId":%d}`, id), 202))
	at, err := time.Parse(time.RFC3339, outbox()[0].NextAttemptAt)
	if left := time.Until(at); err != nil || sent.UndoSeconds != 10 || left < 8*time.Second || left > 10*time.Second {
		t.Errorf("waits %v, says %d s", time.Until(at), sent.UndoSeconds)
	}
	s.call(s.alice, "POST", fmt.Sprintf("/api/v1/outbox/%d/edit", sent.OutboxID), "", 200)
	s.call(s.alice, "PATCH", "/api/v1/preferences", `{"undoSeconds":7}`, 400)
	s.call(s.alice, "PATCH", "/api/v1/preferences", `{"undoSeconds":0}`, 200)
	sent = decode[sendResponse](t, s.call(s.alice, "POST", "/api/v1/messages/send", fmt.Sprintf(`{"draftId":%d}`, id), 202))
	if at, _ := time.Parse(time.RFC3339, outbox()[0].NextAttemptAt); sent.UndoSeconds != 0 || time.Until(at) > 0 {
		t.Error("waits although taking back is off")
	}

	later := draft()
	s.call(s.alice, "POST", "/api/v1/messages/send", fmt.Sprintf(`{"draftId":%d,"at":"tomorrow"}`, later), 400)
	s.call(s.alice, "POST", "/api/v1/messages/send", fmt.Sprintf(`{"draftId":%d,"at":"2020-01-01T08:00:00Z"}`, later), 400)
	when := time.Now().Add(48 * time.Hour).UTC().Truncate(time.Second)
	sent = decode[sendResponse](t, s.call(s.alice, "POST", "/api/v1/messages/send", fmt.Sprintf(`{"draftId":%d,"at":%q}`, later, when.Format(time.RFC3339)), 202))
	path := fmt.Sprintf("/api/v1/outbox/%d/time", sent.OutboxID)
	s.call(s.alice, "PUT", path, fmt.Sprintf(`{"at":%q}`, when.Add(time.Hour).Format(time.RFC3339)), 204)
	s.call(s.alice, "PUT", path, `{"at":""}`, 400)
	item := outbox()[1]
	if at, _ := time.Parse(time.RFC3339, item.ScheduledAt); !at.Equal(when.Add(time.Hour)) || item.Blocked != nil {
		t.Errorf("item = %+v", item)
	}
	s.call(s.alice, "PATCH", fmt.Sprint("/api/v1/accounts/", a.ID), `{"enabled":false}`, 200)
	if item = outbox()[1]; len(item.Blocked) != 1 || item.Blocked[0].Code != "waitsForAccount" {
		t.Errorf("paused: %+v", item.Blocked)
	}
}

func TestGoingOnWithAMessageInDrafts(t *testing.T) {
	t.Parallel()
	s, ids := openServer(t, "Message-ID: <d@test>\nFrom: Alice <alice@example.test>\nTo: bob@x.test\nSubject: From elsewhere\n\nHi")
	body := fmt.Sprintf(`{"mode":"continue","messageId":%d}`, ids[0])
	s.call(s.alice, "POST", "/api/v1/drafts", body, 400) // it is in the inbox
	if strings.Contains(s.call(s.alice, "GET", fmt.Sprint("/api/v1/messages/", ids[0]), "", 200).Body.String(), `"draft":true`) {
		t.Error("a message in the inbox is a draft")
	}
	if _, err := s.db.ExecContext(context.Background(), `UPDATE mailboxes SET role = 'drafts' WHERE id = (SELECT mailbox_id FROM messages WHERE id = ?)`, ids[0]); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s.call(s.alice, "GET", fmt.Sprint("/api/v1/messages/", ids[0]), "", 200).Body.String(), `"draft":true`) {
		t.Error("a message in the drafts is none")
	}
	list := func() []send.Summary {
		return decode[[]send.Summary](t, s.call(s.alice, "GET", "/api/v1/drafts", "", 200))
	}
	if l := list(); len(l) != 1 || l[0].MessageID != ids[0] || l[0].ID != 0 || l[0].To != "bob@x.test" {
		t.Fatalf("list = %+v", l)
	}
	if l := decode[[]send.Summary](t, s.call(s.bob, "GET", "/api/v1/drafts", "", 200)); len(l) != 0 {
		t.Errorf("bob sees %+v", l)
	}
	d := decode[send.Draft](t, s.call(s.alice, "POST", "/api/v1/drafts", body, 201))
	if d.Subject != "From elsewhere" || d.Text != "Hi" || d.SenderID == 0 {
		t.Errorf("draft = %+v", d)
	}
	if l := list(); len(l) != 1 || l[0].ID != d.ID || l[0].MessageID != 0 {
		t.Errorf("list = %+v", l)
	}
	s.call(s.alice, "POST", fmt.Sprintf("/api/v1/drafts/%d/closed", d.ID), "", 204)
}
