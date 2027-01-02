package cache

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/db/dbtest"
	"github.com/juggle55/scrinium/internal/search"
)

type searchEnv struct {
	t     testing.TB
	db    *sql.DB
	store *Store
	boxes map[string]int64 // by account and name, like "1/INBOX"
}

// newSearchEnv has accounts 1 and 2 of user 1 and account 3 of user 2.
func newSearchEnv(t testing.TB) *searchEnv {
	t.Helper()
	database, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	e := &searchEnv{t, database, NewStore(database), map[string]int64{}}
	e.exec(`INSERT INTO users (id, name, password_hash) VALUES (1, 'alice', 'x'), (2, 'bob', 'x')`)
	for i, user := range []int{1, 1, 2} {
		account := int64(i + 1)
		e.exec(dbtest.MailAccount(account, int64(user), "a"))
		e.folders(account, "INBOX", "Archive", "Trash", "Junk", "INBOX.Projects.2026")
	}
	return e
}

func (e *searchEnv) folders(account int64, names ...string) {
	e.t.Helper()
	var list []Folder
	for _, n := range names {
		role := map[string]Role{"INBOX": "inbox", "Archive": "archive", "Trash": "trash", "Junk": "junk"}[n]
		list = append(list, Folder{Name: n, Delimiter: ".", Role: role})
	}
	boxes, _, err := e.store.SyncFolders(context.Background(), account, list)
	if err != nil {
		e.t.Fatal(err)
	}
	for _, b := range boxes {
		e.boxes[fmt.Sprintf("%d/%s", account, b.Name)] = b.ID
	}
}

func (e *searchEnv) exec(q string, args ...any) {
	e.t.Helper()
	if _, err := e.db.Exec(q, args...); err != nil {
		e.t.Fatal(err)
	}
}

func (e *searchEnv) save(box string, messages ...Envelope) {
	e.t.Helper()
	if _, err := e.store.Save(context.Background(), e.boxes[box], messages); err != nil {
		e.t.Fatal(err)
	}
}

func (e *searchEnv) search(user int64, query string, scope Scope) (string, error) {
	e.t.Helper()
	q, err := search.Parse(query, time.UTC)
	if err != nil {
		e.t.Fatal(err)
	}
	var out []string
	cursor := ""
	for {
		p, err := e.store.Search(context.Background(), user, q, scope, Part{Before: cursor, Limit: 2})
		if err != nil {
			return "", err
		}
		for _, m := range p.Messages {
			out = append(out, m.Subject)
		}
		if cursor = p.NextCursor; cursor == "" {
			return strings.Join(out, ","), nil
		}
	}
}

func (e *searchEnv) expect(user int64, query string, scope Scope, want string) {
	e.t.Helper()
	if got, err := e.search(user, query, scope); err != nil || got != want {
		e.t.Errorf("%q %+v: got %q %v, want %q", query, scope, got, err, want)
	}
}

func day(n int) time.Time { return time.Date(2026, 7, n, 12, 0, 0, 0, time.UTC) }

func TestSearch(t *testing.T) {
	e := newSearchEnv(t)
	e.save("1/INBOX",
		Envelope{UID: 1, Subject: "Versicherungsnummer", From: Address{"Jörg Müller", "jm@firma.test"}, ReceivedAt: day(1), To: []Address{{"Alice", "alice@example.test"}}},
		Envelope{UID: 2, Subject: `100% "Größe" a_b`, From: Address{"", "shop@example.test"}, ReceivedAt: day(2), Flags: Flags{`\Seen`}, HasAttachments: true, Cc: []Address{{"Übung", "cc@example.test"}}},
		Envelope{UID: 3, Subject: "AND OR NEAR", From: Address{"Al", "al@example.test"}, ReceivedAt: day(3), Flags: Flags{`\Seen`, `\Flagged`}})
	e.save("2/Archive", Envelope{UID: 1, Subject: "Nummer zwei", From: Address{"Muller", "x@example.test"}, ReceivedAt: day(4)})
	e.save("2/INBOX.Projects.2026", Envelope{UID: 1, Subject: "Plan", ReceivedAt: day(5)})
	e.save("1/Trash", Envelope{UID: 1, Subject: "Nummer im Trash", ReceivedAt: day(6)})
	e.save("1/Junk", Envelope{UID: 1, Subject: "Nummer im Junk", ReceivedAt: day(7)})
	e.save("3/INBOX", Envelope{UID: 1, Subject: "Nummer von Bob", ReceivedAt: day(8)})

	const first, second, third = "Versicherungsnummer", `100% "Größe" a_b`, "AND OR NEAR"
	for query, want := range map[string]string{
		"":                           "",
		"nummer":                     "Nummer zwei," + first,
		"NUMMER -versicherung":       "Nummer zwei",
		"muller":                     "Nummer zwei," + first,
		"müller":                     "Nummer zwei," + first,
		"mu\u0308ller":               "Nummer zwei," + first,
		"größe":                      second,
		"grösse":                     "",
		"nummer jörg":                first,
		`"jörg müller"`:              first,
		`"müller jörg"`:              "",
		"firma.test":                 first,
		"from:alice":                 "",
		"to:alice":                   first,
		"to:übung":                   second,
		"subject:muller":             "",
		"-from:example subject:e":    "Versicherungsnummer",
		"is:unread":                  "Plan,Nummer zwei," + first,
		"is:read -is:flagged":        second,
		"has:attachment":             second,
		"after:2026-07-04":           "Plan,Nummer zwei",
		"before:2026-07-02":          first,
		"-before:2026-07-02 is:read": third + "," + second,
		"in:trash":                   "Nummer im Trash",
		"in:Papierkorb":              "Nummer im Trash",
		"in:JUNK nummer":             "Nummer im Junk",
		"in:inbox nummer":            first,
		"in:Projects/2026":           "Plan",
		"in:INBOX.Projects.2026":     "Plan",
		"-in:inbox nummer":           "Nummer zwei",
		"in:inbox in:archive":        "",
		"al":                         third + "," + first,
		"AL -is:flagged":             first,
		"ü":                          second + "," + first,
		"Ü":                          second + "," + first,
		"to:ü":                       second,
		"%":                          second,
		"0%":                         second,
		"a_b":                        second,
		"_":                          second,
		"-e is:unread":               "Plan",
		`and "or" near`:              third,
		`NEAR(plan)`:                 "",
		`subject:"sub ject : x"`:     "",
		`nummer*`:                    "",
		`\`:                          "",
		"name":                       "", // the names of JSON fields
		"{":                          "",
	} {
		e.expect(1, query, Scope{}, want)
	}
	if _, err := e.search(1, "in:nowhere x", Scope{}); err == nil || !strings.Contains(err.Error(), "nowhere") {
		t.Errorf("unknown folder: %v", err)
	}

	e.expect(1, "nummer", Scope{MailboxID: e.boxes["1/INBOX"]}, first)
	e.expect(1, "nummer", Scope{MailboxID: e.boxes["1/Trash"]}, "Nummer im Trash")
	e.expect(2, "nummer", Scope{}, "Nummer von Bob")
	if _, err := e.search(1, "nummer", Scope{MailboxID: e.boxes["3/INBOX"]}); !errors.Is(err, ErrNoFolder) {
		t.Errorf("another user's folder: %v", err)
	}

	// Opened messages stay, but only those the search could have found.
	all := []int64{}
	for id := range int64(20) {
		all = append(all, id)
	}
	e.expect(1, "is:flagged", Scope{Keep: all}, "Plan,Nummer zwei,"+third+","+second+","+first)
	e.expect(1, "is:flagged in:archive", Scope{Keep: all}, "Nummer zwei")

	e.exec(`UPDATE accounts SET enabled = 0 WHERE id = 2`)
	e.expect(1, "nummer", Scope{}, first)
	e.expect(1, "nummer", Scope{MailboxID: e.boxes["2/Archive"]}, "Nummer zwei")
}

// checkIndex compares the rows of the index with the messages.
func (e *searchEnv) checkIndex(when string) {
	e.t.Helper()
	var wrong int
	if err := e.db.QueryRow(`SELECT (SELECT count(*) FROM message_search WHERE rowid NOT IN (SELECT id FROM messages))
		+ (SELECT count(*) FROM messages WHERE id NOT IN (SELECT rowid FROM message_search))`).Scan(&wrong); err != nil || wrong != 0 {
		e.t.Errorf("%s: %d rows differ, %v", when, wrong, err)
	}
	if _, err := e.db.Exec(`INSERT INTO message_search (message_search) VALUES ('integrity-check')`); err != nil {
		e.t.Errorf("%s: %v", when, err)
	}
}

func (e *searchEnv) indexData() (data string) {
	e.t.Helper()
	if err := e.db.QueryRow(`SELECT group_concat(id || hex(block)) FROM message_search_data`).Scan(&data); err != nil {
		e.t.Fatal(err)
	}
	return data
}

func TestIndexFollowsTheCache(t *testing.T) {
	ctx := context.Background()
	e := newSearchEnv(t)
	inbox, archive := e.boxes["1/INBOX"], e.boxes["1/Archive"]
	e.save("1/INBOX", Envelope{UID: 1, Subject: "first", ReceivedAt: day(1)}, Envelope{UID: 2, Subject: "second", ReceivedAt: day(2)},
		Envelope{UID: 3, Subject: "third", ReceivedAt: day(3)})
	e.checkIndex("save")

	before := e.indexData()
	e.save("1/INBOX", Envelope{UID: 1, Subject: "first", ReceivedAt: day(1), Flags: Flags{`\Seen`}})
	if _, err := e.store.UpdateFlags(ctx, inbox, []FlagUpdate{{UID: 2, Flags: Flags{`\Flagged`}}}); err != nil {
		t.Fatal(err)
	}
	if e.indexData() != before {
		t.Error("changed flags were written to the index")
	}
	e.expect(1, "first is:read", Scope{}, "first")

	if err := e.store.SetSnippet(ctx, Location{MailboxID: inbox, UID: 1}, "hello preview"); err != nil {
		t.Fatal(err)
	}
	e.checkIndex("snippet")
	e.expect(1, "preview", Scope{}, "first")
	e.expect(1, "first", Scope{}, "first")

	// The sync was faster and stored the moved message as a new one.
	e.save("1/Archive", Envelope{UID: 7, Subject: "first", ReceivedAt: day(1)})
	list, err := e.store.LocateAll(ctx, 1, []int64{1})
	if err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
	if err := e.store.Move(ctx, list, Target{ID: archive}, 1, map[int64]uint32{1: 7}, time.Time{}); err != nil {
		t.Fatal(err)
	}
	e.checkIndex("move")
	e.expect(1, "preview in:archive", Scope{}, "first")
	e.expect(1, "first", Scope{}, "first")

	if err := e.store.Delete(ctx, inbox, []uint32{2}); err != nil {
		t.Fatal(err)
	}
	e.checkIndex("delete")
	e.expect(1, "second", Scope{}, "")
	if err := e.store.BeginAgain(ctx, inbox, 2, true); err != nil {
		t.Fatal(err)
	}
	e.checkIndex("clear")
	e.folders(1, "INBOX")
	e.checkIndex("deleted folder")
	e.save("2/INBOX", Envelope{UID: 1, Subject: "other", ReceivedAt: day(1)})
	e.exec(`DELETE FROM accounts WHERE id = 2`)
	e.checkIndex("deleted account")
	var left int
	if err := e.db.QueryRow(`SELECT count(*) FROM messages`).Scan(&left); err != nil || left != 0 {
		t.Errorf("%d messages left, %v", left, err)
	}
}

// Since 0056, no trigger tells the index of new messages and of changed previews. Whatever does one of these has to, and there is only this.
func TestWhoTellsTheIndex(t *testing.T) {
	var found []string
	writes := regexp.MustCompile(`(?i)\b(INSERT|REPLACE)(\s+OR\s+\w+)?\s+INTO\s+messages\b|\bUPDATE\s+messages\s+SET\s[^;]*\b(snippet|subject|from_name|from_addr|to_json|cc_json)\s*=\s*[^;]*`)
	err := filepath.WalkDir("../..", func(path string, _ fs.DirEntry, err error) error {
		if err != nil || filepath.Ext(path) != ".sql" && filepath.Ext(path) != ".go" || strings.Contains(path, "migrations") || strings.HasSuffix(path, "_test.go") || strings.HasSuffix(path, ".sql.go") || strings.Contains(path, "dbtest") {
			return err
		}
		b, err := os.ReadFile(path)
		for query := range strings.SplitSeq(string(b), "-- name: ") {
			if name, text, _ := strings.Cut(query, " "); writes.MatchString(text) {
				found = append(found, filepath.Base(path)+" "+name)
			}
		}
		return err
	})
	if got := strings.Join(found, ", "); err != nil || got != "messages.sql ReplaceMessage, messages.sql SaveMessage, messages.sql SetSnippet, messages.sql AddSnippet" {
		t.Errorf("%s, %v: who does this has to call IndexAfter or IndexAgain in the same transaction", got, err)
	}
}

// A batch gets into the index at once, as one part of it. If each message did by itself, SQLite would put many parts together all the
// time, and write several times as much.
func TestIndexIsWrittenAtOnce(t *testing.T) {
	e := newSearchEnv(t)
	parts := func() (n int) {
		t.Helper()
		// How FTS5 keeps its parts: the number of each is in the upper bits of the id. What is below that is about the whole index.
		if err := e.db.QueryRow(`SELECT COUNT(DISTINCT id >> 37) FROM message_search_data WHERE id >= 1 << 37`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	list := make([]Envelope, 200)
	previews := make([]Preview, 200)
	ids := make([]int64, 200)
	uids := map[int64]uint32{}
	for i := range list {
		n := i + 1
		list[i] = Envelope{UID: uint32(n), Subject: fmt.Sprintf("Report %d about %x", n, n*7919), ReceivedAt: day(1)}
		previews[i] = Preview{NoPreview{ID: int64(n), MailboxID: e.boxes["1/INBOX"], UID: uint32(n)}, fmt.Sprintf("Hello %x", n*104729)}
		ids[i], uids[int64(n)] = int64(n), uint32(n)
	}
	e.save("1/INBOX", list...)
	if n := parts(); n != 1 {
		t.Errorf("200 messages are %d parts", n)
	}
	if changed, err := e.store.AddPreviews(t.Context(), previews); err != nil || !changed {
		t.Fatal(changed, err)
	}
	if n := parts(); n > 2 {
		t.Errorf("with their previews, they are %d parts", n)
	}
	e.checkIndex("previews")
	e.expect(1, fmt.Sprintf("hello %x", 77*104729), Scope{}, list[76].Subject)
	moved, err := e.store.LocateAll(t.Context(), 1, ids)
	if err != nil || len(moved) != 200 {
		t.Fatal(len(moved), err)
	}
	if err := e.store.Move(t.Context(), moved, Target{ID: e.boxes["1/Archive"]}, 1, uids, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if n := parts(); n > 3 {
		t.Errorf("and when they were moved, %d parts", n)
	}
	e.checkIndex("move")
	e.expect(1, fmt.Sprintf("hello %x in:archive", 77*104729), Scope{}, list[76].Subject)
}

// BenchmarkSearch searches 100,000 made-up messages:
//
//	go test ./internal/mail/cache -run '^$' -bench Search -benchtime 10x
func BenchmarkSearch(b *testing.B) {
	e := newSearchEnv(b)
	r := rand.New(rand.NewSource(1))
	vocabulary := make([]string, 30000)
	for i := range vocabulary {
		w := make([]byte, 3+r.Intn(9))
		for j := range w {
			w[j] = "etaoinshrdlucmfwypvbgkqjxz"[min(r.Intn(26), r.Intn(26))]
		}
		vocabulary[i] = string(w)
	}
	zipf := rand.NewZipf(r, 1.1, 5, uint64(len(vocabulary)-1)) // as in real texts
	words := func(n int) string {
		w := make([]string, n)
		for i := range w {
			w[i] = vocabulary[zipf.Uint64()]
		}
		return strings.Join(w, " ")
	}
	boxes := []string{"1/INBOX", "1/Archive", "2/INBOX", "2/Archive", "1/Trash"}
	const total, batch = 100000, 200
	start := time.Now()
	for i := 0; i < total; i += batch {
		list := make([]Envelope, batch)
		for j := range list {
			name := vocabulary[r.Intn(500)]
			list[j] = Envelope{UID: uint32(i + j + 1), Subject: words(8), From: Address{name, name + "@example.com"},
				To: []Address{{"Alice Example", "alice@example.com"}}, ReceivedAt: time.Unix(1.4e9+int64(r.Intn(3e8)), 0)}
		}
		e.save(boxes[i/batch%len(boxes)], list...)
	}
	b.Logf("saved %d messages in %v", total, time.Since(start).Round(time.Millisecond))

	rare := slices.MaxFunc(vocabulary[8000:9000], func(a, b string) int { return len(a) - len(b) })
	for _, bench := range []struct{ name, query string }{
		{"in every message", "example"}, {"common", vocabulary[0]}, {"rare", rare}, {"both", "example " + rare},
		{"two common", "example " + vocabulary[2]}, {"excluded", "example -" + vocabulary[0]}, {"nothing", "qqqxxzz"},
		{"short, common", "et"}, {"short, nothing", "q9"}, {"filter, nothing", "is:flagged"}, {"one folder", "in:archive example"},
	} {
		q, err := search.Parse(bench.query, time.UTC)
		if err != nil {
			b.Fatal(err)
		}
		b.Run(bench.name, func(b *testing.B) {
			for b.Loop() {
				if _, err := e.store.Search(context.Background(), 1, q, Scope{}, Part{Limit: 50}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
