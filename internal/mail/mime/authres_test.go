package mime

import (
	"strings"
	"testing"
)

func TestCheckSender(t *testing.T) {
	const server = "mx.example.org"
	const from = "From: Shop <news@shop.test>\r\n"
	for _, c := range []struct {
		name, header string
		want         SenderCheck
	}{
		{"DMARC", "Authentication-Results: mx.example.org; dmarc=pass header.from=shop.test\r\n" + from, SenderReal},
		{"many results", "Authentication-Results: mx.example.org;\r\n\tdkim=pass header.i=@other.test header.s=x;\r\n spf=pass (sender 1.2.3.4) smtp.mailfrom=x@y.test;\r\n dmarc=pass (p=REJECT sp=REJECT dis=NONE) header.from=Shop.test\r\n" + from, SenderReal},
		{"DKIM", "Authentication-Results: MX.example.org 1; dkim=pass header.d=shop.test\r\n" + from, SenderReal},
		{"DKIM, identity", "Authentication-Results: mx.example.org; dkim=pass header.i=@shop.test\r\n" + from, SenderReal},
		{"the second signature", "Authentication-Results: mx.example.org; dkim=fail header.d=shop.test; dkim=pass header.d=shop.test; dkim=fail header.d=x.test\r\n" + from, SenderReal},
		{"DKIM of the domain above", "Authentication-Results: mx.example.org; dkim=pass header.d=shop.test\r\nFrom: a@mail.shop.test\r\n", SenderReal},
		{"comments everywhere", "Authentication-Results: (a (nested\\) one)) mx.example.org (x) 1 (y) ; (z) dkim (1) = (2) pass (3) header (4) . (5) d (6) = (7) shop.test\r\n" + from, SenderFailed},
		{"comments", "Authentication-Results: (a (nested) one) mx.example.org (x); (z) dkim = (2) pass (3) header.d = \"shop.test\" (dmarc=fail)\r\n" + from, SenderReal},

		{"no header", from, SenderNoResult},
		{"failed", "Authentication-Results: mx.example.org; dmarc=fail header.from=shop.test\r\n" + from, SenderFailed},
		{"DMARC failed, but signed", "Authentication-Results: mx.example.org; dmarc=fail header.from=shop.test; dkim=pass header.d=shop.test\r\n" + from, SenderFailed},
		{"none", "Authentication-Results: mx.example.org; none\r\n" + from, SenderFailed},
		{"SPF only", "Authentication-Results: mx.example.org; spf=pass smtp.mailfrom=shop.test\r\n" + from, SenderFailed},
		{"DMARC of another domain", "Authentication-Results: mx.example.org; dmarc=pass header.from=evil.test\r\n" + from, SenderFailed},
		{"DMARC without a domain", "Authentication-Results: mx.example.org; dmarc=pass\r\n" + from, SenderFailed},
		{"signed by another domain", "Authentication-Results: mx.example.org; dkim=pass header.d=evil.test\r\n" + from, SenderFailed},
		{"signed by a similar domain", "Authentication-Results: mx.example.org; dkim=pass header.d=hop.test\r\n" + from, SenderFailed},
		{"signed below", "Authentication-Results: mx.example.org; dkim=pass header.d=user.shop.test\r\n" + from, SenderFailed},
		{"signed by a public suffix", "Authentication-Results: mx.example.org; dkim=pass header.d=co.uk\r\nFrom: a@shop.co.uk\r\n", SenderFailed},
		{"another server", "Authentication-Results: mx.evil.test; dmarc=pass header.from=shop.test\r\n" + from, SenderNoResult},
		{"the own server only below", "Authentication-Results: other.test; none\r\nAuthentication-Results: mx.example.org; dmarc=pass header.from=shop.test\r\n" + from, SenderNoResult},
		{"the own one first", "Authentication-Results: mx.example.org; dmarc=fail header.from=shop.test\r\nAuthentication-Results: mx.example.org; dmarc=pass header.from=shop.test\r\n" + from, SenderFailed},
		{"without a name", "Authentication-Results: dmarc=pass header.from=shop.test\r\n" + from, SenderNoResult},
		{"two senders", "Authentication-Results: mx.example.org; dmarc=pass header.from=shop.test\r\nFrom: a@shop.test, b@shop.test\r\n", SenderUnclear},
		{"no sender", "Authentication-Results: mx.example.org; dmarc=pass header.from=shop.test\r\n", SenderUnclear},
		{"a sender without an address", "Authentication-Results: mx.example.org; dmarc=pass header.from=shop.test\r\nFrom: Shop\r\n", SenderUnclear},
		{"a result in a comment", "Authentication-Results: mx.example.org; dmarc=fail (; dmarc=pass header.from=shop.test) header.from=shop.test\r\n" + from, SenderFailed},
		{"a result in quotes", "Authentication-Results: mx.example.org; dkim=fail reason=\"x; dkim=pass header.d=shop.test\"\r\n" + from, SenderFailed},
		{"a property twice", "Authentication-Results: mx.example.org; dkim=pass header.d=evil.test header.d=shop.test\r\n" + from, SenderFailed},
		{"an open comment", "Authentication-Results: mx.example.org; dmarc=pass header.from=shop.test (\r\n" + from, SenderNoResult},
		{"open quotes", "Authentication-Results: mx.example.org; dmarc=pass header.from=\"shop.test\r\n" + from, SenderNoResult},
		{"DMARC twice", "Authentication-Results: mx.example.org; dmarc=fail header.from=shop.test; dmarc=pass header.from=shop.test\r\n" + from, SenderNoResult},
		{"words after the name", "Authentication-Results: mx.example.org evil dmarc=pass; dmarc=pass header.from=shop.test\r\n" + from, SenderNoResult},
		{"too long", "Authentication-Results: mx.example.org; dmarc=pass header.from=shop.test (" + strings.Repeat("x ", maxAuthResults) + ")\r\n" + from, SenderNoResult},
	} {
		if got := Parse([]byte(c.header + "\r\nx")).CheckSender(server); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	m := Parse([]byte("Authentication-Results: spf=pass (sender IP is 192.0.2.1)\r\n smtp.mailfrom=shop.test; dkim=pass (signature was verified)\r\n header.d=shop.test;dmarc=pass action=none header.from=shop.test;compauth=pass reason=100\r\n" + from + "\r\nx"))
	if got := m.CheckSender(UnnamedServer); got != SenderReal {
		t.Errorf("Microsoft: %s", got)
	}
	named := Parse([]byte("Authentication-Results: -; dmarc=pass header.from=shop.test\r\n" + from + "\r\nx"))
	if got := named.CheckSender(UnnamedServer); got != SenderNoResult {
		t.Errorf("a server that calls itself nameless: %s", got)
	}
	if got := m.CheckSender(""); got != SenderNoServer {
		t.Errorf("without a server: %s", got)
	}
	if r, ok := m.Checks(UnnamedServer); !ok || r.SPF != "pass" || r.DKIM != "pass" || r.DMARC != "pass" {
		t.Errorf("results %+v", r)
	}
	if m := Parse([]byte("Return-Path: <bounce@shop.test>\r\n\r\nx")); m.ReturnPath != "bounce@shop.test" {
		t.Errorf("Return-Path %q", m.ReturnPath)
	}
}

func FuzzAuthResults(f *testing.F) {
	f.Add("mx.example.org; dmarc=pass header.from=shop.test", "evil.test")
	f.Add(`a 1 (x (y)); dkim=pass reason="a\"b;c" header.d = b.test`, "b.test")
	f.Add("spf=pass (x) smtp.mailfrom=a;dkim=none", "")
	f.Fuzz(func(t *testing.T, value, domain string) {
		r, ok := ParseAuthResults(value)
		if ok && r.Server == "" {
			t.Errorf("%q has no server", value)
		}
		// Nothing passes if the word is not there.
		m := Message{From: []Address{{Addr: "a@" + domain}}, authResults: value}
		if m.CheckSender("x") == SenderReal && (!strings.Contains(strings.ToLower(value), "pass") || !strings.Contains(strings.ToLower(value), "x")) {
			t.Errorf("%q passes for %q", value, domain)
		}
	})
}
