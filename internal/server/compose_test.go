package server

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/mail/send"
)

func (s *accountServer) upload(who *http.Cookie, draftID int64, name string, size, want int) *httptest.ResponseRecorder {
	s.t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	form.WriteField("draftId", fmt.Sprint(draftID)) //nolint:errcheck
	file, _ := form.CreateFormFile("file", name)
	file.Write(make([]byte, size)) //nolint:errcheck
	form.Close()
	req := httptest.NewRequest("POST", "/api/v1/uploads", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	req.Header.Set("Origin", "http://"+req.Host)
	req.AddCookie(who)
	rec := httptest.NewRecorder()
	s.h.ServeHTTP(rec, req)
	if rec.Code != want {
		s.t.Fatalf("upload: %d %s, want %d", rec.Code, rec.Body, want)
	}
	return rec
}

func TestReplyAndForwardDrafts(t *testing.T) {
	t.Parallel()
	s, ids := openServer(t, "Message-ID: <a@test>\n"+withParts)
	reply := decode[send.Draft](t, s.call(s.alice, "POST", "/api/v1/drafts", fmt.Sprintf(`{"mode":"reply","messageId":%d}`, ids[0]), 201))
	if reply.To != "Bob <bob@example.test>" || reply.Subject != "Re: Parts" || !strings.HasSuffix(reply.Text, "Bob <bob@example.test> wrote:\n> Hi\n") ||
		reply.AccountID == 0 || len(reply.Attachments) != 0 {
		t.Errorf("reply = %+v", reply)
	}
	var refs string
	if err := s.db.QueryRow(`SELECT in_reply_to || ' ' || refs FROM drafts WHERE id = ?`, reply.ID).Scan(&refs); err != nil || refs != "a@test a@test" {
		t.Errorf("references = %q, %v", refs, err)
	}
	forward := decode[send.Draft](t, s.call(s.alice, "POST", "/api/v1/drafts", fmt.Sprintf(`{"mode":"forward","messageId":%d}`, ids[0]), 201))
	if forward.To != "" || forward.Subject != "Fwd: Parts" || len(forward.Attachments) != 3 || forward.Attachments[2].Name != "Büro.html" {
		t.Errorf("forward = %+v", forward)
	}
	s.call(s.bob, "POST", "/api/v1/drafts", fmt.Sprintf(`{"mode":"reply","messageId":%d}`, ids[0]), 404)
	s.call(s.alice, "POST", "/api/v1/drafts", `{"mode":"other"}`, 400)
}

func TestDraftsAndOutboxAPI(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	a := decode[accounts.Account](t, s.call(s.alice, "POST", "/api/v1/accounts", newAccount, 201))
	if !a.Mail.SaveSent {
		t.Error("copies of sent mail should be on by default")
	}
	d := decode[send.Draft](t, s.call(s.alice, "POST", "/api/v1/drafts", fmt.Sprintf(`{"accountId":%d}`, a.ID), 201))
	path := fmt.Sprint("/api/v1/drafts/", d.ID)

	u := decode[send.Upload](t, s.upload(s.alice, d.ID, "a.txt", 600, 201))
	s.upload(s.alice, d.ID, "b.txt", 600, 413) // the test's limit is 1000
	s.upload(s.alice, d.ID, "c.txt", 200_000, 413)
	s.upload(s.bob, d.ID, "d.txt", 1, 404)
	s.call(s.alice, "POST", "/api/v1/uploads", `{}`, 400)

	content := func(to string) string {
		return fmt.Sprintf(`{"senderId":%d,"to":%q,"subject":"Hi","text":"%s"}`, a.Mail.Senders[0].ID, to, strings.Repeat("x", 100_000))
	}
	s.call(s.alice, "PUT", path, content("nobody"), 204)
	send1 := fmt.Sprintf(`{"draftId":%d}`, d.ID)
	refused := decode[errorResponse](t, s.call(s.alice, "POST", "/api/v1/messages/send", send1, 400))
	if text := refused.Error.String(); text != `To: "nobody" is not an email address.` {
		t.Errorf("error = %s", text)
	}
	s.call(s.alice, "PUT", path, content("bob@x.test"), 204)
	got := decode[send.Draft](t, s.call(s.alice, "GET", path, "", 200))
	if got.To != "bob@x.test" || len(got.Attachments) != 1 || got.Attachments[0] != u {
		t.Errorf("draft = %+v", got.Attachments)
	}
	for _, c := range [][3]string{{"GET", path, ""}, {"PUT", path, "{}"}, {"DELETE", path, ""}, {"POST", "/api/v1/messages/send", send1},
		{"DELETE", fmt.Sprint("/api/v1/uploads/", u.ID), ""}} {
		s.call(s.bob, c[0], c[1], c[2], 404)
	}

	s.call(s.alice, "POST", "/api/v1/messages/send", send1, 202)
	s.call(s.alice, "POST", "/api/v1/messages/send", send1, 404) // a second click
	s.call(s.alice, "PUT", path, "{}", 404)
	if list := decode[[]send.Summary](t, s.call(s.alice, "GET", "/api/v1/drafts", "", 200)); len(list) != 0 {
		t.Errorf("drafts = %+v", list)
	}
	outbox := decode[[]send.Item](t, s.call(s.alice, "GET", "/api/v1/outbox", "", 200))
	if len(outbox) != 1 || outbox[0].To != "bob@x.test" || outbox[0].State != send.Queued {
		t.Fatalf("outbox = %+v", outbox)
	}
	if list := decode[[]send.Item](t, s.call(s.bob, "GET", "/api/v1/outbox", "", 200)); len(list) != 0 {
		t.Errorf("bob sees %+v", list)
	}
	item := fmt.Sprint("/api/v1/outbox/", outbox[0].ID)
	s.call(s.bob, "POST", item+"/retry", "", 404)
	s.call(s.bob, "POST", item+"/edit", "", 404)
	s.call(s.bob, "DELETE", item, "", 404)
	s.call(s.alice, "POST", item+"/retry", "", 204)
	s.call(s.alice, "DELETE", fmt.Sprint("/api/v1/accounts/", a.ID), "", 409)
	s.call(s.alice, "POST", item+"/edit", "", 200)
	s.call(s.alice, "GET", path, "", 200)
	s.call(s.alice, "DELETE", path, "", 204)
	s.call(s.alice, "DELETE", item, "", 404)
	s.call(s.alice, "DELETE", fmt.Sprint("/api/v1/accounts/", a.ID), "", 204)
	for _, p := range []string{"/api/v1/drafts", "/api/v1/outbox", "/api/v1/addresses?q=a"} {
		s.call(nil, "GET", p, "", 401)
	}
}

func TestSendersAPI(t *testing.T) {
	t.Parallel()
	s, ids := openServer(t,
		"From: bob@x.test\nTo: Shop+1 <shop+1@example.test>, alice+x@example.test\nCc: carol@x.test\nSubject: A\n\nHi\n\n-- \nBob",
		"From: bob@x.test\nTo: list@x.test\nDelivered-To: shop@example.test\nSubject: B\n\nHi")
	a := decode[[]accounts.Account](t, s.call(s.alice, "GET", "/api/v1/accounts", "", 200))[0]
	senders := fmt.Sprintf("/api/v1/accounts/%d/senders", a.ID)
	shop := decode[accounts.Sender](t, s.call(s.alice, "POST", senders, `{"address":"shop@example.test","name":"Shop","signature":"Shop\nTel. 1"}`, 201))
	path := fmt.Sprint(senders, "/", shop.ID)
	for _, c := range [][3]string{{"POST", senders, `{"address":"x@x.test"}`}, {"PATCH", path, `{"name":"x"}`}, {"DELETE", path, ""}} {
		s.call(s.bob, c[0], c[1], c[2], 404)
		s.call(nil, c[0], c[1], c[2], 401)
	}
	s.call(s.alice, "POST", senders, `{"address":"SHOP@example.test"}`, 400)
	s.call(s.alice, "DELETE", fmt.Sprint(senders, "/", a.Mail.Senders[0].ID), "", 400)

	draft := func(mode string, id int64) send.Draft {
		return decode[send.Draft](t, s.call(s.alice, "POST", "/api/v1/drafts", fmt.Sprintf(`{"mode":%q,"messageId":%d,"accountId":%d}`, mode, id, a.ID), 201))
	}
	all := draft("replyAll", ids[0])
	if all.SenderID != shop.ID || all.Cc != "carol@x.test" || !strings.HasPrefix(all.Text, "\n\n-- \nShop\nTel. 1\n\n") || !strings.HasSuffix(all.Text, "wrote:\n> Hi\n") {
		t.Errorf("reply to all = %+v", all)
	}
	if d := draft("forward", ids[1]); d.SenderID != shop.ID {
		t.Errorf("forward = %+v", d)
	}
	if d := draft("new", 0); d.SenderID != a.Mail.Senders[0].ID || d.Text != "" {
		t.Errorf("new = %+v", d)
	}
	s.call(s.alice, "PATCH", path, `{"default":true}`, 200)
	if d := draft("new", 0); d.SenderID != shop.ID || d.Text != "\n\n-- \nShop\nTel. 1" {
		t.Errorf("new with another default = %+v", d)
	}
	s.call(s.alice, "DELETE", path, "", 204)
	s.call(s.alice, "DELETE", path, "", 404)

	// A new message comes from the address that was asked for. One that is gone does not count.
	from := func(id int64) int64 {
		return decode[send.Draft](t, s.call(s.alice, "POST", "/api/v1/drafts", fmt.Sprintf(`{"accountId":%d,"senderId":%d}`, a.ID, id), 201)).SenderID
	}
	s.call(s.alice, "POST", senders, `{"address":"club@example.test"}`, 201)
	addresses := decode[[]accounts.Account](t, s.call(s.alice, "GET", "/api/v1/accounts", "", 200))[0].Mail.Senders
	for _, sender := range addresses {
		if got := from(sender.ID); got != sender.ID || len(addresses) < 2 {
			t.Errorf("from %+v: %d", sender, got)
		}
	}
	if got, usual := from(999), from(0); got != usual || usual == 0 {
		t.Errorf("from an address that is gone: %d, usually %d", got, usual)
	}
}

func TestFormatting(t *testing.T) {
	t.Parallel()
	s, ids := openServer(t, "From: bob@x.test\nSubject: x\nContent-Type: text/html\n\n<p>I <b>like</b> it</p>")
	create := func(body string) send.Draft {
		t.Helper()
		return decode[send.Draft](t, s.call(s.alice, "POST", "/api/v1/drafts", body, 201))
	}
	answer := fmt.Sprintf(`{"mode":"reply","messageId":%d}`, ids[0])
	if d := create(answer); d.Rich != nil || !strings.Contains(d.Text, "> I like it") {
		t.Errorf("off by default: %q %v", d.Text, d.Rich)
	}
	s.call(s.alice, "PATCH", "/api/v1/preferences", `{"formatting":true}`, 200)
	if d := create(answer); d.Rich == nil || !strings.Contains(d.Text, "> I *like* it") {
		t.Errorf("turned on: %q", d.Text)
	}

	convert := func(body string) converted {
		t.Helper()
		return decode[converted](t, s.call(s.alice, "POST", "/api/v1/drafts/convert", body, 200))
	}
	if c := convert(`{"text":"a\n> b"}`); !c.Plain || c.Text != "a\n> b" || len(c.Rich) != 2 || c.Rich[1].Quote != 1 {
		t.Errorf("text: %+v", c)
	}
	if c := convert(`{"html":"<p>a <b>b</b><script>x</script></p>"}`); c.Plain || c.Text != "a *b*" {
		t.Errorf("html: %+v", c)
	}
	if c := convert(`{"rich":[{"kind":"heading","spans":[{"text":"a","link":"javascript:x"}]}]}`); c.Plain || c.Text != "a" || c.Rich[0].Spans[0].Link != "" {
		t.Errorf("rich: %+v", c)
	}
	s.call(s.alice, "POST", "/api/v1/drafts/convert", `{}`, 400)
	s.call(s.alice, "POST", "/api/v1/drafts/convert", `{"text":"`+strings.Repeat(`x\n`, 6000)+`"}`, 400)
}

// TestImagesForTheText uploads them as the editor does, and gets them back to show them.
func TestImagesForTheText(t *testing.T) {
	t.Parallel()
	s := newAccountServer(t, testBox(t))
	s.call(s.alice, "POST", "/api/v1/accounts", newAccount, 201)
	d := decode[send.Draft](t, s.call(s.alice, "POST", "/api/v1/drafts", `{}`, 201))
	add := func(who *http.Cookie, data string) *httptest.ResponseRecorder {
		body := fmt.Sprintf("--b\r\nContent-Disposition: form-data; name=\"draftId\"\r\n\r\n%d\r\n--b\r\nContent-Disposition: form-data; name=\"image\"; filename=\"/home/alice/Lisbon.png\"\r\nContent-Type: image/png\r\n\r\n%s\r\n--b--\r\n", d.ID, data)
		req := httptest.NewRequest("POST", "/api/v1/uploads", strings.NewReader(body))
		req.Header.Set("Content-Type", "multipart/form-data; boundary=b")
		req.Header.Set("Origin", "http://"+req.Host)
		req.AddCookie(who)
		rec := httptest.NewRecorder()
		s.h.ServeHTTP(rec, req)
		return rec
	}
	var data bytes.Buffer
	if err := png.Encode(&data, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	rec := add(s.alice, data.String())
	u := decode[send.Upload](t, rec)
	if rec.Code != 201 || u.Name != "image.png" || u.Type != "image/png" {
		t.Errorf("upload: %d %+v", rec.Code, u)
	}
	path := fmt.Sprint("/api/v1/uploads/", u.ID)
	got := s.call(s.alice, "GET", path, "", 200)
	if h := got.Header(); !bytes.Equal(got.Body.Bytes(), data.Bytes()) || h.Get("Content-Type") != "image/png" || !strings.HasPrefix(h.Get("Content-Disposition"), "inline") || !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("file: %v", h)
	}
	s.call(s.bob, "GET", path, "", 404)
	if rec := add(s.bob, data.String()); rec.Code != 404 {
		t.Errorf("bob: %d", rec.Code)
	}
	if rec := add(s.alice, `<svg xmlns="http://www.w3.org/2000/svg"/>`); rec.Code != 400 || !strings.Contains(rec.Body.String(), `"code":"noImage"`) {
		t.Errorf("an SVG: %d %s", rec.Code, rec.Body)
	}
	// A file that could be a page is only saved.
	page := decode[send.Upload](t, s.upload(s.alice, d.ID, "x.html", 10, 201))
	if h := s.call(s.alice, "GET", fmt.Sprint("/api/v1/uploads/", page.ID), "", 200).Header(); h.Get("Content-Type") != "application/octet-stream" || !strings.HasPrefix(h.Get("Content-Disposition"), "attachment") {
		t.Errorf("a page: %v", h)
	}
}
