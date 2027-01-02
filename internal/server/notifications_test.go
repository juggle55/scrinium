package server

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/juggle55/scrinium/internal/push"
	"github.com/juggle55/scrinium/internal/shares"
)

func deviceBody(t *testing.T, endpoint string) string {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf(`{"subscription":{"endpoint":%q,"p256dh":%q,"auth":"AAAAAAAAAAAAAAAAAAAAAA"},"name":"Firefox, Linux","language":"en","timeZone":"Europe/Berlin"}`,
		endpoint, base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()))
}

func TestNotificationSettings(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	account, _ := s.addMail(s.alice, "a", 1)
	get := func() notificationSettings {
		t.Helper()
		rec := s.call(s.alice, "GET", "/api/v1/notifications", "", 200)
		if strings.Contains(rec.Body.String(), "secret-address") {
			t.Error("the address of the browser comes back")
		}
		return decode[notificationSettings](t, rec)
	}
	if n := get(); len(n.PublicKey) != 87 || len(n.Devices) != 0 || len(n.Silent) != 0 {
		t.Errorf("at first: %+v", n)
	}
	s.call(s.alice, "POST", "/api/v1/notifications/test", "", 404)
	s.call(s.alice, "PUT", "/api/v1/notifications/device", `{}`, 400)
	s.call(s.alice, "PUT", "/api/v1/notifications/device", deviceBody(t, "https://127.0.0.1:1/secret-address"), 204)
	n := get()
	if len(n.Devices) != 1 || !n.Devices[0].Current || n.Devices[0].Name != "Firefox, Linux" {
		t.Fatalf("devices: %+v", n.Devices)
	}
	var contact, zone string
	if err := s.db.QueryRow(`SELECT contact, time_zone FROM push_devices JOIN reminder_state USING (user_id)`).Scan(&contact, &zone); err != nil || contact != "https://example.com" || zone != "Europe/Berlin" {
		t.Errorf("contact %q, zone %q, %v", contact, zone, err)
	}
	// It is in the local network, so nothing is sent there.
	if rec := s.call(s.alice, "POST", "/api/v1/notifications/test", "", 502); !strings.Contains(rec.Body.String(), "pushUnreachable") {
		t.Errorf("test: %s", rec.Body)
	}

	// Bob neither sees nor changes anything of Alice.
	id := n.Devices[0].ID
	if other := decode[notificationSettings](t, s.call(s.bob, "GET", "/api/v1/notifications", "", 200)); len(other.Devices) != 0 {
		t.Errorf("bob sees %+v", other)
	}
	s.call(s.bob, "DELETE", fmt.Sprint("/api/v1/notifications/devices/", id), "", 204)
	s.call(s.bob, "PUT", fmt.Sprint("/api/v1/notifications/accounts/", account), `{"notify":false}`, 204)
	if n := get(); len(n.Devices) != 1 || len(n.Silent) != 0 {
		t.Errorf("after bob: %+v", n)
	}

	s.call(s.alice, "PUT", fmt.Sprint("/api/v1/notifications/accounts/", account), `{"notify":false}`, 204)
	if n := get(); len(n.Silent) != 1 || n.Silent[0] != account {
		t.Errorf("silent: %+v", n)
	}
	s.call(s.alice, "PATCH", "/api/v1/preferences", `{"notifyDetail":"none"}`, 200)
	s.call(s.alice, "PATCH", "/api/v1/preferences", `{"notifyDetail":"all"}`, 400)
	s.call(s.alice, "DELETE", fmt.Sprint("/api/v1/notifications/devices/", id), "", 204)
	if n := get(); len(n.Devices) != 0 {
		t.Errorf("removed: %+v", n)
	}
}

// After logging out, nothing may arrive at this browser any more, whoever uses
// it next.
func TestLogoutEndsNotifications(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	body := deviceBody(t, "https://push.test/x")
	count := func() (n int) {
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM push_devices`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	s.call(s.alice, "PUT", "/api/v1/notifications/device", body, 204)
	s.call(s.bob, "PUT", "/api/v1/notifications/device", body, 204) // the same browser
	if n := count(); n != 1 {
		t.Errorf("%d devices", n)
	}
	s.call(s.bob, "POST", "/api/v1/auth/logout", "", 204)
	if n := count(); n != 0 {
		t.Errorf("%d devices after logging out", n)
	}
}

func TestNotificationsWithoutKey(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, nil)
	s.opts.Devices = push.NewStore(s.db, nil)
	s.h = New(s.opts)
	if n := decode[notificationSettings](t, s.call(s.alice, "GET", "/api/v1/notifications", "", 200)); n.PublicKey != "" {
		t.Errorf("key %q", n.PublicKey)
	}
	s.call(s.alice, "PUT", "/api/v1/notifications/device", deviceBody(t, "https://push.test/x"), 409)
}

func TestVisibility(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	alice := int64(1)
	s.call(s.alice, "POST", "/api/v1/visibility", `{"page":"p","visible":true}`, 204)
	if s.opts.Events.Visible(alice) {
		t.Error("visible without a stream")
	}
	closePage := s.opts.Events.OpenPage(alice, "p")
	s.call(s.bob, "POST", "/api/v1/visibility", `{"page":"p","visible":true}`, 204)
	if s.opts.Events.Visible(alice) {
		t.Error("bob changes alice's window")
	}
	s.call(s.alice, "POST", "/api/v1/visibility", `{"page":"p","visible":true}`, 204)
	again := s.opts.Events.OpenPage(alice, "p")
	closePage()
	if !s.opts.Events.Visible(alice) {
		t.Error("forgotten while connecting again")
	}
	again()
	if s.opts.Events.Visible(alice) {
		t.Error("visible after closing")
	}
}

// TestActOnNotification presses the buttons of a notification, also when the message is somewhere else by then.
func TestActOnNotification(t *testing.T) {
	t.Parallel()
	var messages []string
	for i := range 4 {
		messages = append(messages, fmt.Sprintf("From: anna@x.test\nTo: alice@example.test\nSubject: m%d\nMessage-ID: <%d@x.test>\n\nHello", i, i))
	}
	s, ids := sharedAccount(t, messages...)
	account, inbox := s.inbox()[0].AccountID, s.inbox()[0].MailboxID
	for _, name := range []string{"Archive", "Work"} {
		s.call(s.alice, "POST", fmt.Sprintf("/api/v1/accounts/%d/mailboxes", account), fmt.Sprintf(`{"name":%q}`, name), 201)
	}
	s.call(s.alice, "PUT", "/api/v1/notifications/device", deviceBody(t, "https://push.test/x"), 204)
	press := func(who *http.Cookie, action string, status int, ids ...int64) unreadNumber {
		t.Helper()
		list, _ := json.Marshal(ids)
		rec := s.call(who, "POST", "/api/v1/notifications/messages", fmt.Sprintf(`{"messages":%s,"mailbox":%d,"action":%q}`, list, inbox, action), status)
		if status != 200 {
			return unreadNumber{}
		}
		return decode[unreadNumber](t, rec)
	}
	place := func(id int64) (name string) {
		t.Helper()
		if err := s.db.QueryRow(`SELECT b.name FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id WHERE m.id = ?`, id).Scan(&name); err != nil {
			t.Fatal(err)
		}
		return name
	}
	if out := press(s.alice, "archive", 200, ids[0]); place(ids[0]) != "Archive" || out.Unread == nil || *out.Unread != 3 {
		t.Errorf("it is in %s, %v are unread", place(ids[0]), out.Unread)
	}
	press(s.alice, "archive", 200, ids[0]) // twice
	if place(ids[0]) != "Archive" {
		t.Errorf("it is in %s", place(ids[0]))
	}
	s.act(s.alice, "move", s.folders(s.alice)["Work"].ID, ids[1])
	press(s.alice, "archive", 200, ids[1])
	if place(ids[1]) != "Work" {
		t.Errorf("it was put into another folder, and is in %s", place(ids[1]))
	}
	press(s.alice, "seen", 200, ids[2], ids[3], 4711) // the last one is gone
	if !s.seen(ids[2]) || !s.seen(ids[3]) {
		t.Error("they are not read")
	}

	// Bob may read, and then change things.
	press(s.bob, "seen", 404, ids[2])
	s.shareInbox(shares.Mailbox, shares.Read)
	press(s.bob, "archive", 502, ids[2])
	press(s.bob, "seen", 200, ids[2])
	s.shareInbox(shares.Mailbox, shares.Write)
	if out := press(s.bob, "archive", 200, ids[2]); place(ids[2]) != "Archive" || out.Unread != nil {
		t.Errorf("it is in %s", place(ids[2]))
	}

	press(s.alice, "trash", 400, ids[3])
	press(s.alice, "seen", 400)
	s.call(nil, "POST", "/api/v1/notifications/messages", `{}`, 401)
	s.call(s.alice, "POST", "/api/v1/notifications/again", `{"mark":"00"}`, 404)
}
