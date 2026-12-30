// Package find looks for the mail servers of a domain. It only asks the name server, and has no
// password: what it finds is a suggestion, and the user decides whether to log in there.
package find

import (
	"context"
	"net"
	"regexp"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/mail/connect"
)

// timeout is for all questions together. Someone is waiting with a form.
const timeout = 5 * time.Second

// mostExchangers is more than a domain needs.
const mostExchangers = 5

// Finder asks a name server. These are fields for the tests.
type Finder struct {
	LookupMX  func(ctx context.Context, name string) ([]*net.MX, error)
	LookupSRV func(ctx context.Context, service, proto, name string) (string, []*net.SRV, error)
}

// New returns a Finder that asks the network.
func New() *Finder {
	return &Finder{LookupMX: net.DefaultResolver.LookupMX, LookupSRV: net.DefaultResolver.LookupSRV}
}

// Server is where to log in.
type Server struct {
	Host     string           `json:"host"`
	Port     int              `json:"port"`
	Security connect.Security `json:"security"`
}

// Found is what a name server says about the mail of a domain.
type Found struct {
	// Exchangers are the hosts that receive its mail. They tell who runs it, such as Google for the
	// domain of a company. The browser knows whose they are, see web/src/presets.ts.
	Exchangers []string `json:"exchangers"`
	// IMAP and SMTP are missing if the domain does not name them (RFC 6186, RFC 8314).
	IMAP *Server `json:"imap,omitempty"`
	SMTP *Server `json:"smtp,omitempty"`
}

// Find never fails: without an answer, it has found nothing. Only servers with encryption count.
func (f *Finder) Find(ctx context.Context, domain string) Found {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	exchangers, imap, smtp := make(chan []string, 1), make(chan *Server, 1), make(chan *Server, 1)
	go func() { exchangers <- f.exchangers(ctx, domain) }()
	go func() { imap <- f.service(ctx, domain, "imaps", connect.TLS) }()
	go func() {
		s := f.service(ctx, domain, "submissions", connect.TLS)
		if s == nil {
			s = f.service(ctx, domain, "submission", connect.StartTLS)
		}
		smtp <- s
	}()
	return Found{<-exchangers, <-imap, <-smtp}
}

func (f *Finder) exchangers(ctx context.Context, domain string) []string {
	out := []string{}                  // not nil: it becomes [] in JSON
	list, _ := f.LookupMX(ctx, domain) // it may have usable ones and an error for the others
	for _, mx := range list {
		if host := name(mx.Host); host != "" && len(out) < mostExchangers {
			out = append(out, host)
		}
	}
	return out
}

func (f *Finder) service(ctx context.Context, domain, service string, security connect.Security) *Server {
	_, list, _ := f.LookupSRV(ctx, service, "tcp", domain)
	if len(list) == 0 || list[0].Port == 0 {
		return nil
	}
	host := name(list[0].Target)
	if host == "" {
		return nil // a single point says that there is no such service
	}
	return &Server{host, int(list[0].Port), security}
}

var validName = regexp.MustCompile(`^([a-z0-9_]([a-z0-9_-]{0,62})\.)+[a-z0-9-]{2,63}$`)

// name returns a host as people write it, or nothing if it is none.
func name(host string) string {
	if host = strings.ToLower(strings.TrimSuffix(host, ".")); !validName.MatchString(host) {
		return ""
	}
	return host
}

// Domain returns that of an address, or of what is one already. It is empty if there is none.
func Domain(address string) string {
	address = strings.TrimSpace(address)
	return name(address[strings.LastIndex(address, "@")+1:])
}
