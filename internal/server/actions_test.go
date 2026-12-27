package server

import (
	"fmt"
	"testing"

	"github.com/juggle55/scrinium/internal/mail/cache"
)

func TestMessageActions(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	account, inbox := s.addMail(s.alice, "a", 2)
	other, _ := s.addMail(s.bob, "bob", 1)
	const path = "/api/v1/messages/actions"

	for _, body := range []string{``, `{}`, `{"ids":[],"action":"seen"}`, `{"ids":[1],"action":"explode"}`, `{"ids":[1]}`} {
		s.call(s.alice, "POST", path, body, 400)
	}
	s.call(s.alice, "POST", path, fmt.Sprintf(`{"ids":[1],"action":"move","mailboxId":%d}`, 999), 404)
	s.call(s.bob, "POST", path, fmt.Sprintf(`{"ids":[3],"action":"move","mailboxId":%d}`, inbox), 404)

	type response struct{ Results []actionResult }
	act := func(body string) []actionResult {
		t.Helper()
		return decode[response](t, s.call(s.alice, "POST", path, body, 200)).Results
	}
	// Someone else's message looks like one that is gone. Not in the trash: this
	// is refused without asking the server.
	r := act(`{"ids":[1,3],"action":"delete"}`)
	if len(r) != 2 || r[0].OK || r[0].Error == nil || r[1].OK || r[1].Error.String() != "This message is no longer on the server." {
		t.Errorf("got %+v", r)
	}

	archive := fmt.Sprintf("/api/v1/accounts/%d/archive", account)
	s.call(s.bob, "PUT", archive, `{}`, 404)
	s.call(s.alice, "PUT", archive, `{"mailboxId":999}`, 404)
	s.call(s.alice, "PUT", fmt.Sprintf("/api/v1/accounts/%d/archive", other), `{}`, 404)
	s.call(s.alice, "PUT", archive, fmt.Sprintf(`{"mailboxId":%d}`, inbox), 400)
	s.call(s.alice, "PUT", archive, fmt.Sprintf(`{"mailboxId":%d}`, inbox+1), 204)
	for _, b := range decode[[]cache.Mailbox](t, s.call(s.alice, "GET", "/api/v1/mailboxes", "", 200)) {
		if want := map[bool]cache.Role{true: "archive", false: "inbox"}[b.ID == inbox+1]; b.Role != want {
			t.Errorf("%s has the role %q", b.Name, b.Role)
		}
	}
}
