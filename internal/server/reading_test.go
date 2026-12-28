package server

import (
	"fmt"
	"strings"
	"testing"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/mail/mime"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
)

func TestReadingAPI(t *testing.T) {
	t.Parallel()
	const (
		signed = "Return-Path: <bounce@shop.test>\nAuthentication-Results: mx.own.test; dmarc=pass header.from=shop.test; spf=pass\n"
		html   = "From: Shop <News@shop.test>\nSubject: Re: x\nContent-Type: text/html\n\n<p>Answer</p><img src=\"http://shop.test/a.png\"><blockquote type=\"cite\">Earlier</blockquote><script>evil()</script>"
	)
	messages := []string{signed + html, "Authentication-Results: mx.evil.test; dmarc=pass header.from=shop.test\n" + html, "From: a@x.test\nSubject: Re: x\n\nYes\n\nAnn wrote:\n> Hi"}
	for i := range 8 {
		messages = append(messages, fmt.Sprintf("Authentication-Results: mx.own.test; dmarc=none\nFrom: a@d%d.test\n\nx", i))
	}
	s, ids := openServer(t, messages...)
	open := func(i int) messageResponse {
		t.Helper()
		return decode[messageResponse](t, s.call(s.alice, "GET", fmt.Sprint("/api/v1/messages/", ids[i]), "", 200))
	}
	account := decode[[]accounts.Account](t, s.call(s.alice, "GET", "/api/v1/accounts", "", 200))[0]
	path := fmt.Sprintf("/api/v1/accounts/%d/auth-server", account.ID)

	if m := open(0); m.SenderCheck != mime.SenderNoServer || m.SenderListed || m.Origin.Server != "" || m.Origin.SPF != "" || m.Origin.ReturnPath != "bounce@shop.test" || !strings.Contains(m.HTML, mime.Folded) {
		t.Errorf("before: %+v", m)
	}
	if m := open(2); m.Text != "Yes" || m.EarlierText != "Ann wrote:\n> Hi" {
		t.Errorf("text %q, %q", m.Text, m.EarlierText)
	}
	found := decode[mailsync.AuthServer](t, s.call(s.alice, "GET", path, "", 200))
	if found.Server != "mx.own.test" || found.Messages != 11 || found.Named != 9 {
		// One of eleven is forged, which is just within what is allowed.
		t.Fatalf("found %+v", found)
	}
	s.call(s.alice, "PUT", path, `{"server":"mx.evil.test"}`, 409)
	s.call(s.bob, "GET", path, "", 404)
	s.call(s.bob, "PUT", path, `{"server":""}`, 404)
	s.call(s.alice, "PUT", path, `{"server":"mx.own.test"}`, 204)

	s.call(s.alice, "POST", "/api/v1/image-senders", `{"address":"nonsense"}`, 400)
	s.call(s.alice, "POST", "/api/v1/image-senders", `{"address":"news@SHOP.test"}`, 204)
	s.call(s.alice, "POST", "/api/v1/image-senders", `{"address":"news@shop.test"}`, 204)
	if list := decode[[]string](t, s.call(s.alice, "GET", "/api/v1/image-senders", "", 200)); len(list) != 1 || list[0] != "news@shop.test" {
		t.Errorf("senders %q", list)
	}
	if list := decode[[]string](t, s.call(s.bob, "GET", "/api/v1/image-senders", "", 200)); len(list) != 0 {
		t.Errorf("bob sees %q", list)
	}
	if m := open(0); m.SenderCheck != mime.SenderReal || !m.SenderListed || m.Origin.DMARC != "pass" || m.Origin.SPF != "pass" || m.Origin.Server != "mx.own.test" {
		t.Errorf("real: %+v", m)
	}
	if m := open(1); m.SenderCheck != mime.SenderNoResult || !m.SenderListed || m.Origin.DMARC != "" {
		t.Errorf("forged: %+v", m)
	}
	s.call(s.alice, "DELETE", "/api/v1/image-senders", `{"address":"News@shop.test"}`, 204)
	if m := open(0); m.SenderListed {
		t.Error("still listed")
	}
	s.call(s.alice, "PUT", path, `{"server":""}`, 204)
	if m := open(0); m.SenderCheck != mime.SenderNoServer {
		t.Errorf("after ending the trust: %s", m.SenderCheck)
	}

	// The original is text, whatever it says.
	source := fmt.Sprintf("/api/v1/messages/%d/source", ids[0])
	rec := s.call(s.alice, "GET", source, "", 200)
	h := rec.Header()
	if !strings.Contains(rec.Body.String(), "<script>evil()</script>") || h.Get("Content-Type") != "text/plain; charset=utf-8" || h.Get("X-Content-Type-Options") != "nosniff" ||
		!strings.Contains(h.Get("Content-Security-Policy"), "sandbox") || h.Get("Cache-Control") != "no-store" || !strings.HasPrefix(h.Get("Content-Disposition"), "inline") {
		t.Errorf("source %v\n%s", h, rec.Body)
	}
	if h = s.call(s.alice, "GET", source+"?download=1", "", 200).Header(); h.Get("Content-Disposition") != `attachment; filename=message.eml` || h.Get("Content-Type") != "application/octet-stream" {
		t.Errorf("download %v", h)
	}
	s.call(s.bob, "GET", source, "", 404)
	s.call(nil, "GET", source, "", 401)

	// Another mailbox has another server.
	s.call(s.alice, "PUT", path, `{"server":"mx.own.test"}`, 204)
	s.call(s.alice, "PATCH", fmt.Sprint("/api/v1/accounts/", account.ID), `{"mail":{"username":"other"},"password":"`+mailPassword+`"}`, 200)
	if a := decode[[]accounts.Account](t, s.call(s.alice, "GET", "/api/v1/accounts", "", 200))[0]; a.Mail.AuthServer != "" {
		t.Errorf("the server is still %q", a.Mail.AuthServer)
	}
}
