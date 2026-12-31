package cache

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/search"
)

// mail makes a message. names are its id, In-Reply-To and the first of its
// References, as far as given.
func mail(uid int, from string, names ...string) Envelope {
	names = append(names, "", "", "")
	key := names[2]
	if key == "" {
		key = names[1]
	}
	if key == "" {
		key = names[0]
	}
	return Envelope{UID: uint32(uid), MessageID: names[0], InReplyTo: names[1], ThreadKey: key, Subject: "S" + fmt.Sprint(uid),
		From: Address{Name: from, Addr: strings.ToLower(from) + "@x.test"}, ReceivedAt: time.Unix(int64(uid)*60, 0)}
}

func convEnv(t testing.TB) *searchEnv {
	e := newSearchEnv(t)
	for account := int64(1); account <= 3; account++ {
		boxes, _, err := e.store.SyncFolders(t.Context(), account, []Folder{{Name: "INBOX", Role: Inbox}, {Name: "Archive", Role: Archive},
			{Name: "Trash", Role: Trash}, {Name: "Junk", Role: Junk}, {Name: "Sent", Role: Sent}, {Name: "Drafts", Role: Drafts}})
		if err != nil {
			t.Fatal(err)
		}
		for _, b := range boxes {
			e.boxes[fmt.Sprintf("%d/%s", account, b.Name)] = b.ID
		}
	}
	e.exec(`UPDATE senders SET address = 'me@x.test'`)
	return e
}

// groups names the messages of each conversation, by UID, in all folders.
func (e *searchEnv) groups() string {
	e.t.Helper()
	rows, err := e.db.Query(`SELECT group_concat(uid, ' ') FROM (SELECT uid, conversation FROM messages ORDER BY uid) GROUP BY conversation ORDER BY MIN(uid)`)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, s)
	}
	return strings.Join(out, " | ")
}

func TestWhatBelongsTogether(t *testing.T) {
	for _, tt := range []struct {
		name string
		list []Envelope
		want string
	}{
		{"complete", []Envelope{mail(1, "A", "a"), mail(2, "B", "b", "a", "a"), mail(3, "A", "c", "b", "a")}, "1 2 3"},
		{"strangers", []Envelope{mail(1, "A", "a"), mail(2, "B", "b")}, "1 | 2"},
		{"no references", []Envelope{mail(1, "A", "a"), mail(2, "B", "b", "a"), mail(3, "A", "c", "b"), mail(4, "A", "d", "c")}, "1 2 3 4"},
		{"the first one is missing", []Envelope{mail(2, "B", "b", "a", "a"), mail(3, "A", "c", "x", "a")}, "2 3"},
		{"names itself", []Envelope{mail(1, "A", "a", "a", "a"), mail(2, "B", "b", "a")}, "1 2"},
		{"in a circle", []Envelope{mail(1, "A", "a", "c"), mail(2, "B", "b", "a"), mail(3, "A", "c", "b")}, "1 2 3"},
		{"the same id twice", []Envelope{mail(1, "A", "a"), mail(2, "A", "a"), mail(3, "B", "b", "a")}, "1 2 3"},
		{"no ids at all", []Envelope{mail(1, "A"), mail(2, "A"), mail(3, "B", "", "a"), mail(4, "B", "", "a")}, "1 | 2 | 3 4"},
	} {
		for _, order := range []string{"at once", "one by one", "newest first", "from before"} {
			e := convEnv(t)
			list := slices.Clone(tt.list)
			if order == "newest first" {
				slices.Reverse(list)
			}
			if order == "at once" {
				e.save("1/INBOX", list...)
			} else {
				for _, m := range list {
					e.save("1/INBOX", m)
				}
			}
			if order == "from before" {
				e.exec(`UPDATE messages SET conversation = NULL`)
				e.exec(`DELETE FROM conversation_ids`)
				if n, err := e.store.JoinConversations(t.Context()); err != nil || n != len(list) {
					t.Fatal(n, err)
				}
				if n, err := e.store.JoinConversations(t.Context()); err != nil || n != 0 {
					t.Error("not finished", n, err)
				}
			}
			if got := e.groups(); got != tt.want {
				t.Errorf("%s, %s: %s, want %s", tt.name, order, got, tt.want)
			}
		}
	}
}

// Whatever the order, the result is that of joining everything at once.
func TestJoiningInAnyOrder(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for range 15 {
		var list []Envelope
		for i := 1; i <= 40; i++ {
			names := []string{fmt.Sprint("m", i)}
			if r.Intn(3) > 0 {
				names = append(names, fmt.Sprint("m", 1+r.Intn(40)))
			}
			if len(names) == 2 && r.Intn(2) == 0 {
				names = append(names, fmt.Sprint("m", 1+r.Intn(40)))
			}
			list = append(list, mail(i, "A", names...))
		}
		want := ""
		for range 3 {
			e := convEnv(t)
			r.Shuffle(len(list), func(i, j int) { list[i], list[j] = list[j], list[i] })
			for part := range slices.Chunk(list, 1+r.Intn(10)) {
				e.save("1/INBOX", part...)
			}
			got := e.groups()
			if want == "" {
				want = got
			}
			if got != want {
				t.Fatalf("got  %s\nwant %s", got, want)
			}
		}
	}
}

func TestAccountsStayApart(t *testing.T) {
	e := convEnv(t)
	e.save("1/INBOX", mail(1, "A", "a"))
	e.save("2/INBOX", mail(2, "B", "b", "a"))
	if got := e.groups(); got != "1 | 2" {
		t.Error(got)
	}
}

// describePage writes a page as "subject (count) people [members]".
func describePage(p Page) string {
	var out []string
	for _, m := range p.Messages {
		c := m.Conversation
		var people []string
		for _, p := range c.People {
			if p.Me {
				p.Name = "me"
			}
			people = append(people, p.Name)
		}
		unread := 0
		for _, x := range c.Members {
			if !x.Seen {
				unread++
			}
		}
		out = append(out, fmt.Sprintf("%s (%d) %s [%d, %d new]", m.Subject, c.Count, strings.Join(people, ","), len(c.Members), unread))
	}
	return strings.Join(out, "; ")
}

func TestGroupedLists(t *testing.T) {
	e := convEnv(t)
	read := func(m Envelope) Envelope { m.Flags = Flags{`\Seen`}; return m }
	e.save("1/INBOX", read(mail(1, "Ada", "a")), mail(3, "Bob", "c", "b", "a"), mail(5, "Cy", "x"))
	e.save("1/Sent", read(mail(2, "Me", "b", "a", "a")))
	e.save("1/Archive", read(mail(1, "Ada", "a")))             // a copy, as with Gmail
	e.save("1/Trash", mail(4, "Eve", "d", "c", "a"))           // thrown away
	e.save("1/Junk", mail(6, "Spam", "e", "a", "a"))           // a stranger who knows an id
	e.save("1/Drafts", mail(7, "Me", "f", "c", "a"))           // not sent
	e.save("2/INBOX", mail(2, "Dan", "other"), mail(8, "Dan")) // another account
	e.save("3/INBOX", mail(9, "Foe", "a"))                     // another user

	inbox, err := e.store.Messages(t.Context(), 1, e.boxes["1/INBOX"], true, Part{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := describePage(inbox), "S5 (1) Cy [1, 1 new]; S3 (3) Ada,me,Bob [2, 1 new]"; got != want {
		t.Errorf("inbox\ngot  %s\nwant %s", got, want)
	}
	unified, err := e.store.View(t.Context(), 1, 0, AllInboxes, true, Part{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := describePage(unified), "S8 (1) Dan [1, 1 new]; S5 (1) Cy [1, 1 new]; S3 (3) Ada,me,Bob [2, 1 new]; S2 (1) Dan [1, 1 new]"; got != want {
		t.Errorf("unified\ngot  %s\nwant %s", got, want)
	}
	junk, err := e.store.Messages(t.Context(), 1, e.boxes["1/Junk"], true, Part{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if got := describePage(junk); got != "S6 (4) Ada,me,Bob,Spam [1, 1 new]" {
		t.Errorf("junk: %s", got)
	}
	single, err := e.store.Messages(t.Context(), 1, e.boxes["1/INBOX"], false, Part{Limit: 10})
	if err != nil || len(single.Messages) != 3 || single.Messages[0].Conversation != nil {
		t.Errorf("without grouping: %+v %v", single, err)
	}
	q, err := search.Parse("S", time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	found, err := e.store.Search(t.Context(), 1, q, Scope{MailboxID: e.boxes["1/INBOX"]}, Part{Limit: 10})
	if err != nil || len(found.Messages) != 3 || found.Messages[1].Conversation.ID != found.Messages[2].Conversation.ID || found.Messages[1].Conversation.Count != 3 || len(found.Messages[1].Conversation.Members) != 0 {
		t.Errorf("search: %+v %v", found, err)
	}
}

func TestReadingAConversation(t *testing.T) {
	e := convEnv(t)
	e.save("1/INBOX", mail(1, "Ada", "a"), mail(3, "Bob", "c", "b", "a"))
	e.save("1/Sent", mail(2, "Me", "b", "a", "a"))
	e.save("1/Archive", mail(1, "Ada", "a"))
	e.save("1/Junk", mail(6, "Spam", "e", "a", "a"))
	id := func(box string, uid int) (id int64) {
		t.Helper()
		if err := e.db.QueryRow(`SELECT id FROM messages WHERE mailbox_id = ? AND uid = ?`, e.boxes[box], uid).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	read := func(user, message int64) string {
		t.Helper()
		list, err := e.store.Conversation(t.Context(), user, message)
		if err != nil {
			return err.Error()
		}
		var out []string
		for _, m := range list {
			for name, box := range e.boxes {
				if box == m.MailboxID {
					out = append(out, fmt.Sprintf("%s:%s:%v", name[2:], m.Subject, m.Me))
				}
			}
		}
		return strings.Join(out, " ")
	}
	if got := read(1, id("1/INBOX", 3)); got != "INBOX:S1:false Sent:S2:true INBOX:S3:false" {
		t.Errorf("from the inbox: %s", got)
	}
	// The copy that was opened is the one that is shown.
	if got := read(1, id("1/Archive", 1)); got != "Archive:S1:false Sent:S2:true INBOX:S3:false" {
		t.Errorf("from the archive: %s", got)
	}
	if got := read(1, id("1/Junk", 6)); got != "INBOX:S1:false Sent:S2:true INBOX:S3:false Junk:S6:false" {
		t.Errorf("from the junk: %s", got)
	}
	if got := read(2, id("1/INBOX", 3)); got != ErrNotFound.Error() {
		t.Errorf("another user: %s", got)
	}
}

// Mail arrives between two pages. Nothing may be skipped or come twice.
func TestPagingConversations(t *testing.T) {
	e := convEnv(t)
	for i := 1; i <= 60; i++ {
		e.save("1/INBOX", mail(i, "A", fmt.Sprint("m", i), fmt.Sprint("t", i%20), fmt.Sprint("t", i%20)))
	}
	seen := map[int64]int{}
	cursor, uid := "", 100
	for {
		p, err := e.store.Messages(t.Context(), 1, e.boxes["1/INBOX"], true, Part{Before: cursor, Limit: 6})
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range p.Messages {
			seen[m.Conversation.ID]++
		}
		if cursor = p.NextCursor; cursor == "" {
			break
		}
		// Something new for a conversation that was there already, and a new one.
		uid++
		e.save("1/INBOX", mail(uid, "A", fmt.Sprint("m", uid), "t0", "t0"), mail(uid+100, "A", fmt.Sprint("m", uid+100)))
	}
	if len(seen) != 20 {
		t.Errorf("%d conversations", len(seen))
	}
	for id, n := range seen {
		if n != 1 {
			t.Errorf("%d comes %d times", id, n)
		}
	}
}

func TestMovingKeepsTheConversation(t *testing.T) {
	e := convEnv(t)
	e.save("1/INBOX", mail(1, "Ada", "a"), mail(2, "Bob", "b", "a"))
	var id int64
	if err := e.db.QueryRow(`SELECT id FROM messages WHERE uid = 2`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	l, err := e.store.Locate(t.Context(), 1, id)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.store.Move(t.Context(), []Location{l}, Target{ID: e.boxes["1/Archive"], AccountID: 1}, 1, map[int64]uint32{id: 9}, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if got := e.groups(); got != "1 9" {
		t.Errorf("got %s", got)
	}
}

// 100,000 messages in three accounts, with a few very long conversations.
func TestManyConversations(t *testing.T) {
	if testing.Short() {
		t.Skip("slow")
	}
	e := convEnv(t)
	r := rand.New(rand.NewSource(1))
	const total, batch = 100_000, 200
	recent := map[int][][2]string{}
	start := time.Now()
	for i := 0; i < total; i += batch {
		account := 1 + (i/batch)%2
		list := make([]Envelope, batch)
		for j := range list {
			n := i + j + 1
			id := fmt.Sprintf("m%d", n)
			m := mail(n, fmt.Sprint("Name", r.Intn(500)), id)
			if old := recent[account]; len(old) > 0 && r.Intn(100) < 55 {
				parent := old[r.Intn(len(old))]
				m = mail(n, m.From.Name, id, parent[0], parent[1])
			}
			if n%50 == 0 {
				m = mail(n, m.From.Name, id, fmt.Sprint("long", account), fmt.Sprint("long", account))
			}
			recent[account] = append(recent[account], [2]string{id, m.ThreadKey})
			if len(recent[account]) > 60 {
				recent[account] = recent[account][1:]
			}
			list[j] = m
		}
		e.save(fmt.Sprintf("%d/%s", account, []string{"INBOX", "INBOX", "Archive", "Sent"}[(i/batch/2)%4]), list...)
	}
	t.Logf("saved in %v", time.Since(start).Round(time.Millisecond))

	fast := func(name string, limit time.Duration, f func() error) {
		t.Helper()
		best := time.Hour
		for range 5 {
			start := time.Now()
			if err := f(); err != nil {
				t.Fatal(err)
			}
			best = min(best, time.Since(start))
		}
		t.Logf("%-12s %v", name, best.Round(10*time.Microsecond))
		if best > limit {
			t.Errorf("%s takes %v", name, best)
		}
	}
	const limit = 150 * time.Millisecond // the goal is 50; CI is slower
	fast("folder", limit, func() error {
		_, err := e.store.Messages(t.Context(), 1, e.boxes["1/INBOX"], true, Part{Limit: 100})
		return err
	})
	fast("inboxes", limit, func() error {
		_, err := e.store.View(t.Context(), 1, 0, AllInboxes, true, Part{Limit: 100})
		return err
	})
	p, err := e.store.View(t.Context(), 1, 0, AllInboxes, true, Part{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	for range 50 {
		if p, err = e.store.View(t.Context(), 1, 0, AllInboxes, true, Part{Before: p.NextCursor, Limit: 200}); err != nil {
			t.Fatal(err)
		}
	}
	fast("inboxes, deep", limit, func() error {
		_, err := e.store.View(t.Context(), 1, 0, AllInboxes, true, Part{Before: p.NextCursor, Limit: 100})
		return err
	})
	q, _ := search.Parse("Name7", time.UTC)
	fast("search", limit, func() error { _, err := e.store.Search(t.Context(), 1, q, Scope{}, Part{Limit: 100}); return err })
	var long int64
	if err := e.db.QueryRow(`SELECT MAX(id) FROM messages WHERE thread_key = 'long1'`).Scan(&long); err != nil {
		t.Fatal(err)
	}
	fast("reading", limit, func() error { _, err := e.store.Conversation(t.Context(), 1, long); return err })

	e.exec(`UPDATE messages SET conversation = NULL`)
	e.exec(`DELETE FROM conversation_ids`)
	start = time.Now()
	if n, err := e.store.JoinConversations(t.Context()); err != nil || n != total {
		t.Fatal(n, err)
	}
	took := time.Since(start)
	t.Logf("joined in %v", took.Round(time.Millisecond))
	if took > 40*time.Second {
		t.Error("too slow")
	}
}

// What is known about a conversation goes with its last message, and is found again if another one
// comes that belongs to it.
func TestForgetConversations(t *testing.T) {
	t.Parallel()
	e := convEnv(t)
	e.save("1/INBOX", mail(1, "Ada", "a"), mail(2, "Bob", "b", "a"), mail(3, "Eve", "x"), mail(4, "Eve", "y", "x"), mail(5, "Dan", ""))
	e.save("2/INBOX", mail(6, "Ada", "a"))
	ids := func() (n int) {
		t.Helper()
		if err := e.db.QueryRow(`SELECT COUNT(*) FROM conversation_ids`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	forget := func(want int64) {
		t.Helper()
		if n, err := e.store.ForgetConversations(t.Context()); err != nil || n != want {
			t.Errorf("forgot %d ids, %v, want %d", n, err, want)
		}
	}
	forget(0)
	remove := func(box string, uids ...uint32) {
		t.Helper()
		if err := e.store.Delete(t.Context(), e.boxes[box], uids); err != nil {
			t.Fatal(err)
		}
	}
	remove("1/INBOX", 1, 3, 4) // of the first conversation, the answer is left
	forget(2)
	if ids() != 3 {
		t.Errorf("%d ids are left", ids())
	}
	e.save("1/INBOX", mail(7, "Ada", "c", "a"), mail(8, "Eve", "z", "x"), mail(9, "Eve", "w", "x"))
	if got := e.groups(); got != "2 7 | 5 | 6 | 8 9" {
		t.Errorf("got %s", got)
	}
}

// More than one step.
func TestForgetManyConversations(t *testing.T) {
	t.Parallel()
	e := convEnv(t)
	e.exec(`INSERT INTO conversation_ids (account_id, message_id, conversation) WITH RECURSIVE n (i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 5000) SELECT 1, i, i FROM n`)
	e.save("1/INBOX", mail(1, "Ada", "a"))
	if n, err := e.store.ForgetConversations(t.Context()); err != nil || n != 5000 {
		t.Errorf("forgot %d, %v", n, err)
	}
	if got := e.groups(); got != "1" {
		t.Errorf("got %s", got)
	}
}
