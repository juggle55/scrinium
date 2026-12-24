package server

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"strings"
	"testing"

	"github.com/juggle55/scrinium/internal/push"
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
	if err := s.db.QueryRow(`SELECT contact, time_zone FROM push_devices JOIN users ON users.id = user_id`).Scan(&contact, &zone); err != nil || contact != "https://example.com" || zone != "Europe/Berlin" {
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
	s := newAccountServer(t, nil)
	s.opts.Devices = push.NewStore(s.db, nil)
	s.h = New(s.opts)
	if n := decode[notificationSettings](t, s.call(s.alice, "GET", "/api/v1/notifications", "", 200)); n.PublicKey != "" {
		t.Errorf("key %q", n.PublicKey)
	}
	s.call(s.alice, "PUT", "/api/v1/notifications/device", deviceBody(t, "https://push.test/x"), 409)
}

func TestVisibility(t *testing.T) {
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
