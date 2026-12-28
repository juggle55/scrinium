package server

import (
	"bytes"
	"crypto/x509"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/mail/send"
	"github.com/juggle55/scrinium/internal/mail/unsubscribe"
	"github.com/juggle55/scrinium/internal/shares"
)

// ended reads what a message says about its newsletter.
func (s *accountServer) ended(who *http.Cookie, id int64) *newsletter {
	s.t.Helper()
	return decode[messageResponse](s.t, s.call(who, "GET", fmt.Sprint("/api/v1/messages/", id), "", 200)).Unsubscribe
}

func TestUnsubscribe(t *testing.T) {
	var asked []string
	status := http.StatusOK
	list := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.Method+" "+r.URL.String())
		w.WriteHeader(status)
	}))
	defer list.Close()
	roots := x509.NewCertPool()
	roots.AddCert(list.Certificate())

	const head = "From: Shop <news@shop.test>\nTo: Alice <alice@example.test>\nList-Id: News <news.shop.test>\n"
	link := fmt.Sprintf("List-Unsubscribe: <mailto:off@shop.test?subject=End%%204711&body=now>, <%s/u?who=alice-4711>\nList-Unsubscribe-Post: List-Unsubscribe=One-Click\n", list.URL)
	const signed = "DKIM-Signature: d=shop.test; h=from:list-unsubscribe:list-unsubscribe-post; b=x\nAuthentication-Results: mx.example.org; dkim=pass header.d=shop.test\n"
	s, ids := openServer(t, signed+head+link+"Subject: Signed\n\nx", head+link+"Subject: Unsigned\n\nx", mailWith("Personal"), head+"List-Unsubscribe: <http://shop.test/u>\nSubject: Page\n\nx")
	s.opts.Unsubscribe = unsubscribe.New(func(netip.Addr) bool { return true }, roots)
	s.h = New(s.opts)
	var log bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(before)
	account := s.folders(s.alice)["INBOX"].AccountID
	end := func(id int64, way string, want int) string {
		t.Helper()
		return s.call(s.alice, "POST", fmt.Sprintf("/api/v1/messages/%d/unsubscribe", id), fmt.Sprintf(`{"way":%q}`, way), want).Body.String()
	}

	// Nobody has confirmed a server yet.
	if n := s.ended(s.alice, ids[0]); n == nil || n.OneClick || n.Obstacle != senderNotReal || n.Mail != "off@shop.test" || n.Host != "127.0.0.1" || n.Done != nil {
		t.Errorf("unchecked: %+v", n)
	}
	end(ids[0], "oneClick", 400)
	if _, err := s.db.Exec(`UPDATE mail_settings SET auth_server = 'mx.example.org'`); err != nil {
		t.Fatal(err)
	}
	if n := s.ended(s.alice, ids[0]); !n.OneClick || n.Obstacle != "" {
		t.Errorf("signed: %+v", n)
	}
	if n := s.ended(s.alice, ids[1]); n.OneClick || n.Obstacle != senderNotReal {
		t.Errorf("unsigned: %+v", n)
	}
	if n := s.ended(s.alice, ids[2]); n != nil {
		t.Errorf("no newsletter: %+v", n)
	}
	end(ids[2], "page", 400)
	end(ids[1], "oneClick", 400)
	end(ids[3], "mail", 400)
	end(ids[0], "phone", 400)
	if len(asked) != 0 {
		t.Errorf("asked: %q", asked)
	}

	// The answer of the server decides.
	status = http.StatusNotFound
	if body := end(ids[0], "oneClick", 502); !strings.Contains(body, `"code":"endRefused"`) || s.ended(s.alice, ids[0]).Done != nil {
		t.Errorf("refused: %s", body)
	}
	status = http.StatusOK
	end(ids[0], "oneClick", 200)
	if len(asked) != 2 || asked[1] != "POST /u?who=alice-4711" {
		t.Errorf("asked: %q", asked)
	}
	// It counts for the list, and opening a page afterwards says less.
	end(ids[3], "page", 200)
	for _, id := range []int64{ids[0], ids[1], ids[3]} {
		if n := s.ended(s.alice, id); n.Done == nil || n.Done.Way != accounts.OneClick || n.Done.At == "" {
			t.Errorf("done: %+v", n)
		}
	}

	// A draft, from the address of the newsletter. It has nothing of the message.
	answer := decode[unsubscribeAnswer](t, s.call(s.alice, "POST", fmt.Sprintf("/api/v1/messages/%d/unsubscribe", ids[1]), `{"way":"mail"}`, 200))
	d := decode[send.Draft](t, s.call(s.alice, "GET", fmt.Sprint("/api/v1/drafts/", answer.DraftID), "", 200))
	if d.To != "off@shop.test" || d.Subject != "End 4711" || d.Text != "now" || d.AccountID != account || d.SenderID == 0 || d.Rich != nil {
		t.Errorf("draft: %+v", d)
	}

	// In a read-only account, nothing changes on its server.
	s.call(s.alice, "PATCH", fmt.Sprint("/api/v1/accounts/", account), `{"readOnly":true}`, 200)
	end(ids[0], "oneClick", 200)
	s.call(s.alice, "PATCH", fmt.Sprint("/api/v1/accounts/", account), `{"readOnly":false}`, 200)

	// Others neither see it nor do it.
	s.shareInbox(shares.Mailbox, shares.Write)
	if n := s.ended(s.bob, ids[0]); n != nil {
		t.Errorf("shared: %+v", n)
	}
	s.call(s.bob, "POST", fmt.Sprintf("/api/v1/messages/%d/unsubscribe", ids[0]), `{"way":"oneClick"}`, 403)

	for i := 0; i < 30 && !strings.Contains(end429(s, ids[0]), "endTooMany"); i++ {
	}
	if len(asked) != 20 {
		t.Errorf("%d requests in an hour", len(asked))
	}

	// An answer would tell a spammer that somebody reads there.
	s.act(s.alice, "junk", 0, ids[0])
	if n := s.ended(s.alice, ids[0]); n != nil {
		t.Errorf("junk: %+v", n)
	}
	for _, way := range []string{"oneClick", "mail", "page"} {
		end(ids[0], way, 400)
	}
	if text := log.String(); strings.Contains(text, "4711") || !strings.Contains(text, "127.0.0.1") {
		t.Errorf("the log: %s", text)
	}
}

func end429(s *accountServer, id int64) string {
	r := httptest.NewRequest("POST", fmt.Sprintf("/api/v1/messages/%d/unsubscribe", id), strings.NewReader(`{"way":"oneClick"}`))
	r.Header.Set("Origin", "https://"+r.Host)
	r.AddCookie(s.alice)
	rec := httptest.NewRecorder()
	s.h.ServeHTTP(rec, r)
	return rec.Body.String()
}
