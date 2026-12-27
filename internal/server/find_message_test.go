package server

import (
	"fmt"
	"strings"
	"testing"
)

// TestFindMessage follows a message to another folder, for a task that was made of it.
func TestFindMessage(t *testing.T) {
	t.Parallel()
	s, ids := openServer(t, "From: anna@x.test\nTo: alice@example.test\nSubject: Rent\nMessage-ID: <a+b@x.test>\n\nHi")
	message := decode[messageResponse](t, s.call(s.alice, "GET", fmt.Sprint("/api/v1/messages/", ids[0]), "", 200))
	if message.Ref != "a+b@x.test" {
		t.Fatalf("%q", message.Ref)
	}
	const path = "/api/v1/messages/find?ref=a%2Bb%40x.test"
	if at := decode[messagePlace](t, s.call(s.alice, "GET", path, "", 200)); at.ID != message.ID || at.MailboxID != message.MailboxID {
		t.Errorf("%+v", at)
	}
	s.call(s.bob, "GET", path, "", 404)
	s.call(s.alice, "GET", "/api/v1/messages/find", "", 404)
	if body := s.call(s.alice, "GET", "/api/v1/messages/find?ref=other", "", 404).Body.String(); !strings.Contains(body, "noMessage") {
		t.Error(body)
	}
}
