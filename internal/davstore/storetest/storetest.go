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

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/auth/authtest"
	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/dav/davtest"
	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/secrets"
)

// Bench has the users 1 and 2 and a store that is synced. Everyone has at most one account, on the server
// at the address, which is the built-in one.
type Bench struct {
	T        *testing.T
	DB       *sql.DB
	Accounts *accounts.Store
	Store    *davstore.Store
	Sync     *davstore.Syncer
	Opts     davstore.Options // after a change, Restart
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
		authtest.AddUser(t, database, name)
	}
	box, err := secrets.New(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	store := accounts.NewStore(database, box)
	store.SetBuiltin(u)
	b := &Bench{T: t, DB: database, Accounts: store, Store: davstore.NewStore(database, store, kinds...), Kind: kinds[0],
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

// Login connects a user to the server, or gives them another login there.
func (b *Bench) Login(userID int64, name, password string) {
	b.T.Helper()
	if _, err := b.TryLogin(userID, name, password); err != nil {
		b.T.Fatal(err)
	}
}

// TryLogin does what the handler for accounts does.
func (b *Bench) TryLogin(userID int64, name, password string) (id int64, err error) {
	id = b.AccountOf(userID)
	in := accounts.Settings{Enabled: true, DAV: &accounts.DAVSettings{Builtin: true, Username: name}}
	if id, err = b.Save(userID, id, in, accounts.Passwords{DAVPassword: &password}); err == nil {
		b.Sync.AccountChanged(context.Background(), id)
	}
	return id, err
}

// Save tries and stores an account. The id is 0 for a new one.
func (b *Bench) Save(userID, id int64, in accounts.Settings, p accounts.Passwords) (int64, error) {
	ctx := context.Background()
	servers, err := b.Accounts.Servers(ctx, userID, id, in, p)
	if err != nil {
		return id, err
	}
	found, err := b.Store.Find(ctx, *servers.DAV)
	if err != nil {
		return id, err
	}
	if id == 0 {
		var a accounts.Account
		a, err = b.Accounts.Create(ctx, userID, in, p)
		id = a.ID
	} else {
		_, err = b.Accounts.Update(ctx, userID, id, func(s *accounts.Settings) error { *s = in; return nil }, p)
	}
	if err != nil {
		return id, err
	}
	return id, b.Store.SaveFound(ctx, id, found)
}

// Logout deletes the account of a user.
func (b *Bench) Logout(userID int64) {
	b.T.Helper()
	id := b.AccountOf(userID)
	if err := b.Accounts.Delete(context.Background(), userID, id); err != nil {
		b.T.Fatal(err)
	}
	b.Sync.AccountRemoved(id)
}

// AccountOf returns the first account of a user with calendars and contacts, or 0.
func (b *Bench) AccountOf(userID int64) (id int64) {
	b.DB.QueryRow(`SELECT a.id FROM accounts AS a JOIN dav_settings ON account_id = a.id WHERE a.user_id = ? ORDER BY a.id`, userID).Scan(&id) //nolint:errcheck // 0 without one
	return id
}

// Now starts a sync.
func (b *Bench) Now(userID int64) { b.Sync.Now(userID, b.Kind) }

func (b *Bench) Status(userID int64) *davstore.Status {
	return b.Sync.Status(b.AccountOf(userID), b.Kind)
}

// Wait gives slow computers a lot of time.
func (b *Bench) Wait(what string, ok func() bool) {
	b.T.Helper()
	b.WaitUpTo(time.Minute, what, ok)
}

// WaitUpTo is for what takes a server long: the first sync of the test with the most events needs
// 8 seconds on a fast computer, 16 on a single core, and more than 30 next to other tests in CI.
func (b *Bench) WaitUpTo(longest time.Duration, what string, ok func() bool) {
	b.T.Helper()
	for deadline := time.Now().Add(longest); !ok(); time.Sleep(3 * time.Millisecond) {
		if time.Now().After(deadline) {
			b.T.Fatalf("%s: status %+v", what, b.Status(1))
		}
	}
}

// Settle waits until no sync is running or due, so that none hides a mistake.
func (b *Bench) Settle() {
	b.T.Helper()
	b.Wait("the sync to rest", func() bool { return b.Sync.Resting(b.AccountOf(1), b.Kind) })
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
