package contacts

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/db/dbtest"
)

func suggestions(t *testing.T, s *Store, userID int64, query string) string {
	t.Helper()
	list, err := s.Suggest(context.Background(), userID, query, 8)
	if err != nil {
		t.Fatalf("%q: %v", query, err)
	}
	var out []string
	for _, a := range list {
		out = append(out, a.Name+" <"+a.Addr+">")
	}
	return strings.Join(out, ", ")
}

func TestSuggest(t *testing.T) {
	sim := davtest.NewSim(t)
	sim.SetBook("alice", "b", "Friends")
	sim.SetBook("bob", "b", "Friends")
	put := func(id, name string, extra ...string) { sim.Put("alice", "b", id, davtest.Contact(id, name, extra...)) }
	put("1", "Émile Jürgens", "EMAIL:emile@old.example", "EMAIL;TYPE=PREF:emile@new.example", "NICKNAME:Milo", `ORG:Boote\, Werft`)
	put("2", "Zoë Boot", "EMAIL:zoe@work.example")
	put("3", "Anna Boot", "EMAIL:Anna@Work.example")
	put("4", "Bootsgruppe", "EMAIL:all@boot.example", "KIND:group")
	put("5", "No Address Boot", "EMAIL:not an address", "EMAIL:x@", "TEL:1")
	put("6", "Zoë Twin", "EMAIL:zoe@work.example")
	sim.Put("bob", "b", "1", davtest.Contact("1", "Bob's Boot", "EMAIL:secret@boot.example"))
	b := newBench(t, sim.URL)
	b.Login(1, "alice", davtest.SimPassword)
	b.Login(2, "bob", davtest.SimPassword)
	b.waitFor("Anna Boot,No Address Boot,Zoë Boot,Zoë Twin,Émile Jürgens")
	b.Wait("bob", func() bool { return b.names(2) != "" })

	const (
		anna, zoe      = "Anna Boot <Anna@Work.example>", "Zoë Boot <zoe@work.example>"
		emile, emile2  = "Émile Jürgens <emile@new.example>", "Émile Jürgens <emile@old.example>"
		stranger, last = "Boot Shop <shop@else.example>", "Old Name <last@boot.example>"
	)
	check := func(when string, tests map[string]string) {
		t.Helper()
		for query, want := range tests {
			if got := suggestions(t, b.store, 1, query); got != want {
				t.Errorf("%s, %q:\ngot  %s\nwant %s", when, query, got, want)
			}
		}
	}
	// Without any mail account.
	check("contacts only", map[string]string{
		"jür": emile + ", " + emile2, "JUR": emile + ", " + emile2, "emile j": emile + ", " + emile2, "j émile": emile + ", " + emile2,
		"milo": emile + ", " + emile2, "werft": emile + ", " + emile2, "emile@old": emile2, "NEW.ex": emile,
		"boot": anna + ", " + zoe + ", " + emile + ", " + emile2, "work": anna + ", " + zoe, "zoe": zoe, "oot": "", "new.example x": "",
		"": "", " ": "", "%": "", `"`: "", `"*`: "", "-": "", "zoe NOT boot": "", "secret": "", "bob": "", "all@": "", "words:zoe": "", "(": "", "zoe*": zoe,
	})

	for _, q := range []string{
		dbtest.MailAccount(101, 1, "a") + dbtest.MailAccount(102, 1, "b") + dbtest.MailAccount(103, 2, "c"),
		`INSERT INTO addresses (account_id, addr, name, written, last_at) VALUES
			(101, 'shop@else.example', 'Boot Shop', 0, '2026-03-01'), (101, 'last@boot.example', 'Old Name', 1, '2026-01-01'), (102, 'last@boot.example', 'Old Name', 0, '2026-01-02'),
			(101, 'ZOE@work.example', 'Z. from mail', 1, '2026-02-01'), (102, 'emile@old.example', 'Boot E.', 0, '2026-04-01'), (103, 'other@boot.example', 'Boot of Bob', 1, '2026-05-01')`,
	} {
		b.Exec(q)
	}
	check("with mail", map[string]string{
		// Written to, by date; contacts by name, the preferred address first; others.
		"boot":  zoe + ", " + last + ", " + anna + ", " + emile + ", " + emile2 + ", " + stranger,
		"z.":    zoe, // the name of the contact wins
		"other": "", "shop": stranger,
	})
	if got := suggestions(t, b.store, 2, "boot"); got != "Boot of Bob <other@boot.example>, Bob's Boot <secret@boot.example>" {
		t.Errorf("Bob sees %s", got)
	}
}

// fillMany stores 5000 contacts, 500 of them with photos, and 20,000 addresses
// from mail.
func fillMany(tb testing.TB, database *sql.DB) {
	tb.Helper()
	ctx := context.Background()
	first, last := []string{"Anna", "Émile", "Jürgen", "Lena", "Zoë", "Marie", "Paul"}, []string{"Müller", "Jansen", "Söder", "Łukasz", "Schmidt", "Weber"}
	picture := photo(1 << 20)
	err := db.Transaction(ctx, database, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO accounts (id, user_id, name, color) VALUES (7001, 1, 'Scrinium', ''); INSERT INTO logins (id, account_id, username) VALUES (7001, 7001, 'x'); INSERT INTO dav_settings (account_id, login_id, builtin) VALUES (7001, 7001, 1);
			INSERT INTO dav_collections (id, user_id, account_id, kind, path, name, color, read_only) VALUES (1, 1, 7001, 'addressbook', '/', 'x', '', 0);
			INSERT INTO accounts (id, user_id, name, color) VALUES (1, 1, 'a', ''); INSERT INTO logins (id, account_id, username) VALUES (1, 1, 'a'); INSERT INTO mail_settings (account_id, login_id, email, imap_host, smtp_host) VALUES (1, 1, 'a', 'x', 'x')`); err != nil {
			return err
		}
		for i := range 5000 {
			extra := []string{fmt.Sprintf("EMAIL:c%d@example.org", i), fmt.Sprintf("EMAIL:work%d@firm%d.example", i, i%300), "TEL:1", "ORG:Firm " + fmt.Sprint(i%300)}
			if i%10 == 0 {
				extra = append(extra, picture)
			}
			text := davtest.Contact(fmt.Sprint(i), fmt.Sprintf("%s %s %d", first[i%len(first)], last[i%len(last)], i), extra...)
			if _, err := tx.Exec(`INSERT INTO dav_objects (id, collection_id, path, etag, uid, data) VALUES (?, 1, ?, 'x', 'x', ?)`, i+1, fmt.Sprint(i), text); err != nil {
				return err
			}
			_, index, err := read(text)
			if err == nil {
				err = index(ctx, tx, 1, int64(i+1))
			}
			if err != nil {
				return err
			}
		}
		for i := range 20_000 {
			addr := fmt.Sprintf("m%d@mail%d.example", i, i%900)
			if i%8 == 0 {
				addr = fmt.Sprintf("c%d@example.org", i/8)
			}
			if _, err := tx.Exec(`INSERT INTO addresses (account_id, addr, name, written, last_at) VALUES (1, ?, ?, ?, ?)`,
				addr, first[i%len(first)]+" "+last[i%len(last)], i%5 == 0, fmt.Sprintf("2026-01-01T%06d", i)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		tb.Fatal(err)
	}
}

func TestSuggestManyIsFast(t *testing.T) {
	if testing.Short() {
		t.Skip("stores 700 MB")
	}
	b := newBench(t, "http://127.0.0.1:1")
	b.Sync.Close()
	fillMany(t, b.DB)
	for _, query := range []string{"a", "m", "c", "ma", "mü", "mul", "lena", "jurgen soder", "work12", "firm", "example", "zzz"} {
		var took []time.Duration
		var n int
		for range 15 {
			start := time.Now()
			list, err := b.store.Suggest(context.Background(), 1, query, 8)
			if err != nil {
				t.Fatal(err)
			}
			took, n = append(took, time.Since(start)), len(list)
		}
		slices.Sort(took)
		t.Logf("%-14q %d found, %6.1f ms, at most %.1f ms", query, n, took[7].Seconds()*1000, took[14].Seconds()*1000)
		// The fastest one, because a test machine may be busy. It is about 10 ms on an ordinary computer.
		if took[0] > 100*time.Millisecond {
			t.Errorf("%q takes %s", query, took[0])
		}
	}
	start := time.Now()
	if books, err := b.store.AddressBooks(context.Background(), 1); err != nil || books[0].Contacts != 5000 {
		t.Errorf("%+v %v", books, err)
	}
	t.Logf("address books: %s", time.Since(start))
}
