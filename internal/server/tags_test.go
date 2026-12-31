package server

import (
	"fmt"
	"testing"

	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/tags"
)

func TestTags(t *testing.T) {
	t.Parallel()
	s, alice, bob := newRouteServer(t)
	say := func() string {
		out := ""
		list := decode[tagList](t, s.call(s.alice, "GET", "/api/v1/tags", "", 200))
		for _, x := range list.Tags {
			out += fmt.Sprintf("%s(%s):%d ", x.Name, x.Keyword, x.Unread)
		}
		return out + fmt.Sprint(list.Found)
	}
	s.call(s.alice, "DELETE", alice.fill("/api/v1/tags/$tag"), "", 200)
	if got := say(); got != "[]" {
		t.Errorf("at first: %s", got)
	}
	// What other programs have set is offered, but nothing of what they keep for themselves.
	if _, err := s.db.Exec(`UPDATE messages SET seen = 0, flags = 'Holiday $Label2 $Forwarded', keywords = '$label2 holiday' WHERE id = ?`, alice["$message"]); err != nil {
		t.Fatal(err)
	}
	if got := say(); got != "[$label2 holiday]" {
		t.Errorf("found: %s", got)
	}
	work := decode[tags.Tag](t, s.call(s.alice, "POST", "/api/v1/tags", `{"name":"Work","color":"#112233","keyword":"$label2"}`, 201))
	tax := decode[tags.Tag](t, s.call(s.alice, "POST", "/api/v1/tags", `{"name":"Tax","color":"#112233"}`, 201))
	s.call(s.alice, "POST", "/api/v1/tags", `{"name":"TAX","color":"#112233"}`, 400)
	s.call(s.alice, "PUT", "/api/v1/tags/order", fmt.Sprintf(`{"ids":[%d,%d]}`, tax.ID, work.ID), 204)
	s.call(s.alice, "PUT", "/api/v1/tags/order", fmt.Sprintf(`{"ids":[%d,%d]}`, tax.ID, tax.ID), 400)
	s.call(s.alice, "PUT", fmt.Sprint("/api/v1/tags/", work.ID), `{"name":"Office","color":"#445566"}`, 204)
	if got := say(); got != "Tax(tax):0 Office($label2):1 [holiday]" {
		t.Errorf("after changes: %s", got)
	}
	page := decode[cache.Page](t, s.call(s.alice, "GET", fmt.Sprintf("/api/v1/tags/%d/messages?grouped=1", work.ID), "", 200))
	if len(page.Messages) != 1 || fmt.Sprint(page.Messages[0].ID) != alice["$message"] || fmt.Sprint(page.Messages[0].Keywords) != "[$label2 holiday]" {
		t.Errorf("%+v", page)
	}

	// The tag has to be the user's own, like the message.
	action := func(tag, message string) string {
		return fmt.Sprintf(`{"ids":[%s],"action":"tag","tagId":%s}`, message, tag)
	}
	s.call(s.alice, "POST", "/api/v1/messages/actions", action(bob["$tag"], alice["$message"]), 404)
	s.call(s.alice, "POST", "/api/v1/messages/actions", action("0", alice["$message"]), 404)
	if r := decode[actionResults](t, s.call(s.alice, "POST", "/api/v1/messages/actions", action(fmt.Sprint(tax.ID), bob["$message"]), 200)); r.Results[0].OK {
		t.Errorf("a message of bob: %+v", r)
	}
	// Nothing answers there, so the tag stays: the messages would keep the keyword.
	if _, err := s.db.Exec(`UPDATE mail_settings SET imap_port = 1`); err != nil {
		t.Fatal(err)
	}
	if left := decode[removedTag](t, s.call(s.alice, "DELETE", fmt.Sprintf("/api/v1/tags/%d?messages=1", work.ID), "", 200)).Left; left != 1 {
		t.Errorf("%d are left", left)
	}
	if got := say(); got != "Tax(tax):0 Office($label2):1 [holiday]" {
		t.Errorf("not deleted: %s", got)
	}
	s.call(s.alice, "DELETE", fmt.Sprint("/api/v1/tags/", work.ID), "", 200)
	s.call(s.alice, "GET", fmt.Sprintf("/api/v1/tags/%d/messages", work.ID), "", 404)
	if got := say(); got != "Tax(tax):0 [holiday]" {
		t.Errorf("deleted: %s", got)
	}
}
