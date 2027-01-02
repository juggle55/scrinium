package access

import (
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"testing"

	"github.com/juggle55/scrinium/internal/db"
)

const alice, bob = 1, 2

// filled has one of everything for both users, and something more that is
// deleted again. The ids of each kind are in a range of their own, so that none
// of them is also one of another kind.
func filled(t *testing.T) *sql.DB {
	t.Helper()
	database, err := db.Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := database.Exec(query, args...); err != nil {
			t.Fatalf("%s: %v", query, err)
		}
	}
	exec(`INSERT INTO users (id, name, password_hash) VALUES (1, 'alice', ''), (2, 'bob', '')`)
	for i, user := range []int{alice, bob, alice} {
		n := i + 1
		for _, query := range fixtures {
			exec(query, sql.Named("n", n), sql.Named("user", user))
		}
	}
	for _, query := range deletions {
		exec(query)
	}
	return database
}

// fixtures store something with the number :n for :user.
var fixtures = []string{
	`INSERT INTO accounts (id, user_id, name, color) VALUES (100 + :n, :user, 'a@x.test', ''); INSERT INTO logins (id, account_id, username) VALUES (100 + :n, 100 + :n, ''); INSERT INTO mail_settings (account_id, login_id, email, imap_host, smtp_host) VALUES (100 + :n, 100 + :n, 'a@x.test', '', '')`,
	`INSERT INTO mailboxes (id, account_id, name) VALUES (200 + :n, 100 + :n, 'INBOX')`,
	`INSERT INTO messages (id, mailbox_id, uid, received_at) VALUES (300 + :n, 200 + :n, 1, 1767225600000)`,
	`UPDATE senders SET id = 400 + :n WHERE account_id = 100 + :n`,
	`INSERT INTO drafts (id, user_id, created_at, updated_at) VALUES (500 + :n, :user, 1767225600000, 1767225600000)`,
	`INSERT INTO templates (id, user_id, name, subject, body, updated_at) VALUES (1500 + :n, :user, '', '', '', 1767225600000)`,
	`INSERT INTO uploads (id, draft_id, name, type, size, data) VALUES (600 + :n, 500 + :n, '', '', 0, '')`,
	`INSERT INTO outbox (id, user_id, account_id, message_id, sender, recipients, subject, message, next_attempt_at, created_at)
		VALUES (700 + :n, :user, 100 + :n, '', '', '[]', '', '', 1767225600000, 1767225600000)`,
	`INSERT OR IGNORE INTO accounts (id, user_id, name, color) VALUES (7000 + :user, :user, 'Scrinium', ''); INSERT OR IGNORE INTO logins (id, account_id, username) VALUES (7000 + :user, 7000 + :user, ''); INSERT OR IGNORE INTO dav_settings (account_id, login_id, builtin) VALUES (7000 + :user, 7000 + :user, 1)`,
	`INSERT INTO dav_collections (id, user_id, account_id, kind, path, name, color, read_only) VALUES (800 + :n, :user, 7000 + :user, 'calendar', 'c' || :n, '', '', 0)`,
	`INSERT INTO dav_objects (id, collection_id, path, etag, uid, data) VALUES (900 + :n, 800 + :n, '', '', '', '')`,
	`INSERT INTO dav_collections (id, user_id, account_id, kind, path, name, color, read_only) VALUES (1000 + :n, :user, 7000 + :user, 'addressbook', 'b' || :n, '', '', 0)`,
	`INSERT INTO dav_objects (id, collection_id, path, etag, uid, data) VALUES (1100 + :n, 1000 + :n, '', '', '', '')`,
	`INSERT INTO contacts (object_id, collection_id, name, first_name, last_name, nickname, organization, phones, has_photo) VALUES (1100 + :n, 1000 + :n, '', '', '', '', '', '[]', 0)`,
	`INSERT INTO sessions (id, token_hash, user_id, created_at, last_seen_at, expires_at) VALUES (1200 + :n, :n, :user, 1767225600000, 1767225600000, 1767225600000)`,
	`INSERT INTO push_devices (id, user_id, session_id, endpoint_hash, subscription_enc, contact, name, language, created_at) VALUES (1300 + :n, :user, 1200 + :n, :n, '', '', '', '', 1767225600000)`,
	`INSERT INTO events (object_id, collection_id, first_at) VALUES (900 + :n, 800 + :n, 0)`,
	`INSERT INTO passkeys (id, user_id, credential_id, public_key, algorithm, rp_id, name, created_at) VALUES (1400 + :n, :user, :n, '', -7, '', '', 1767225600000)`,
}

// deletions remove number 3.
var deletions = []string{
	`DELETE FROM outbox WHERE id = 703`,
	`DELETE FROM drafts WHERE id = 503`,
	`DELETE FROM templates WHERE id = 1503`,
	`DELETE FROM sessions WHERE id = 1203`,
	`DELETE FROM passkeys WHERE id = 1403`,
	`DELETE FROM dav_collections WHERE id IN (803, 1003)`,
	`DELETE FROM accounts WHERE id = 103`,
}

// kinds are all of them with where their ids begin.
var kinds = map[Kind]int64{Account: 100, Mailbox: 200, Message: 300, Sender: 400, Draft: 500, Upload: 600, Outgoing: 700, Calendar: 800, Event: 900, AddressBook: 1000, Contact: 1100, Session: 1200, Device: 1300, Passkey: 1400, Template: 1500}

func TestEachKind(t *testing.T) {
	c := New(filled(t), nil)
	for kind, first := range kinds {
		t.Run(kind.String(), func(t *testing.T) {
			ask := func(what string, user, id int64, want error) {
				t.Helper()
				for _, need := range []Level{Read, Write} {
					g, err := c.Ask(t.Context(), user, need, kind, id)
					if !errors.Is(err, want) {
						t.Errorf("%s: %v, want %v", what, err, want)
					}
					if want == nil && g != (Grant{Owner: user, Level: Write}) || want != nil && g != (Grant{}) {
						t.Errorf("%s: %+v", what, g)
					}
				}
			}
			ask("own", alice, first+1, nil)
			ask("bob's own", bob, first+2, nil)
			ask("someone else's", alice, first+2, ErrNothing)
			ask("someone else's", bob, first+1, ErrNothing)
			ask("deleted", alice, first+3, ErrNothing)
			ask("never existed", alice, 9999, ErrNothing)
			ask("no id", alice, 0, ErrNothing)
			ask("negative", alice, -1, ErrNothing)
			ask("nobody", 0, first+1, ErrNothing)
			for other, begin := range kinds {
				if other != kind {
					ask(fmt.Sprintf("id of a %s", other), alice, begin+1, ErrNothing)
				}
			}
			grants, err := c.Each(t.Context(), alice, kind, []int64{first + 1, first + 2, first + 3, 9999, first + 1})
			if err != nil || len(grants) != 1 || grants[first+1] != (Grant{Owner: alice, Level: Write}) {
				t.Errorf("several: %+v, %v", grants, err)
			}
		})
	}
	if grants, err := c.Each(t.Context(), alice, Message, nil); err != nil || len(grants) != 0 {
		t.Errorf("none: %+v, %v", grants, err)
	}
}

// An account has mail, calendars, or both, and only what it has can be changed there.
func TestCalendarServer(t *testing.T) {
	database := filled(t)
	c := New(database, nil)
	check := func(what string, kind Kind, id int64, need Level, want error) {
		t.Helper()
		if g, err := c.Ask(t.Context(), alice, need, kind, id); !errors.Is(err, want) || (err == nil) != (g.Owner == alice) {
			t.Errorf("%s: %+v, %v", what, g, err)
		}
	}
	check("her own", CalendarServer, 7001, Write, nil)
	check("that of bob", CalendarServer, 7002, Read, ErrNothing)
	check("an account with only mail", CalendarServer, 101, Read, ErrNothing)
	check("the mail of one without", Mail, 7001, Read, ErrNothing)
	check("the account itself", Account, 7001, Write, nil)
	for _, closed := range []string{"read_only = 1", "enabled = 0"} {
		if _, err := database.Exec(`UPDATE accounts SET ` + closed + ` WHERE id = 7001`); err != nil {
			t.Fatal(err)
		}
		check(closed, CalendarServer, 7001, Write, ErrReadOnly)
		check(closed, CalendarServer, 7001, Read, nil)
		check(closed, Calendar, 801, Write, ErrReadOnly)
		check(closed, Account, 7001, Write, nil)
		if _, err := database.Exec(`UPDATE accounts SET read_only = 0, enabled = 1`); err != nil {
			t.Fatal(err)
		}
	}
}

// TestReadOnly is about what can only be read, although it belongs to the user, and what
// they can still change, because only Scrinium knows it.
func TestReadOnly(t *testing.T) {
	database := filled(t)
	c := New(database, nil)
	mail, dav := []Kind{Mail, Mailbox, Message, Sender}, []Kind{Calendar, Event, AddressBook, Contact}
	first := maps.Clone(kinds)
	first[Mail] = first[Account]
	check := func(what string, closed ...Kind) {
		t.Helper()
		for kind, begin := range first {
			want := Grant{Owner: alice, Level: Write}
			if slices.Contains(closed, kind) {
				want.Level = Read
			}
			g, err := c.Ask(t.Context(), alice, Read, kind, begin+1)
			if err != nil || g != want {
				t.Errorf("%s: %s: %+v, %v", what, kind, g, err)
			}
			if _, err := c.Ask(t.Context(), alice, Write, kind, begin+1); errors.Is(err, ErrReadOnly) != (want.Level == Read) {
				t.Errorf("%s: writing to a %s: %v", what, kind, err)
			}
			if g, err := c.Ask(t.Context(), bob, Read, kind, begin+2); err != nil || g != (Grant{Owner: bob, Level: Write}) {
				t.Errorf("%s: bob's %s: %+v, %v", what, kind, g, err)
			}
			if _, err := c.Ask(t.Context(), bob, Read, kind, begin+1); !errors.Is(err, ErrNothing) {
				t.Errorf("%s: bob reads a %s of alice: %v", what, kind, err)
			}
		}
		for _, id := range []int64{801, 1001} {
			_, err := c.Ask(t.Context(), alice, Write, Collection, id)
			_, settings := c.Ask(t.Context(), alice, Write, CollectionSettings, id)
			if errors.Is(err, ErrReadOnly) != slices.Contains(closed, Calendar) || settings != nil {
				t.Errorf("%s: collection %d: %v, its settings: %v", what, id, err, settings)
			}
		}
	}
	set := func(query string) {
		t.Helper()
		if _, err := database.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	check("nothing")
	set(`UPDATE accounts SET read_only = 1 WHERE user_id = 1`)
	check("the account", slices.Concat(mail, dav)...)
	set(`UPDATE accounts SET read_only = 0`)
	set(`UPDATE dav_collections SET read_only = 1 WHERE user_id = 1`)
	check("collections, by the server", dav...)
	set(`UPDATE dav_collections SET user_read_only = 1 WHERE user_id = 1`)
	check("collections, by both", dav...)
	set(`UPDATE dav_collections SET read_only = 0`)
	check("collections, by the user", dav...)
	set(`UPDATE dav_collections SET user_read_only = 0`)
	check("nothing any more")
}

func TestEnough(t *testing.T) {
	for _, test := range []struct {
		has, need Level
		want      error
	}{
		{Nothing, Read, ErrNothing}, {Nothing, Write, ErrNothing},
		{Read, Read, nil}, {Read, Write, ErrReadOnly},
		{Write, Read, nil}, {Write, Write, nil},
	} {
		g, err := Grant{Owner: alice, Level: test.has}.enough(test.need)
		if !errors.Is(err, test.want) || (g == Grant{}) != (err != nil) {
			t.Errorf("%+v: %+v, %v", test, g, err)
		}
	}
}

// TestCollection is not part of TestEachKind, because calendars and address books
// are collections, too.
func TestCollection(t *testing.T) {
	c := New(filled(t), nil)
	for id, want := range map[int64]error{801: nil, 1001: nil, 802: ErrNothing, 1002: ErrNothing, 803: ErrNothing, 9999: ErrNothing, 101: ErrNothing} {
		if _, err := c.Ask(t.Context(), alice, Write, Collection, id); !errors.Is(err, want) {
			t.Errorf("%d: %v, want %v", id, err, want)
		}
	}
}

func TestImports(t *testing.T) {
	owners := map[string]int64{"a": alice, "b": bob}
	c := New(nil, func(id string) (int64, bool) { owner, ok := owners[id]; return owner, ok })
	for _, test := range []struct {
		user int64
		id   string
		want error
	}{{alice, "a", nil}, {bob, "b", nil}, {alice, "b", ErrNothing}, {alice, "c", ErrNothing}, {alice, "", ErrNothing}, {0, "a", ErrNothing}, {alice, "1", ErrNothing}} {
		for _, need := range []Level{Read, Write} {
			if g, err := c.AskImport(test.user, need, test.id); !errors.Is(err, test.want) || err == nil && g != (Grant{Owner: test.user, Level: Write}) || err != nil && g != (Grant{}) {
				t.Errorf("%+v: %+v, %v", test, g, err)
			}
		}
	}
	delete(owners, "a")
	if _, err := c.AskImport(alice, Read, "a"); !errors.Is(err, ErrNothing) {
		t.Errorf("after it has ended: %v", err)
	}
}

func TestDatabaseFailure(t *testing.T) {
	database := filled(t)
	database.Close()
	if _, err := New(database, nil).Ask(t.Context(), alice, Read, Account, 101); err == nil || errors.Is(err, ErrNothing) {
		t.Errorf("got %v", err)
	}
}

// shareWithBob makes a share of alice for bob, or changes it.
func shareWithBob(t *testing.T, database *sql.DB, kind string, target int64, permission string) {
	t.Helper()
	column := map[string]string{"account": "account_id", "mailbox": "mailbox_id", "calendar": "collection_id", "addressbook": "collection_id"}[kind]
	if _, err := database.Exec(`INSERT INTO shares (owner_id, grantee_id, kind, `+column+`, permission, created_at) VALUES (1, 2, ?, ?, ?, 1767225600000)
		ON CONFLICT DO UPDATE SET permission = excluded.permission`, kind, target, permission); err != nil {
		t.Fatal(err)
	}
}

// TestShares goes through everything that bob gets with each share, and through
// everything that he does not get.
func TestShares(t *testing.T) {
	for _, test := range []struct {
		kind   string
		target int64
		with   []Kind
	}{
		{"account", 101, []Kind{Mail, Mailbox, Message}},
		{"mailbox", 201, []Kind{Mailbox, Message}},
		{"calendar", 801, []Kind{Calendar, Event}},
		{"addressbook", 1001, []Kind{AddressBook, Contact}},
	} {
		t.Run(test.kind, func(t *testing.T) {
			database := filled(t)
			c := New(database, nil)
			exec := func(query string) {
				t.Helper()
				if _, err := database.Exec(query); err != nil {
					t.Fatal(err)
				}
			}
			check := func(what string, level Level) {
				t.Helper()
				first := maps.Clone(kinds)
				first[Mail] = first[Account]
				for kind, begin := range first {
					var want Grant
					if level > Nothing && slices.Contains(test.with, kind) {
						want = Grant{Owner: alice, Level: level, Shared: true}
					}
					grants, err := c.Each(t.Context(), bob, kind, []int64{begin + 1})
					if err != nil || grants[begin+1] != want {
						t.Errorf("%s: %s: %+v, %v, want %+v", what, kind, grants[begin+1], err, want)
					}
					if g, err := c.Ask(t.Context(), bob, Write, kind, begin+2); err != nil || g != (Grant{Owner: bob, Level: Write}) {
						t.Errorf("%s: bob's own %s: %+v, %v", what, kind, g, err)
					}
				}
			}
			check("no share", Nothing)
			shareWithBob(t, database, test.kind, test.target, "read")
			check("to read", Read)
			shareWithBob(t, database, test.kind, test.target, "write")
			check("to write", Write)

			// The connection limits the share, also when it changes later.
			exec(`UPDATE accounts SET read_only = 1 WHERE id = 101`)
			exec(`UPDATE dav_collections SET user_read_only = 1 WHERE user_id = 1`)
			check("read-only connection", Read)
			exec(`UPDATE accounts SET read_only = 0`)
			exec(`UPDATE dav_collections SET user_read_only = 0`)
			check("writable again", Write)

			exec(`UPDATE users SET locked = 1 WHERE id = 2`)
			grants, err := c.Each(t.Context(), bob, test.with[0], []int64{test.target})
			if err != nil || len(grants) != 0 {
				t.Errorf("locked: %+v, %v", grants, err)
			}
			exec(`UPDATE users SET locked = 0`)
			check("unlocked", Write)
			exec(`DELETE FROM shares`)
			check("ended", Nothing)
		})
	}
}

// The more generous share counts, whichever came first.
func TestTwoShares(t *testing.T) {
	for _, folder := range []string{"read", "write"} {
		database := filled(t)
		account := map[string]string{"read": "write", "write": "read"}[folder]
		shareWithBob(t, database, "mailbox", 201, folder)
		shareWithBob(t, database, "account", 101, account)
		c := New(database, nil)
		for kind, id := range map[Kind]int64{Mailbox: 201, Message: 301} {
			if g, err := c.Ask(t.Context(), bob, Write, kind, id); err != nil || !g.Shared {
				t.Errorf("folder to %s, account to %s: %s: %+v, %v", folder, account, kind, g, err)
			}
		}
	}
}

// TestSharesInTheDatabase is about what the database itself refuses.
func TestSharesInTheDatabase(t *testing.T) {
	database := filled(t)
	for what, values := range map[string]string{
		"with oneself":             `1, 1, 'mailbox', NULL, 201, NULL, 'read'`,
		"someone else's folder":    `2, 1, 'mailbox', NULL, 201, NULL, 'read'`,
		"someone else's account":   `2, 1, 'account', 101, NULL, NULL, 'read'`,
		"someone else's calendar":  `2, 1, 'calendar', NULL, NULL, 801, 'read'`,
		"a calendar as a book":     `1, 2, 'addressbook', NULL, NULL, 801, 'read'`,
		"two targets":              `1, 2, 'mailbox', 101, 201, NULL, 'read'`,
		"no target":                `1, 2, 'mailbox', NULL, NULL, NULL, 'read'`,
		"another target":           `1, 2, 'account', NULL, 201, NULL, 'read'`,
		"another kind":             `1, 2, 'draft', NULL, NULL, 801, 'read'`,
		"another permission":       `1, 2, 'mailbox', NULL, 201, NULL, 'admin'`,
		"someone who is not there": `1, 9, 'mailbox', NULL, 201, NULL, 'read'`,
	} {
		if _, err := database.Exec(`INSERT INTO shares (owner_id, grantee_id, kind, account_id, mailbox_id, collection_id, permission, created_at) VALUES (` + values + `, '')`); err == nil {
			t.Errorf("%s: no error", what)
		}
	}
	shareWithBob(t, database, "mailbox", 201, "read")
	if _, err := database.Exec(`UPDATE shares SET mailbox_id = 202`); err == nil {
		t.Error("a share can move")
	}
	for what, query := range map[string]string{
		"account": `DELETE FROM accounts WHERE id = 101`, "folder": `DELETE FROM mailboxes WHERE id = 201`,
		"owner": `DELETE FROM users WHERE id = 1`, "grantee": `DELETE FROM users WHERE id = 2`,
	} {
		database := filled(t)
		shareWithBob(t, database, "mailbox", 201, "read")
		var left int
		if _, err := database.Exec(`DELETE FROM outbox`); err != nil {
			t.Fatal(err)
		}
		if _, err := database.Exec(query); err != nil {
			t.Fatal(err)
		}
		if err := database.QueryRow(`SELECT COUNT(*) FROM shares`).Scan(&left); err != nil || left != 0 {
			t.Errorf("deleting the %s leaves %d shares, %v", what, left, err)
		}
	}
}
