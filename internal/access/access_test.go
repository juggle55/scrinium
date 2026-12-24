package access

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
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
	`INSERT INTO accounts (id, user_id, display_name, email, imap_host, smtp_host, username) VALUES (100 + :n, :user, '', 'a@x.test', '', '', '')`,
	`INSERT INTO mailboxes (id, account_id, name) VALUES (200 + :n, 100 + :n, 'INBOX')`,
	`INSERT INTO messages (id, mailbox_id, uid, received_at) VALUES (300 + :n, 200 + :n, 1, '')`,
	`UPDATE senders SET id = 400 + :n WHERE account_id = 100 + :n`,
	`INSERT INTO drafts (id, user_id, created_at, updated_at) VALUES (500 + :n, :user, '', '')`,
	`INSERT INTO uploads (id, draft_id, name, type, size, data) VALUES (600 + :n, 500 + :n, '', '', 0, '')`,
	`INSERT INTO outbox (id, user_id, account_id, message_id, sender, recipients, subject, message, next_attempt_at, created_at)
		VALUES (700 + :n, :user, 100 + :n, '', '', '[]', '', '', '', '')`,
	`INSERT OR IGNORE INTO dav_accounts (user_id, username, password_enc) VALUES (:user, '', '')`,
	`INSERT INTO dav_collections (id, user_id, kind, path, name, color, read_only) VALUES (800 + :n, :user, 'calendar', 'c' || :n, '', '', 0)`,
	`INSERT INTO dav_objects (id, collection_id, path, etag, uid, data) VALUES (900 + :n, 800 + :n, '', '', '', '')`,
	`INSERT INTO dav_collections (id, user_id, kind, path, name, color, read_only) VALUES (1000 + :n, :user, 'addressbook', 'b' || :n, '', '', 0)`,
	`INSERT INTO dav_objects (id, collection_id, path, etag, uid, data) VALUES (1100 + :n, 1000 + :n, '', '', '', '')`,
	`INSERT INTO contacts (object_id, collection_id, name, first_name, last_name, nickname, organization, phones, has_photo) VALUES (1100 + :n, 1000 + :n, '', '', '', '', '', '[]', 0)`,
	`INSERT INTO sessions (id, token_hash, user_id, created_at, last_seen_at, expires_at) VALUES (1200 + :n, :n, :user, '', '', '')`,
	`INSERT INTO push_devices (id, user_id, session_id, endpoint_hash, subscription_enc, contact, name, language, created_at) VALUES (1300 + :n, :user, 1200 + :n, :n, '', '', '', '', '')`,
	`INSERT INTO events (object_id, collection_id, first_at) VALUES (900 + :n, 800 + :n, 0)`,
	`INSERT INTO passkeys (id, user_id, credential_id, public_key, algorithm, rp_id, name, created_at) VALUES (1400 + :n, :user, :n, '', -7, '', '', '')`,
}

// deletions remove number 3.
var deletions = []string{
	`DELETE FROM outbox WHERE id = 703`,
	`DELETE FROM drafts WHERE id = 503`,
	`DELETE FROM sessions WHERE id = 1203`,
	`DELETE FROM passkeys WHERE id = 1403`,
	`DELETE FROM dav_collections WHERE id IN (803, 1003)`,
	`DELETE FROM accounts WHERE id = 103`,
}

// kinds are all of them with where their ids begin.
var kinds = map[Kind]int64{Account: 100, Mailbox: 200, Message: 300, Sender: 400, Draft: 500, Upload: 600, Outgoing: 700, Calendar: 800, Event: 900, AddressBook: 1000, Contact: 1100, Session: 1200, Device: 1300, Passkey: 1400}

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
					if want == nil && g != (Grant{user, Write}) || want != nil && g != (Grant{}) {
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
			if err != nil || len(grants) != 1 || grants[first+1] != (Grant{alice, Write}) {
				t.Errorf("several: %+v, %v", grants, err)
			}
		})
	}
	if grants, err := c.Each(t.Context(), alice, Message, nil); err != nil || len(grants) != 0 {
		t.Errorf("none: %+v, %v", grants, err)
	}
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
		g, err := Grant{alice, test.has}.enough(test.need)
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
			if g, err := c.AskImport(test.user, need, test.id); !errors.Is(err, test.want) || err == nil && g != (Grant{test.user, Write}) || err != nil && g != (Grant{}) {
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
