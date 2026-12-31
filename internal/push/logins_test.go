package push

import (
	"testing"

	"net/netip"

	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/auth/authtest"
)

const firefox = "Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0"

func TestNewLoginIsAnnounced(t *testing.T) {
	t.Parallel()
	const advice = "Was it not you? Log the device out in the settings, and change your password."
	e := newEnv(t)
	authtest.AddUser(t, e.db, "bob")
	bob, err := e.auth.Login(t.Context(), "bob", "correct horse battery", auth.Client{IP: netip.MustParseAddr("1.2.3.4")})
	e.must(err)
	e.service.NewLogin(bob.User.ID, bob.ID, firefox) // has no devices, and it is not alice's business
	e.service.NewLogin(1, 7, firefox)
	e.eventually("New login: Firefox, Linux|" + advice + "|/settings/security")
	e.service.NewLogin(1, 8, "<script>")
	e.eventually("New login: Firefox, Linux|" + advice + "|/settings/security\nNew login: an unknown browser|" + advice + "|/settings/security")
}

func TestWrongCodesAreAnnounced(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.service.WrongCodes(2) // nobody
	e.service.WrongCodes(1)
	e.eventually("Someone may know your password|It was right, but the codes after it were wrong several times. Was it not you? Change your password.|/settings/security")
}

// The same as in web/src/deviceName.test.ts, as far as the server can know it.
func TestDeviceName(t *testing.T) {
	t.Parallel()
	for ua, want := range map[string]string{
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_4 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.4 Mobile/15E148 Safari/604.1": "Safari, iPhone",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18_4 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148":                           "iPhone",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36":                   "Chrome, Mac",
		"Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Mobile Safari/537.36":                         "Chrome, Android",
		"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36 Edg/140.0.0.0":           "Edge, Windows",
		firefox:          "Firefox, Linux",
		"something else": "",
	} {
		if got := deviceName(ua); got != want {
			t.Errorf("%s: %q, want %q", ua, got, want)
		}
	}
}
