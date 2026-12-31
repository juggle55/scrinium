package cache

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestKeywords(t *testing.T) {
	t.Parallel()
	for flags, want := range map[string]string{
		`\Seen \Flagged`:                         "",
		`Tax \Seen $Label1 $Forwarded Junk`:      "$label1 tax",
		`$MDNSent NonJunk $NotJunk b&APw-ro a_b`: "a_b b&apw-ro",
		`Tax tax`:                                "tax",
	} {
		if got := Flags(strings.Fields(flags)).keywords(); got != want {
			t.Errorf("%s: %q, want %q", flags, got, want)
		}
	}
}

// The migration has the same rules as Go.
func TestKeywordsOfTheMigration(t *testing.T) {
	t.Parallel()
	e := newSearchEnv(t)
	for i, flags := range []string{`\Seen`, `Tax \Seen $Label1 $Forwarded Junk`, `$NotJunk b&APw-ro a"b`, `Tax tax \Answered zoo`, ``} {
		e.save("1/INBOX", letter(i+1, fmt.Sprint("m", i), strings.Fields(flags)...))
	}
	all := func() (out []string) {
		rows, err := e.store.db.Query(`SELECT keywords FROM messages ORDER BY uid`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			out = append(out, s)
		}
		return out
	}
	want := all()
	file, err := os.ReadFile("../../db/migrations/0050_tags.sql")
	if err != nil {
		t.Fatal(err)
	}
	text := string(file)
	from := strings.Index(text, "UPDATE messages SET keywords")
	update := text[from : from+strings.Index(text[from:], ";")]
	if _, err := e.store.db.Exec(`UPDATE messages SET keywords = ''`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.db.Exec(update); err != nil {
		t.Fatal(err)
	}
	if got := all(); !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

func TestTagged(t *testing.T) {
	t.Parallel()
	e := convEnv(t)
	const seen = `\Seen`
	e.save("1/INBOX", letter(1, "in1", "tax"), letter(5, "in5", "Tax", "work"), letter(9, "in9", seen, "work"), letter(10, "in10", "taxes"))
	e.save("2/Archive", letter(3, "archive3", "tax", seen))
	e.save("1/Trash", letter(11, "trash11", "tax"))
	e.save("1/Junk", letter(12, "junk12", "tax"))
	e.save("3/INBOX", letter(13, "bob13", "tax"))
	list := func(keyword, before string, limit int) (string, string) {
		t.Helper()
		p, err := e.store.Tagged(t.Context(), 1, keyword, true, Part{Before: before, Limit: limit})
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, m := range p.Messages {
			out = append(out, m.Subject+":"+strings.Join(m.Keywords, "+"))
		}
		return strings.Join(out, " "), p.NextCursor
	}
	if got, _ := list("tax", "", 10); got != "in5:tax+work archive3:tax in1:tax" {
		t.Error(got)
	}
	got, next := list("tax", "", 2)
	rest, _ := list("tax", next, 2)
	if got+" "+rest != "in5:tax+work archive3:tax in1:tax" {
		t.Errorf("%s, then %s", got, rest)
	}
	if got, _ := list("ta%", "", 10); got != "" {
		t.Errorf("a pattern finds %s", got)
	}
	counts, err := e.store.UnreadByKeyword(t.Context(), 1)
	if err != nil || fmt.Sprint(counts) != "map[tax:2 taxes:1 work:1]" {
		t.Errorf("%v %v", counts, err)
	}
	if used, err := e.store.KeywordsInUse(t.Context(), 1); err != nil || fmt.Sprint(used) != "[tax taxes work]" {
		t.Errorf("%v %v", used, err)
	}
	// Also in the trash, so that a tag goes everywhere.
	if ids, err := e.store.TaggedWith(t.Context(), 1, "tax"); err != nil || len(ids) != 5 {
		t.Errorf("%v %v", ids, err)
	}
	// Another program takes it away.
	if _, err := e.store.UpdateFlags(t.Context(), e.boxes["1/INBOX"], []FlagUpdate{{UID: 5, Flags: Flags{"work"}}}); err != nil {
		t.Fatal(err)
	}
	if got, _ := list("tax", "", 10); got != "archive3:tax in1:tax" {
		t.Error(got)
	}

	if _, err := e.store.db.Exec(`INSERT INTO tags (user_id, keyword, name, color, hidden) VALUES (1, 'tax', 'Tax', '', 0), (1, 'taxes', 'Taxes old', '', 0), (1, 'work', 'Büro und mehr', '', 0), (1, 'gone', 'Gone', '', 1), (2, 'work', 'Bob', '', 0)`); err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string]string{
		"tag:tax":           "archive3,in1",      // the whole name counts first
		"tag:ta":            "in10,archive3,in1", // or how it begins
		`tag:"büro und"`:    "in9,in5",
		"tag:tax is:unread": "in1",
		"tag:tax tag:work":  "",
		"-tag:tax in9":      "in9",
		"tag:gone":          "",
		"tag:bob":           "",
		"tag:nothing":       "",
		"-tag:nothing in10": "in10",
	} {
		e.expect(1, query, Scope{}, want)
	}
}
