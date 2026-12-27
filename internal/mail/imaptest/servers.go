package imaptest

import (
	"crypto/rand"
	"fmt"
	"os"
	"strings"
	"testing"
)

// Server is a real mail server, with a user of its own for the test. It creates users when they log
// in for the first time.
type Server struct {
	Name           string // GreenMail or Dovecot
	Port           int
	Addr           string // with the port
	User, Password string
}

// EachServer runs a test on the mail servers of `make services-up`. The name of the user begins with
// what the test is about. The variables SCRINIUM_TEST_GREENMAIL and SCRINIUM_TEST_DOVECOT say that
// they run; without them, there is nothing to test with.
func EachServer(t *testing.T, about string, test func(t *testing.T, s Server)) {
	for _, s := range []struct {
		name, setting, password string
		port                    int
	}{{"GreenMail", "SCRINIUM_TEST_GREENMAIL", "x", 3143}, {"Dovecot", "SCRINIUM_TEST_DOVECOT", "pass", 31143}} {
		t.Run(s.name, func(t *testing.T) {
			if os.Getenv(s.setting) == "" {
				t.Skip("it is not running, start it with: make services-up")
			}
			test(t, Server{s.name, s.port, fmt.Sprint("localhost:", s.port), about + strings.ToLower(rand.Text()), s.password})
		})
	}
}
