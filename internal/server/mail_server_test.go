package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"

	"github.com/juggle55/scrinium/internal/mail/find"
)

func TestFindMailServer(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	s.opts.MailFinder = &find.Finder{
		LookupMX: func(_ context.Context, name string) ([]*net.MX, error) {
			if name == "company.test" {
				return []*net.MX{{Host: "aspmx.l.google.com."}}, nil
			}
			return nil, errors.New("no such record")
		},
		LookupSRV: func(_ context.Context, service, _, name string) (string, []*net.SRV, error) {
			if service == "imaps" && name == "own.test" {
				return "", []*net.SRV{{Target: "mail.own.test.", Port: 993}}, nil
			}
			return "", nil, errors.New("no such record")
		},
	}
	s.h = New(s.opts)
	const path = "/api/v1/accounts/mail-server"
	for of, want := range map[string]string{
		"ann@Company.test": `{"exchangers":["aspmx.l.google.com"]}`,
		"own.test":         `{"exchangers":[],"imap":{"host":"mail.own.test","port":993,"security":"tls"}}`,
		"ann@nothing.test": `{"exchangers":[]}`,
	} {
		if got := strings.TrimSpace(s.call(s.alice, "POST", path, fmt.Sprintf(`{"of":%q}`, of), 200).Body.String()); got != want {
			t.Errorf("%s: %s", of, got)
		}
	}
	for _, bad := range []string{"", "ann", "https://own.test/", "own.test:80"} {
		s.call(s.alice, "POST", path, fmt.Sprintf(`{"of":%q}`, bad), 400)
	}
	s.call(nil, "POST", path, `{"of":"own.test"}`, 401)
}
