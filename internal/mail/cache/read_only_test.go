package cache

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/search"
)

// TestSeenHere counts a message as read if the server or Scrinium says so, everywhere
// that this matters.
func TestSeenHere(t *testing.T) {
	e := convEnv(t)
	s, ctx, inbox := e.store, t.Context(), e.boxes["1/INBOX"]
	read := mail(1, "Bob", "a")
	read.Flags = Flags{`\Seen`}
	e.save("1/INBOX", read, mail(2, "Bob", "b", "a"), mail(3, "Bob", "c", "a")) // these are their ids, too
	if err := s.SetBookmark(ctx, inbox, Bookmark{UIDValidity: 1, UIDNext: 4}); err != nil {
		t.Fatal(err)
	}
	e.exec(`INSERT INTO seen_here (user_id, message_id) VALUES (2, 3)`) // someone else has read the third one
	if changed, err := s.MarkHere(ctx, 1, []int64{1, 2}, true); err != nil || !changed {
		t.Fatalf("changed %v, %v", changed, err)
	}
	if changed, err := s.MarkHere(ctx, 1, []int64{2}, true); err != nil || changed {
		t.Errorf("once more: changed %v, %v", changed, err)
	}

	show := func(id int64, seen, onServer bool) string { return fmt.Sprintf("%d:%v/%v", id, seen, onServer) }
	check := func(what string, got []string, want string) {
		t.Helper()
		if strings.Join(got, " ") != want {
			t.Errorf("%s: %s, want %s", what, strings.Join(got, " "), want)
		}
	}
	const all = "3:false/false 2:true/false 1:true/true"
	lines := func(p Page, err error) (out []string) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range p.Messages {
			out = append(out, show(m.ID, m.Seen, m.SeenOnServer))
		}
		return out
	}
	members := func(p Page, err error) (out []string) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range p.Messages {
			for _, x := range m.Conversation.Members {
				out = append(out, show(x.ID, x.Seen, x.SeenOnServer))
			}
		}
		return out
	}
	check("folder", lines(s.Messages(ctx, 1, inbox, false, Part{Limit: 10})), all)
	check("unified inbox", lines(s.View(ctx, 1, 0, AllInboxes, false, Part{Limit: 10})), all)
	check("conversations", members(s.Messages(ctx, 1, inbox, true, Part{Limit: 10})), all)
	check("unified conversations", members(s.View(ctx, 1, 0, AllInboxes, true, Part{Limit: 10})), all)
	together, err := s.Conversation(ctx, 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	var states []string
	for i := range together {
		m := together[len(together)-1-i]
		states = append(states, show(m.ID, m.Seen, m.SeenOnServer))
	}
	check("conversation", states, all)

	find := func(text string) (search.Query, Page) {
		t.Helper()
		q, err := search.Parse(text, time.UTC)
		if err != nil {
			t.Fatal(err)
		}
		p, err := s.Search(ctx, 1, q, Scope{}, Part{Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		return q, p
	}
	for text, want := range map[string]string{"is:unread": "3:false/false", "is:read": "2:true/false 1:true/true", "-is:unread": "2:true/false 1:true/true"} {
		_, p := find(text)
		check(text, lines(p, nil), want)
	}
	q, _ := find("is:unread word")
	ids, _, err := s.MatchTexts(ctx, 1, Target{ID: inbox, AccountID: 1}, 1, q, map[int][]uint32{1: {1, 2, 3}}, 10)
	if err != nil || fmt.Sprint(ids) != "[3]" {
		t.Errorf("unread with a word in the text: %v, %v", ids, err)
	}

	unread := func() int {
		t.Helper()
		boxes, err := s.Mailboxes(ctx, 1)
		if err != nil {
			t.Fatal(err)
		}
		for _, b := range boxes {
			if b.ID == inbox {
				return b.Unread
			}
		}
		return -1
	}
	if n := unread(); n != 1 {
		t.Errorf("%d unread", n)
	}
	news, err := s.StillNew(ctx, 1, 1, []int64{1, 2, 3})
	if err != nil || len(news) != 1 || news[0].ID != 3 {
		t.Errorf("still new: %+v, %v", news, err)
	}

	// The sync changes the flags, and leaves this alone.
	if _, err := s.UpdateFlags(ctx, inbox, []FlagUpdate{{UID: 2, Flags: Flags{`\Flagged`}}, {UID: 3, Flags: Flags{`\Seen`}}}); err != nil {
		t.Fatal(err)
	}
	check("after a sync", lines(s.Messages(ctx, 1, inbox, false, Part{Limit: 10})), "3:true/true 2:true/false 1:true/true")
	if changed, err := s.MarkHere(ctx, 1, []int64{1, 2}, false); err != nil || !changed {
		t.Errorf("marked as unread: changed %v, %v", changed, err)
	}
	check("marked as unread", lines(s.Messages(ctx, 1, inbox, false, Part{Limit: 10})), "3:true/true 2:false/false 1:true/true")
}
