package find

import (
	"context"
	"errors"
	"net"
	"reflect"
	"testing"
	"testing/synctest"
	"time"

	"github.com/juggle55/scrinium/internal/mail/connect"
)

func finder(mx map[string][]*net.MX, srv map[string]*net.SRV) *Finder {
	return &Finder{
		LookupMX: func(_ context.Context, name string) ([]*net.MX, error) {
			if mx[name] == nil {
				return nil, errors.New("no such record")
			}
			return mx[name], nil
		},
		LookupSRV: func(_ context.Context, service, proto, name string) (string, []*net.SRV, error) {
			if s := srv["_"+service+"._"+proto+"."+name]; s != nil {
				return "", []*net.SRV{s}, nil
			}
			return "", nil, errors.New("no such record")
		},
	}
}

func TestFind(t *testing.T) {
	t.Parallel()
	f := finder(map[string][]*net.MX{
		"company.test": {{Host: "ASPMX.l.google.com.", Pref: 1}, {Host: "alt1.aspmx.l.google.com.", Pref: 5}},
		"nomail.test":  {{Host: ".", Pref: 0}}, // RFC 7505
		"many.test":    {{Host: "a.many.test."}, {Host: "b.many.test."}, {Host: "c.many.test."}, {Host: "d.many.test."}, {Host: "e.many.test."}, {Host: "f.many.test."}},
	}, map[string]*net.SRV{
		"_imaps._tcp.own.test":        {Target: "Mail.own.test.", Port: 993},
		"_submissions._tcp.own.test":  {Target: "mail.own.test.", Port: 465},
		"_imaps._tcp.old.test":        {Target: "imap.old.test.", Port: 9993},
		"_submission._tcp.old.test":   {Target: "smtp.old.test.", Port: 587},
		"_imap._tcp.plain.test":       {Target: "imap.plain.test.", Port: 143}, // without encryption
		"_imaps._tcp.none.test":       {Target: ".", Port: 0},
		"_submissions._tcp.none.test": {Target: "<b>.test.", Port: 465},
	})
	for domain, want := range map[string]Found{
		"company.test": {Exchangers: []string{"aspmx.l.google.com", "alt1.aspmx.l.google.com"}},
		"many.test":    {Exchangers: []string{"a.many.test", "b.many.test", "c.many.test", "d.many.test", "e.many.test"}},
		"own.test":     {[]string{}, &Server{"mail.own.test", 993, connect.TLS}, &Server{"mail.own.test", 465, connect.TLS}},
		"old.test":     {[]string{}, &Server{"imap.old.test", 9993, connect.TLS}, &Server{"smtp.old.test", 587, connect.StartTLS}},
		"nomail.test":  {Exchangers: []string{}}, "plain.test": {Exchangers: []string{}}, "none.test": {Exchangers: []string{}}, "nothing.test": {Exchangers: []string{}},
	} {
		if got := f.Find(t.Context(), domain); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v, want %+v", domain, got, want)
		}
	}
}

// A form is waiting, so a name server that says nothing must not take long.
func TestSilentNameServer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		wait := func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }
		f := &Finder{
			LookupMX:  func(ctx context.Context, _ string) ([]*net.MX, error) { return nil, wait(ctx) },
			LookupSRV: func(ctx context.Context, _, _, _ string) (string, []*net.SRV, error) { return "", nil, wait(ctx) },
		}
		start := time.Now()
		if got := f.Find(t.Context(), "x.test"); len(got.Exchangers) != 0 || got.IMAP != nil || got.SMTP != nil {
			t.Errorf("%+v", got)
		}
		if took := time.Since(start); took != timeout {
			t.Errorf("it took %v", took)
		}
	})
}

func TestDomain(t *testing.T) {
	t.Parallel()
	for address, want := range map[string]string{
		"ann@Example.org": "example.org", " example.org ": "example.org", `"a@b"@example.org`: "example.org", "ann@bücher.example": "", "ann": "", "ann@": "",
		"": "", "a b.test": "", "https://x.test/": "", "x.test:80": "", "127.0.0.1/x": "", "ann@xn--bcher-kva.example": "xn--bcher-kva.example",
	} {
		if got := Domain(address); got != want {
			t.Errorf("%q: %q, want %q", address, got, want)
		}
	}
}
