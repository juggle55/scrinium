package tags

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/db/dbtest"
	"github.com/juggle55/scrinium/internal/invalid"
)

func TestKeywordOf(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"Tax":           "tax",
		"To Do":         "to_do",
		"Büro":          "b&apw-ro",
		"Q&A (all)":     "q&-a__all_",
		`a"b\c*d%e{f/g`: "a_b_c_d_e_f_g",
		"税":             "&eg4-",
		// Mail programs mean something else by these.
		"Junk":  "tag_junk",
		"$Junk": "tag_junk",
		"$":     "tag_",
		// The standard ones of Thunderbird keep their meaning.
		"$label1": "$label1",
	} {
		if got := KeywordOf(name); got != want || !Valid(got) {
			t.Errorf("%q: %q, want %q, valid %v", name, got, want, Valid(got))
		}
	}
	for _, bad := range []string{"", "a b", "A", "ä", `\seen`, "junk", "$junk", `a"b`, "a(b", "a]", "a\r\nb", strings.Repeat("a", 101)} {
		if Valid(bad) {
			t.Errorf("%q is valid", bad)
		}
	}
}

func newStore(t *testing.T) (*Store, *sql.DB) {
	t.Helper()
	database, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	dbtest.CheckAtEnd(t, database)
	if _, err := database.Exec(`INSERT INTO users (id, name, password_hash) VALUES (1, 'ann', 'x'), (2, 'bob', 'x')`); err != nil {
		t.Fatal(err)
	}
	return NewStore(database), database
}

func TestStore(t *testing.T) {
	t.Parallel()
	s, _ := newStore(t)
	const red = "#aa0000"
	say := func(user int64) string {
		t.Helper()
		list, unwanted, err := s.List(t.Context(), user)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, x := range list {
			out = append(out, x.Name+"="+x.Keyword)
		}
		return fmt.Sprint(out, unwanted)
	}
	check := func(want string) {
		t.Helper()
		if got := say(1); got != want {
			t.Errorf("%s, want %s", got, want)
		}
	}
	add := func(n New) Tag {
		t.Helper()
		x, err := s.Add(t.Context(), 1, n)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	tax := add(New{Look: Look{"  Tax \n", "#AA0000"}})
	if tax.Name != "Tax" || tax.Color != red {
		t.Errorf("%+v", tax)
	}
	important := add(New{Look{"Important", red}, "$Label1"})
	work := add(New{Look: Look{"Work", red}})
	check("[Tax=tax Important=$label1 Work=work] []")

	var refused *invalid.Error
	for _, bad := range []New{{Look: Look{"tax", red}}, {Look: Look{"", red}}, {Look: Look{"x", "red"}}, {Look: Look{strings.Repeat("x", 41), red}}, {Look: Look{"a\x00b", red}},
		{Look{"x", red}, "junk"}, {Look{"x", red}, "a b"}, {Look{"Other", red}, "tax"}} {
		if _, err := s.Add(t.Context(), 1, bad); !errors.As(err, &refused) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	// Another name is still the same tag for the server.
	if err := s.Change(t.Context(), 1, tax.ID, Look{"Taxes 2026", red}); err != nil {
		t.Fatal(err)
	}
	if err := s.Change(t.Context(), 1, tax.ID, Look{"WORK", red}); !errors.As(err, &refused) {
		t.Errorf("a name twice: %v", err)
	}
	if err := s.Sort(t.Context(), 1, []int64{work.ID}); err != nil {
		t.Fatal(err)
	}
	check("[Work=work Taxes 2026=tax Important=$label1] []")

	// Bob has nothing to do with them.
	for what, err := range map[string]error{
		"change": s.Change(t.Context(), 2, tax.ID, Look{"x", red}), "delete": s.Delete(t.Context(), 2, tax), "sort": s.Sort(t.Context(), 2, []int64{tax.ID}),
	} {
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if _, err := s.Get(t.Context(), 2, tax.ID); !errors.Is(err, ErrNotFound) || say(2) != "[] []" {
		t.Errorf("%v %s", err, say(2))
	}

	// A standard one would come back by itself, so it is remembered. It can be added again.
	for _, x := range []Tag{tax, important} {
		if err := s.Delete(t.Context(), 1, x); err != nil {
			t.Fatal(err)
		}
	}
	check("[Work=work] [$label1]")
	if err := s.Change(t.Context(), 1, important.ID, Look{"x", red}); !errors.Is(err, ErrNotFound) {
		t.Errorf("a deleted one: %v", err)
	}
	add(New{Look{"Urgent", red}, "$label1"})
	check("[Work=work Urgent=$label1] []")

	for i := range Max - 2 {
		add(New{Look: Look{fmt.Sprint("t", i), red}})
	}
	if _, err := s.Add(t.Context(), 1, New{Look: Look{"one more", red}}); !errors.As(err, &refused) {
		t.Errorf("too many: %v", err)
	}
}
