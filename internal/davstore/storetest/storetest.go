// Package storetest runs a davstore against a server, for the packages that
// know what the objects mean.
package storetest

import (
	"context"
	"database/sql"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/secrets"
)

// Bench has the users 1 and 2 and a store that is synced.
type Bench struct {
	T     *testing.T
	DB    *sql.DB
	Store *davstore.Store
	Sync  *davstore.Syncer
	Opts  davstore.Options // after a change, Restart
	// Kind is the one that the methods look at.
	Kind *davstore.Kind
	// Only limits Compare to collections with this beginning of the name. Real
	// servers have others.
	Only string
}

// New returns a bench for the server at address. Every kind is synced, and the
// first one is Bench.Kind.
func New(t *testing.T, address string, kinds ...*davstore.Kind) *Bench {
	t.Helper()
	database, err := db.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	for _, name := range []string{"one", "two"} {
		if err := auth.New(database).AddUser(context.Background(), name, "correct horse battery"); err != nil {
			t.Fatal(err)
		}
	}
	box, err := secrets.New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	b := &Bench{T: t, DB: database, Store: davstore.NewStore(database, box, u, kinds...), Kind: kinds[0],
		Opts: davstore.Options{Poll: time.Hour, MinBackoff: 10 * time.Millisecond}}
	b.Restart()
	return b
}

// Restart begins with a new Syncer.
func (b *Bench) Restart() {
	b.T.Helper()
	if b.Sync != nil {
		b.Sync.Close()
	}
	b.Sync = davstore.NewSyncer(b.Store, events.NewHub(), b.Opts)
	if err := b.Sync.Start(); err != nil {
		b.T.Fatal(err)
	}
	b.T.Cleanup(b.Sync.Close)
}

func (b *Bench) Login(userID int64, name, password string) {
	b.T.Helper()
	if err := b.Store.Save(context.Background(), userID, name, password); err != nil {
		b.T.Fatal(err)
	}
	b.Sync.LoginChanged(userID)
}

// Now starts a sync.
func (b *Bench) Now(userID int64) { b.Sync.Now(userID, b.Kind) }

func (b *Bench) Status(userID int64) *davstore.Status { return b.Sync.Status(userID, b.Kind) }

// Wait gives slow computers a lot of time: the first sync of the test with the
// most events takes 8 seconds on a fast one, and 16 on a single core.
func (b *Bench) Wait(what string, ok func() bool) {
	b.T.Helper()
	for deadline := time.Now().Add(time.Minute); !ok(); time.Sleep(3 * time.Millisecond) {
		if time.Now().After(deadline) {
			b.T.Fatalf("%s: status %+v", what, b.Status(1))
		}
	}
}

// Settle waits until no sync is running or due, so that none hides a mistake.
func (b *Bench) Settle() {
	b.T.Helper()
	b.Wait("the sync to rest", func() bool { return b.Sync.Resting(1, b.Kind) })
}

func (b *Bench) Exec(query string) {
	b.T.Helper()
	if _, err := b.DB.Exec(query); err != nil {
		b.T.Fatal(err)
	}
}

func (b *Bench) Count(query string) (n int) {
	b.T.Helper()
	if err := b.DB.QueryRow(query).Scan(&n); err != nil {
		b.T.Fatal(err)
	}
	return n
}

// CollectionID waits for a collection of user 1 with this name.
func (b *Bench) CollectionID(name string) (id int64) {
	b.T.Helper()
	b.Wait("collection "+name, func() bool {
		b.DB.QueryRow(`SELECT id FROM dav_collections WHERE name = ? AND user_id = 1 AND kind = ?`, name, b.Kind.Name).Scan(&id) //nolint:errcheck
		return id != 0
	})
	return id
}

// Compare checks that the copy of user 1 is what the server has.
func (b *Bench) Compare(when string, s davtest.Server) {
	b.T.Helper()
	b.CheckIndex(when)
	ctx := context.Background()
	client := dav.New(s.URL, s.Username, s.Password)
	for id, path := range b.strings(`SELECT id, path FROM dav_collections WHERE user_id = 1 AND kind = ? AND name LIKE ? || '%'`, b.Kind.Name, b.Only) {
		items, err := client.List(ctx, path)
		if err != nil {
			b.T.Fatal(err)
		}
		texts, etags := map[string]string{}, map[string]string{}
		for object, path := range b.strings(`SELECT id, path FROM dav_objects WHERE collection_id = ?`, id) {
			for text, etag := range b.strings(`SELECT data, etag FROM dav_objects WHERE id = ?`, object) {
				texts[dav.PathKey(path)], etags[dav.PathKey(path)] = text, etag
			}
		}
		if len(items) != len(texts) {
			b.T.Errorf("%s: %d objects on the server, %d here", when, len(items), len(texts))
		}
		for _, item := range items {
			data, etag, err := client.Get(ctx, item.Path)
			if err != nil {
				b.T.Fatal(err)
			}
			plain := func(s string) string { return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n")) }
			if key := dav.PathKey(item.Path); plain(texts[key]) != plain(string(data)) || etags[key] != etag {
				b.T.Errorf("%s: %s differs from the server", when, item.Path)
			}
		}
	}
}

// CheckIndex checks that searches find exactly what the lists show.
func (b *Bench) CheckIndex(when string) {
	b.T.Helper()
	if n := b.Count(`SELECT COUNT(*) FROM ` + b.Kind.Table + ` AS i WHERE NOT EXISTS (` + b.Kind.Indexed + `)`); n != 0 {
		b.T.Errorf("%s: %d objects are not in the index", when, n)
	}
	if n := b.Count(`SELECT (SELECT COUNT(*) FROM contact_search) - (SELECT COUNT(*) FROM contacts) + 1000 * ((SELECT COUNT(*) FROM event_search) - (SELECT COUNT(*) FROM event_texts))`); n != 0 {
		b.T.Errorf("%s: the index has something else than the tables (%d)", when, n)
	}
	if n := b.Count(`SELECT (SELECT COUNT(*) FROM task_search) - (SELECT COUNT(*) FROM tasks) + (SELECT COUNT(*) FROM tasks_to_read)`); n != 0 {
		b.T.Errorf("%s: the index of tasks has something else than the table (%d)", when, n)
	}
	for _, index := range []string{"contact_search", "event_search", "task_search"} {
		b.Exec(`INSERT INTO ` + index + ` (` + index + `) VALUES ('integrity-check')`)
	}
}

// strings returns the second column by the first.
func (b *Bench) strings(query string, args ...any) map[string]string {
	b.T.Helper()
	rows, err := b.DB.Query(query, args...)
	if err != nil {
		b.T.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			b.T.Fatal(err)
		}
		out[k] = v
	}
	return out
}
