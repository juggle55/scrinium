package server

import (
	"fmt"
	"net"
	"strings"
	"testing"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/mail/rules"
)

// What happens on the server is tested in package rules.
func TestRulesAPI(t *testing.T) {
	t.Parallel()
	s, _ := openServer(t, "Subject: a\n\nx")
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	a := decode[[]accounts.Account](t, s.call(s.alice, "GET", "/api/v1/accounts", "", 200))[0]
	path := fmt.Sprintf("/api/v1/accounts/%d", a.ID)
	// Another server would get the password.
	s.call(s.alice, "PATCH", path, `{"mail":{"sieveHost":"sieve.example.test"}}`, 400)
	for _, bad := range []string{`{"mail":{"sieveHost":"a b"},"password":"x"}`, `{"mail":{"sievePort":70000},"password":"x"}`, `{"mail":{"sieveSecurity":"maybe"},"password":"x"}`} {
		s.call(s.alice, "PATCH", path, bad, 400)
	}
	s.call(s.alice, "PATCH", path, fmt.Sprintf(`{"mail":{"sieveHost":"127.0.0.1","sievePort":%d},"password":"pass"}`, port), 200)
	page := decode[rules.Page](t, s.call(s.alice, "GET", path+"/rules", "", 200))
	if len(page.Problem) == 0 || page.Problem[0].Code != "rulesUnsupported" || page.Rules == nil || page.Missing == nil {
		t.Errorf("%+v", page)
	}
	if rec := s.call(s.alice, "PUT", path+"/rules", `{"version":"","rules":[{"if":[],"then":{}}],"reply":{}}`, 400); !strings.Contains(rec.Body.String(), "badRule") {
		t.Error(rec.Body)
	}
	s.call(s.alice, "PUT", path+"/rules", `{"version":"","rules":[],"reply":{}}`, 502)
}
