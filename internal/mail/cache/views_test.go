package cache

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/search"
)

// viewSubjects reads a whole view page by page.
func (e *searchEnv) viewSubjects(user, account int64, v View, grouped bool) string {
	e.t.Helper()
	var out []string
	cursor := ""
	for {
		p, err := e.store.View(e.t.Context(), user, account, v, grouped, Part{Before: cursor, Limit: 2})
		if err != nil {
			e.t.Fatal(err)
		}
		for _, m := range p.Messages {
			out = append(out, m.Subject)
		}
		if cursor = p.NextCursor; cursor == "" {
			return strings.Join(out, " ")
		}
	}
}

// menu describes the views as the menu shows them: unread, and per account.
func (e *searchEnv) menu(user int64) string {
	e.t.Helper()
	list, err := e.store.Views(e.t.Context(), user)
	if err != nil {
		e.t.Fatal(err)
	}
	var out []string
	for _, v := range list {
		var accounts []string
		for _, a := range v.Accounts {
			accounts = append(accounts, fmt.Sprintf("%d:%d", a.AccountID, a.Unread))
		}
		out = append(out, fmt.Sprintf("%s %d (%s)", v.View, v.Unread, strings.Join(accounts, " ")))
	}
	return strings.Join(out, ", ")
}

// letter is a message that says by its subject where it is. The number is its time.
// minute is a time long ago, in the minutes after it.
func minute(n int64) time.Time { return time.Unix(1_700_000_040+n*60, 0) }

func letter(uid int, subject string, flags ...string) Envelope {
	return Envelope{UID: uint32(uid), MessageID: subject, ThreadKey: subject, Subject: subject, ReceivedAt: minute(int64(uid)), Flags: flags}
}

func TestViews(t *testing.T) {
	e := convEnv(t)
	const seen, starred = `\Seen`, `\Flagged`
	e.save("1/INBOX", letter(1, "in1"), letter(5, "in5", starred), letter(9, "in9", seen, starred))
	e.save("2/INBOX", letter(3, "in3"), letter(7, "in7", seen))
	e.save("1/Sent", letter(2, "sent2", seen))
	e.save("2/Sent", letter(4, "sent4", seen, starred))
	e.save("1/Drafts", letter(6, "draft6", seen))
	e.save("2/Archive", letter(8, "archive8", starred))
	e.save("1/Junk", letter(10, "junk10", starred))
	e.save("1/Trash", letter(11, "trash11", starred))
	e.save("3/INBOX", letter(12, "bob12", starred))

	for _, want := range []struct {
		view     View
		account  int64
		subjects string
	}{
		{AllInboxes, 0, "in9 in7 in5 in3 in1"},
		{AllInboxes, 1, "in9 in5 in1"},
		{AllInboxes, 3, ""}, // someone else's
		{Starred, 0, "in9 archive8 in5 sent4"},
		{Starred, 2, "archive8 sent4"},
		{AllSent, 0, "sent4 sent2"},
		{AllDrafts, 0, "draft6"},
		{AllDrafts, 2, ""},
		{AllArchive, 0, "archive8"},
		{AllJunk, 0, "junk10"},
		{AllTrash, 0, "trash11"},
	} {
		for _, grouped := range []bool{false, true} {
			if got := e.viewSubjects(1, want.account, want.view, grouped); got != want.subjects {
				t.Errorf("%s of %d, grouped %v: %q, want %q", want.view, want.account, grouped, got, want.subjects)
			}
		}
	}
	const all = "inbox 3 (1:2 2:1), starred 2 (1:1 2:1), sent 0 (1:0 2:0), drafts 0 (1:0 2:0), archive 1 (1:0 2:1), junk 1 (1:1 2:0), trash 1 (1:1 2:0)"
	if got := e.menu(1); got != all {
		t.Errorf("menu:\ngot  %s\nwant %s", got, all)
	}

	// What was read in a read-only account counts as read, but only for who has read it.
	e.exec(`INSERT INTO seen_here (user_id, message_id) SELECT 2, id FROM messages WHERE subject = 'in1'`)
	e.exec(`INSERT INTO seen_here (user_id, message_id) SELECT 1, id FROM messages WHERE subject IN ('in5', 'archive8')`)
	if got, want := e.menu(1), "inbox 2 (1:1 2:1), starred 0 (1:0 2:0)"; !strings.HasPrefix(got, want) || !strings.Contains(got, "archive 0") {
		t.Errorf("menu after reading: %s", got)
	}

	// An account without a role is left out of its view, and a view without any account.
	e.exec(`UPDATE mailboxes SET role = NULL WHERE role = 'drafts' OR (role = 'archive' AND account_id = 1)`)
	if got := e.menu(1); strings.Contains(got, "drafts") || !strings.Contains(got, "archive 0 (2:0)") {
		t.Errorf("menu without some folders: %s", got)
	}
	if got := e.viewSubjects(1, 0, AllDrafts, true); got != "" {
		t.Errorf("a view that no account has: %q", got)
	}

	// A paused account is not in the views, but what is chosen stays.
	e.exec(`UPDATE accounts SET enabled = 0 WHERE id = 2`)
	if got := e.viewSubjects(1, 0, AllInboxes, true); got != "in9 in5 in1" {
		t.Errorf("inboxes with a paused account: %q", got)
	}
	if got := e.viewSubjects(1, 0, Starred, true); got != "in9 in5" {
		t.Errorf("starred with a paused account: %q", got)
	}
	if got := e.viewSubjects(1, 2, AllInboxes, true); got != "in7 in3" {
		t.Errorf("inbox of a paused account: %q", got)
	}
	if got := e.menu(1); strings.Contains(got, "2:") || strings.Contains(got, "archive") {
		t.Errorf("menu with a paused account: %s", got)
	}
	e.exec(`UPDATE accounts SET enabled = 0`)
	if got := e.menu(1); got != "" {
		t.Errorf("menu without accounts: %s", got)
	}

	for _, view := range []View{"", "INBOX", "nothing"} {
		if _, err := e.store.View(t.Context(), 1, 0, view, false, Part{Limit: 10}); !errors.Is(err, ErrNoView) {
			t.Errorf("%q: %v", view, err)
		}
	}
	for _, view := range []View{AllInboxes, Starred} { // now without folders
		if _, err := e.store.View(t.Context(), 1, 0, view, false, Part{Before: "x", Limit: 10}); !errors.Is(err, ErrBadCursor) {
			t.Errorf("%s with a bad cursor: %v", view, err)
		}
	}
}

// Gmail has a starred message in the inbox and in "All Mail".
func TestStarredCopies(t *testing.T) {
	e := convEnv(t)
	one := letter(1, "one", `\Flagged`)
	e.save("1/INBOX", one)
	e.save("1/Archive", one, letter(2, "two", `\Flagged`, `\Seen`))
	if got := e.menu(1); !strings.Contains(got, "starred 1 (1:1 2:0)") {
		t.Errorf("menu: %s", got)
	}
	p, err := e.store.View(t.Context(), 1, 0, Starred, true, Part{Limit: 10})
	if err != nil || len(p.Messages) != 3 {
		t.Fatalf("%+v, %v", p, err)
	}
	// The browser makes one entry of those with the same conversation.
	if a, b := p.Messages[1].Conversation, p.Messages[2].Conversation; a == nil || b == nil || a.ID != b.ID || len(a.Members) != 0 {
		t.Errorf("conversations: %+v %+v", a, b)
	}
}

// The filters above a list search what the list shows.
func TestSearchInView(t *testing.T) {
	e := convEnv(t)
	with := letter(3, "with3", `\Seen`)
	with.HasAttachments = true
	e.save("1/INBOX", letter(1, "in1"), with)
	e.save("2/INBOX", letter(2, "in2", `\Flagged`))
	e.save("2/Archive", letter(4, "archive4", `\Flagged`, `\Seen`), letter(5, "archive5"))
	e.save("1/Junk", letter(6, "junk6", `\Flagged`))
	e.exec(`UPDATE mailboxes SET role = NULL, name = 'inbox' WHERE role = 'drafts'`) // its name says nothing
	e.save("1/Drafts", letter(7, "ordinary7"))
	e.expect(1, "is:unread", Scope{View: AllInboxes}, "in2,in1")
	e.expect(1, "is:unread", Scope{View: AllInboxes, AccountID: 1}, "in1")
	e.expect(1, "is:flagged", Scope{View: AllInboxes}, "in2")
	e.expect(1, "has:attachment", Scope{View: AllInboxes}, "with3")
	e.expect(1, "is:unread", Scope{View: Starred}, "in2")
	e.expect(1, "is:read", Scope{View: Starred, AccountID: 2}, "archive4")
	e.expect(1, "is:unread", Scope{View: AllJunk}, "junk6")
	e.expect(1, "is:unread", Scope{View: AllSent}, "")

	// What was read a moment ago stays, but nothing from elsewhere.
	var read, elsewhere int64
	for subject, id := range map[string]*int64{"with3": &read, "archive5": &elsewhere} {
		if err := e.db.QueryRow(`SELECT id FROM messages WHERE subject = ?`, subject).Scan(id); err != nil {
			t.Fatal(err)
		}
	}
	e.expect(1, "is:unread", Scope{View: AllInboxes, Keep: []int64{read, elsewhere}}, "with3,in2,in1")

	q, err := search.Parse("is:unread", time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.Search(t.Context(), 1, q, Scope{View: "x"}, Part{Limit: 10}); !errors.Is(err, ErrNoView) {
		t.Errorf("unknown view: %v", err)
	}
}

// BenchmarkViews lists views of 100,000 made-up messages in two accounts, a third of
// them unread and one of 50 starred:
//
//	go test ./internal/mail/cache -run '^$' -bench Views -benchtime 20x
func BenchmarkViews(b *testing.B) {
	e := convEnv(b)
	boxes := []string{"1/INBOX", "2/INBOX", "1/Archive", "2/Archive", "1/Sent", "2/Sent", "1/Trash", "2/Junk"}
	const total, batch = 100_000, 200
	for i := 0; i < total; i += batch {
		list := make([]Envelope, batch)
		for j := range list {
			n := i + j + 1
			list[j] = mail(n, fmt.Sprint("Name", n%500), fmt.Sprint("m", n), fmt.Sprint("m", n-n%4)) // four in a conversation
			if n%3 != 0 {
				list[j].Flags = append(list[j].Flags, `\Seen`)
			}
			if n%50 < 1 {
				list[j].Flags = append(list[j].Flags, `\Flagged`)
			}
		}
		e.save(boxes[i/batch%len(boxes)], list...)
	}
	ctx := b.Context()
	run := func(name string, f func() error) {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				if err := f(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
	run("menu", func() error { _, err := e.store.Views(ctx, 1); return err })
	for _, v := range views {
		run(string(v), func() error { _, err := e.store.View(ctx, 1, 0, v, true, Part{Limit: 100}); return err })
	}
	p, err := e.store.View(ctx, 1, 0, Starred, true, Part{Limit: 500})
	if err != nil {
		b.Fatal(err)
	}
	run("starred, deep", func() error {
		_, err := e.store.View(ctx, 1, 0, Starred, true, Part{Before: p.NextCursor, Limit: 100})
		return err
	})
	run("starred, single", func() error { _, err := e.store.View(ctx, 1, 0, Starred, false, Part{Limit: 100}); return err })
	for _, query := range []string{"is:unread", "is:flagged", "has:attachment"} { // no message has an attachment
		q, err := search.Parse(query, time.UTC)
		if err != nil {
			b.Fatal(err)
		}
		run("inbox, "+query, func() error {
			_, err := e.store.Search(ctx, 1, q, Scope{View: AllInboxes}, Part{Limit: 100})
			return err
		})
	}
	e.exec(`UPDATE messages SET flagged = 1`)
	run("menu, all starred", func() error { _, err := e.store.Views(ctx, 1); return err })
	run("starred, all of them", func() error { _, err := e.store.View(ctx, 1, 0, Starred, true, Part{Limit: 100}); return err })
}

// TestReturnedStandsWhereItCameBack pages through lists with messages that were put away.
func TestReturnedStandsWhereItCameBack(t *testing.T) {
	e := convEnv(t)
	for i := range 7 {
		e.save("1/INBOX", letter(i+1, fmt.Sprint("m", i+1), `\Flagged`))
	}
	e.save("2/INBOX", letter(5, "other", `\Flagged`))
	back := func(subject string, at int64) {
		if _, err := e.db.Exec(`UPDATE messages SET returned_at = ? WHERE subject = ?`, db.At(minute(at).Add(30*time.Second)), subject); err != nil {
			t.Fatal(err)
		}
	}
	back("m1", 9)
	back("m2", 4)
	const want = "m1 m7 m6 other m5 m2 m4 m3"
	for _, v := range []View{AllInboxes, Starred} {
		for _, grouped := range []bool{false, true} {
			got := e.viewSubjects(1, 0, v, grouped)
			if alt := strings.Replace(got, "m5 other", "other m5", 1); alt != want {
				t.Errorf("%s, grouped %v: %q, want %q", v, grouped, got, want)
			}
		}
	}
	// A search is by when they arrived.
	if got, err := e.search(1, "m", Scope{}); err != nil || !strings.HasSuffix(got, "m2,m1") {
		t.Errorf("search: %q, %v", got, err)
	}
}

// TestPlaces draws lists from their marks: together, the parts between them are the whole list, also after messages
// have come and gone.
func TestPlaces(t *testing.T) {
	t.Parallel()
	e := convEnv(t)
	var one, two []Envelope
	for n := range 60 {
		m := mail(n+1, "Ann", fmt.Sprint("m", n+1), fmt.Sprint("m", n+1-(n+1)%3)) // up to three in a conversation
		m.Flags = []string{`\Flagged`, "work"}
		if n%4 == 0 {
			two = append(two, m)
		} else {
			one = append(one, m)
		}
	}
	e.save("1/INBOX", one...)
	e.save("2/INBOX", two...)
	lists := map[string]func(Part) (Page, error){
		"folder":  func(p Part) (Page, error) { return e.store.Messages(t.Context(), 1, e.boxes["1/INBOX"], false, p) },
		"grouped": func(p Part) (Page, error) { return e.store.Messages(t.Context(), 1, e.boxes["1/INBOX"], true, p) },
		"view":    func(p Part) (Page, error) { return e.store.View(t.Context(), 1, 0, AllInboxes, true, p) },
		"starred": func(p Part) (Page, error) { return e.store.View(t.Context(), 1, 0, Starred, false, p) },
		"tag":     func(p Part) (Page, error) { return e.store.Tagged(t.Context(), 1, "work", false, p) },
	}
	ids := func(p Page) (out []int64) {
		for _, m := range p.Messages {
			out = append(out, m.ID)
		}
		return out
	}
	whole := func(list func(Part) (Page, error)) []int64 {
		p, err := list(Part{Limit: 1000})
		if err != nil || p.Places != nil {
			t.Fatal(p.Places, err)
		}
		return ids(p)
	}
	marks := map[string][]Mark{}
	parts := func(name string, list func(Part) (Page, error)) (out []int64, sizes []int) {
		all := marks[name]
		for i := range len(all) + 1 {
			part := Part{Limit: 1000}
			if i > 0 {
				part.Before = all[i-1].Before
			}
			if i < len(all) {
				part.Until = all[i].Before
			}
			p, err := list(part)
			if err != nil || p.NextCursor != "" {
				t.Fatal(name, p.NextCursor, err)
			}
			out, sizes = append(out, ids(p)...), append(sizes, len(p.Messages))
		}
		return out, sizes
	}
	for name, list := range lists {
		p, err := list(Part{Limit: 5, Places: 7})
		if err != nil || p.Places == nil {
			t.Fatal(name, err)
		}
		all := whole(list)
		if p.Places.Total != len(all) || p.Places.Every != 7 || len(p.Places.Marks) != (len(all)-1)/7 || len(p.Messages) != 5 {
			t.Errorf("%s: %+v for %d rows", name, p.Places, len(all))
		}
		marks[name] = p.Places.Marks
		got, sizes := parts(name, list)
		if !slices.Equal(got, all) {
			t.Errorf("%s: %v, want %v", name, got, all)
		}
		for i, n := range sizes[:len(sizes)-1] {
			if n != 7 {
				t.Errorf("%s: part %d has %d rows", name, i, n)
			}
		}
	}

	// The marks still divide everything, whatever happens to the messages they were made from.
	e.save("1/INBOX", mail(90, "Ann", "new", ""), mail(20, "Ann", "between", ""))
	e.exec(`DELETE FROM messages WHERE id % 5 = 0`)
	for name, list := range lists {
		if got, _ := parts(name, list); !slices.Equal(got, whole(list)) {
			t.Errorf("%s, later: %v, want %v", name, got, whole(list))
		}
	}

	if p, err := e.store.Messages(t.Context(), 1, e.boxes["1/Trash"], true, Part{Limit: 5, Places: 7}); err != nil || p.Places.Total != 0 || p.Places.Marks == nil {
		t.Errorf("an empty folder: %+v, %v", p.Places, err)
	}
	if _, err := e.store.View(t.Context(), 1, 0, AllInboxes, false, Part{Until: "x", Limit: 5}); !errors.Is(err, ErrBadCursor) {
		t.Errorf("until: %v", err)
	}
}
