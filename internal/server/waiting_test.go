package server

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/backup"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/db/dbtest"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/search"
)

// TestMeasureWaiting says how long lists and the search take while something else is written, with one connection for
// everything and with others that only read. SCRINIUM_MEASURE is a folder for the database, which is made once:
//
//	SCRINIUM_MEASURE=/var/tmp/measure go test ./internal/server -run MeasureWaiting -v
//
// User 1 has 100,000 messages in account 1 and 20,000 in account 2, and user 2 has 40,000 in account 3.
func TestMeasureWaiting(t *testing.T) {
	dir := os.Getenv("SCRINIUM_MEASURE")
	if dir == "" {
		t.Skip("only on request")
	}
	base := filepath.Join(dir, "base.db")
	if _, err := os.Stat(base); err != nil {
		start := time.Now()
		fill(t, base)
		t.Logf("made the database in %v", time.Since(start).Round(time.Second))
	}
	if os.Getenv("SCRINIUM_MEASURE_ONLY") == "make" {
		return
	}
	for _, s := range scenarios {
		if only := os.Getenv("SCRINIUM_MEASURE_ONLY"); only != "" && !strings.Contains(s.name, only) {
			continue
		}
		for _, readers := range []int{0, 3} {
			measureWaiting(t, base, s, readers)
		}
	}
}

const mailsOfUser = 100_000

// mailOf makes one of many messages. Four are a conversation.
func mailOf(n int) cache.Envelope {
	e := cache.Envelope{
		UID: uint32(n), MessageID: fmt.Sprintf("m%d@x.test", n), ThreadKey: fmt.Sprintf("m%d@x.test", n-n%4), Subject: fmt.Sprintf("Report %d of project%d for week %d", n, n%700, n%52),
		From: cache.Address{Name: fmt.Sprint("Person ", n%900), Addr: fmt.Sprintf("p%d@x.test", n%900)}, To: []cache.Address{{Name: "Me", Addr: "me@x.test"}, {Addr: fmt.Sprintf("q%d@x.test", n%300)}},
		ReceivedAt: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(n) * 20 * time.Minute), Size: 20_000,
	}
	if n%4 != 0 {
		e.InReplyTo = fmt.Sprintf("m%d@x.test", n-1)
	}
	if n%20 != 0 {
		e.Flags = cache.Flags{`\Seen`}
	}
	return e
}

func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func folders(t testing.TB, store *cache.Store, account int64) (inbox, archive int64) {
	t.Helper()
	boxes, _, err := store.SyncFolders(t.Context(), account, []cache.Folder{{Name: "INBOX", Role: cache.Inbox}, {Name: "Archive", Role: cache.Archive}})
	must(t, err)
	for _, b := range boxes {
		if b.Name == "INBOX" {
			inbox = b.ID
		} else {
			archive = b.ID
		}
	}
	return inbox, archive
}

func batchOf(from, n int) []cache.Envelope {
	list := make([]cache.Envelope, n)
	for i := range list {
		list[i] = mailOf(from + i)
	}
	return list
}

func fill(t testing.TB, path string) {
	t.Helper()
	database, err := db.Open(t.Context(), path+".new", db.WithKey(dbtest.Box()))
	must(t, err)
	_, err = database.Exec(`INSERT INTO users (id, name, password_hash, admin) VALUES (1, 'ann', 'x', 1), (2, 'bob', 'x', 0);` +
		dbtest.MailAccount(1, 1, "me@x.test") + dbtest.MailAccount(2, 1, "other@x.test") + dbtest.MailAccount(3, 2, "bob@x.test") + dbtest.MailAccount(4, 1, "new@x.test") +
		`INSERT INTO drafts (id, user_id, account_id, created_at, updated_at) VALUES (1, 1, 1, 1767225600000, 1767225600000)`)
	must(t, err)
	store := cache.NewStore(database)
	for account, n := range map[int64]int{1: mailsOfUser, 2: 20_000, 3: 40_000} {
		inbox, archive := folders(t, store, account)
		for i := 0; i < n; i += 500 {
			box := inbox
			if i < n*6/10 {
				box = archive
			}
			_, err := store.Save(t.Context(), box, batchOf(i+1, 500))
			must(t, err)
		}
	}
	_, err = database.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	must(t, err)
	must(t, database.Close())
	must(t, os.Rename(path+".new", path))
}

type bench struct {
	*testing.T
	db    *sql.DB
	store *cache.Store
	path  string
}

// scenarios are what is written meanwhile. Those without an end go on for some seconds.
var scenarios = []struct {
	name  string
	write func(ctx context.Context, b *bench) error
}{
	{"nothing", func(ctx context.Context, b *bench) error { <-ctx.Done(); return nil }},
	{"everyday: each 200 ms, three new messages and the flags of 50", func(ctx context.Context, b *bench) error {
		inbox, _ := folders(b, b.store, 1)
		for n := 500_000; ctx.Err() == nil; n += 3 {
			if _, err := b.store.Save(ctx, inbox, batchOf(n, 3)); err != nil {
				return err
			}
			updates := make([]cache.FlagUpdate, 50)
			for i := range updates {
				updates[i] = cache.FlagUpdate{UID: uint32(mailsOfUser - i), Flags: [][]string{{`\Seen`}, {}}[n%2]}
			}
			if _, err := b.store.UpdateFlags(ctx, inbox, updates); err != nil {
				return err
			}
			time.Sleep(200 * time.Millisecond)
		}
		return nil
	}},
	{"first sync of 20,000 messages", func(ctx context.Context, b *bench) error {
		_, archive := folders(b, b.store, 4)
		for n := 0; n < 20_000 && ctx.Err() == nil; n += 200 { // as the worker does
			if _, err := b.store.Save(context.WithoutCancel(ctx), archive, batchOf(600_000+n, 200)); err != nil {
				return err
			}
		}
		return nil
	}},
	{"the same, if the search index were filled once for each 200", func(ctx context.Context, b *bench) error {
		if _, err := b.db.Exec(`DROP TRIGGER message_search_insert`); err != nil {
			return err
		}
		_, archive := folders(b, b.store, 4)
		for n := 0; n < 20_000 && ctx.Err() == nil; n += 200 {
			var last int64
			if err := b.db.QueryRow(`SELECT MAX(id) FROM messages`).Scan(&last); err != nil {
				return err
			}
			if _, err := b.store.Save(context.WithoutCancel(ctx), archive, batchOf(600_000+n, 200)); err != nil {
				return err
			}
			if _, err := b.db.Exec(`INSERT INTO message_search (rowid, subject, sender, recipients, snippet) SELECT id, subject, sender, recipients, snippet FROM message_search_source WHERE id > ?`, last); err != nil {
				return err
			}
		}
		return nil
	}},
	{"attachments of 20 MB, one after the other", func(ctx context.Context, b *bench) error {
		data := make([]byte, 20_000_000)
		for ctx.Err() == nil {
			if _, err := b.db.Exec(`INSERT INTO uploads (draft_id, name, type, size, data) VALUES (1, 'a', 'image/png', ?, ?)`, len(data), data); err != nil {
				return err
			}
			time.Sleep(time.Second)
		}
		return nil
	}},
	{"backup", func(ctx context.Context, b *bench) error {
		_, err := backup.Make(context.WithoutCancel(ctx), b.path, b.path+".backup", time.Now())
		return err
	}},
	{"deleting an account with 20,000 messages", func(ctx context.Context, b *bench) error {
		return accounts.NewStore(b.db, dbtest.Box()).Delete(context.WithoutCancel(ctx), 1, 2)
	}},
	{"deleting a user with 40,000 messages", func(ctx context.Context, b *bench) error {
		_, err := auth.New(b.db, dbtest.Box()).Delete(context.WithoutCancel(ctx), 2)
		return err
	}},
}

func measureWaiting(t *testing.T, base string, s struct {
	name  string
	write func(ctx context.Context, b *bench) error
}, readers int) {
	t.Helper()
	path := filepath.Join(filepath.Dir(base), "run.db")
	clean := func() {
		for _, end := range []string{"", "-wal", "-shm", ".lock", ".backup"} {
			os.Remove(path + end)
		}
	}
	clean()
	defer clean()
	in, err := os.Open(base)
	must(t, err)
	out, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o600)
	must(t, err)
	_, err = io.Copy(out, in)
	must(t, errors.Join(err, out.Sync(), out.Close(), in.Close()))

	database, err := db.Open(t.Context(), path, db.WithKey(dbtest.Box()))
	must(t, err)
	defer database.Close()
	b := &bench{t, database, cache.NewStore(database), path}
	from := database
	if readers > 0 { // the quick trial
		from, err = sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)&_pragma=query_only(1)")
		must(t, err)
		defer from.Close()
		from.SetMaxOpenConns(readers)
		from.SetMaxIdleConns(readers)
	}
	lists := cache.NewStore(from)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var mu sync.Mutex
	took := map[string][]time.Duration{}
	var all sync.WaitGroup
	again := func(name string, pause time.Duration, read func(i int) error) {
		all.Go(func() {
			for i := 0; ctx.Err() == nil; i++ {
				start := time.Now()
				// Each request asks first who it is from.
				var id int64
				err := from.QueryRow(`SELECT id FROM users WHERE id = 1 AND NOT locked`).Scan(&id)
				if err == nil {
					err = read(i)
				}
				d := time.Since(start)
				if err != nil {
					t.Errorf("%s: %v", name, err)
					return
				}
				mu.Lock()
				took[name] = append(took[name], d)
				mu.Unlock()
				time.Sleep(pause)
			}
		})
	}
	cursor := ""
	again("list", 30*time.Millisecond, func(int) error { // someone scrolls
		p, err := lists.View(t.Context(), 1, 0, cache.AllInboxes, true, cache.Part{Before: cursor, Limit: 100})
		cursor = p.NextCursor
		return err
	})
	again("search", 200*time.Millisecond, func(i int) error {
		q, err := search.Parse(fmt.Sprintf("project%d", i%700), time.UTC)
		if err == nil {
			_, err = lists.Search(t.Context(), 1, q, cache.Scope{}, cache.Part{Limit: 100})
		}
		return err
	})
	again("menu", 500*time.Millisecond, func(int) error {
		_, err := lists.Views(t.Context(), 1)
		return err
	})
	time.Sleep(time.Second) // until everything was read once
	mu.Lock()
	clear(took)
	mu.Unlock()
	stop := time.AfterFunc(6*time.Second, cancel)
	start := time.Now()
	err = s.write(ctx, b)
	wrote := time.Since(start)
	stop.Stop()
	cancel()
	all.Wait()
	if err != nil && !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}

	how := "one connection"
	if readers > 0 {
		how = fmt.Sprintf("and %d readers ", readers)
	}
	line := fmt.Sprintf("%-62s %s took %6d ms", s.name, how, wrote.Milliseconds())
	for _, name := range []string{"list", "search", "menu"} {
		d := took[name]
		slices.Sort(d)
		at := func(p float64) float64 {
			return float64(d[min(len(d)-1, int(p*float64(len(d))))].Microseconds()) / 1000
		}
		line += fmt.Sprintf(" | %s %4d: %6.1f %7.1f %7.1f", name, len(d), at(.5), at(.99), at(1))
	}
	t.Log(line)
}
