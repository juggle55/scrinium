package server

import (
	"fmt"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/later"
)

func TestLater(t *testing.T) {
	t.Parallel()
	const from = "From: %s@x.test\nTo: alice@example.test\nSubject: %s\nMessage-ID: <%s@x.test>\n\nHi"
	s, ids := openServer(t, fmt.Sprintf(from, "anna", "Rent", "a"), fmt.Sprintf(from, "bob", "Lunch", "b"))
	at := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	list := func() later.List { return decode[later.List](t, s.call(s.alice, "GET", "/api/v1/later", "", 200)) }
	if l := list(); len(l.Away) != 0 || l.Waiting == nil {
		t.Errorf("%+v", l)
	}
	put := func(body string, status int) actionResults {
		t.Helper()
		rec := s.call(s.alice, "POST", "/api/v1/later", body, status)
		if status != 200 {
			return actionResults{}
		}
		return decode[actionResults](t, rec)
	}
	done := put(fmt.Sprintf(`{"ids":[%d,999],"at":%q}`, ids[0], at), 200).Results
	if !done[0].OK || done[0].MovedFrom == 0 || done[1].OK || done[1].Error[0].Code != "gone" {
		t.Fatalf("%+v", done)
	}
	l := list()
	if len(l.Away) != 1 || l.Away[0].Subject != "Rent" || l.Away[0].HomeID != done[0].MovedFrom || l.Away[0].DueAt == "" {
		t.Errorf("%+v", l)
	}
	if left := s.inbox(); len(left) != 1 {
		t.Errorf("%+v", left)
	}
	for _, box := range decode[[]cache.Mailbox](t, s.call(s.alice, "GET", "/api/v1/mailboxes", "", 200)) {
		if box.ID == l.Away[0].MailboxID && box.Role != cache.Later {
			t.Errorf("%+v", box)
		}
	}
	// Undo is an ordinary move.
	s.call(s.alice, "POST", "/api/v1/messages/actions", fmt.Sprintf(`{"ids":[%d],"action":"move","mailboxId":%d}`, ids[0], done[0].MovedFrom), 200)
	if l := list(); len(l.Away) != 0 {
		t.Errorf("%+v", l)
	}
	for _, body := range []string{`{"ids":[],"at":"` + at + `"}`, fmt.Sprintf(`{"ids":[%d],"at":"soon"}`, ids[0]), fmt.Sprintf(`{"ids":[%d],"at":"2020-01-01T00:00:00Z"}`, ids[0])} {
		put(body, 400)
	}
	// Browsers cannot ask for the moves themselves.
	s.call(s.alice, "POST", "/api/v1/messages/actions", fmt.Sprintf(`{"ids":[%d],"action":"putAway"}`, ids[0]), 400)
	await := fmt.Sprintf("/api/v1/messages/%d/await", ids[1])
	s.call(s.alice, "PUT", await, fmt.Sprintf(`{"at":%q}`, at), 400) // someone else has written it
	s.call(s.alice, "DELETE", await, "", 204)
}
