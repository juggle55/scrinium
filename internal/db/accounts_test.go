package db

import (
	"bytes"
	"database/sql"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/juggle55/scrinium/internal/db/dbtest"
	"github.com/juggle55/scrinium/internal/secrets"
)

func ask(t testing.TB, database *sql.DB, query string) (answer string) {
	t.Helper()
	var s sql.NullString
	if err := database.QueryRow(query).Scan(&s); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return s.String
}

// What 0044 makes of the login that every user had, and of those who had none.
func TestAccountsAreCutAnew(t *testing.T) {
	t.Parallel()
	path := dbtest.Filled(t, 43)
	dbtest.Exec(t, path,
		// Bob has only a calendar from an address, and Carol nothing. Dave has taken all colours.
		`INSERT INTO users (id, name, password_hash) VALUES (3, 'bob', 'x'), (4, 'carol', 'x'), (5, 'dave', 'x')`,
		`INSERT INTO dav_accounts (user_id, username, password_enc) VALUES (3, '', x''), (5, 'dave', x'')`,
		`INSERT INTO dav_collections (id, user_id, kind, path, name, color, read_only, subscribed) VALUES (30, 3, 'calendar', 'address:1', 'Holidays', '', 1, 1)`,
		`INSERT INTO accounts (id, user_id, display_name, email, color, imap_host, imap_security, imap_port, smtp_host, username, auth_method) WITH c (n, color) AS (VALUES (1, '#B5473A'), (2, '#3f6e9e'), (3, '#8a5f0e'), (4, '#7a4e86'), (5, '#4e7a4a'), (6, '#2e7470'))
			SELECT 50 + n, 5, '', 'dave' || n || '@x.test', color, 'imap.x.test', 'none', 143, '', 'dave', iif(n = 6, 'xoauth2', 'password') FROM c`,
		`UPDATE accounts SET sieve_host = 'sieve.x.test', sieve_port = 5000, sieve_security = 'tls' WHERE id = 52`,
		`UPDATE accounts SET reply_on = 0, reply_from = '2026-01-01', reply_until = '2026-02-01' WHERE id = 53`)
	collections := dbtest.Rows(t, plain(t, path), `SELECT id, user_id, kind, path, name, color, hidden, sync_token, seen_token, subscribed FROM dav_collections`)
	objects := dbtest.Rows(t, plain(t, path), `SELECT * FROM dav_objects`)
	database, err := Open(t.Context(), path, WithKey(dbtest.Box()))
	if err != nil {
		t.Fatal(err)
	}
	dbtest.CheckAtEnd(t, database)

	for query, want := range map[string]string{
		`SELECT group_concat(a.user_id || ' ' || a.name || ' ' || a.color || ' ' || d.address || l.username || (l.secret_enc IS NOT NULL) || l.hosts, ', ') FROM accounts AS a JOIN dav_settings AS d ON d.account_id = a.id JOIN logins AS l ON l.id = d.login_id WHERE d.builtin`: "1 Scrinium #b5473a me1[], 2 Scrinium #b5473a me1[], 5 Scrinium #b5473a dave0[]",
		`SELECT COUNT(*) FROM mail_settings JOIN dav_settings USING (account_id)`:                                                                                 "0",
		`SELECT MIN(id) > (SELECT MAX(account_id) FROM mail_settings) FROM accounts JOIN dav_settings ON account_id = accounts.id`:                                "1",
		`SELECT group_concat(id) FROM dav_collections WHERE account_id IS NULL`:                                                                                   "12,22,30",
		`SELECT COUNT(*) FROM dav_collections AS c JOIN dav_settings AS d USING (account_id) JOIN accounts AS a ON a.id = account_id WHERE a.user_id = c.user_id`: "4",
		`SELECT hosts FROM logins WHERE id = 1`:                                                           `["starttls://imap.example.test:4190","tls://imap.example.test:993","tls://smtp.example.test:465"]`,
		`SELECT hosts FROM logins WHERE id = 5`:                                                           `["starttls://smtp.gmail.com:587","tls://imap.gmail.com:993"]`,
		`SELECT hosts FROM logins WHERE id = 51`:                                                          `["none://imap.x.test:143","none://imap.x.test:4190"]`,
		`SELECT hosts FROM logins WHERE id = 52`:                                                          `["none://imap.x.test:143","tls://sieve.x.test:5000"]`,
		`SELECT name FROM accounts WHERE id = 51`:                                                         "dave1@x.test",
		`SELECT reply_on || reply_from || reply_until FROM mail_settings WHERE account_id = 53`:           "0",
		`SELECT method || COALESCE(oauth_provider, '') || (secret_enc IS NULL) FROM logins WHERE id = 56`: "password1",
		`SELECT group_concat(id) FROM accounts WHERE user_id = 4`:                                         "",
		`SELECT COUNT(*) FROM senders WHERE account_id = 1 AND main`:                                      "1",
	} {
		if got := ask(t, database, query); got != want {
			t.Errorf("%s = %s, want %s", query, got, want)
		}
	}
	if got := dbtest.Rows(t, database, `SELECT id, user_id, kind, path, name, color, hidden, sync_token, seen_token, subscribed FROM dav_collections`); !reflect.DeepEqual(got, collections) {
		t.Errorf("collections: %v, want %v", got, collections)
	}
	if got := dbtest.Rows(t, database, `SELECT * FROM dav_objects`); !reflect.DeepEqual(got, objects) {
		t.Error("the objects are not as before")
	}
}

// Without the key, nothing changes. With another one, or in a copy, the passwords are gone.
func TestLoginsNeedTheKey(t *testing.T) {
	t.Parallel()
	other, err := secrets.New(bytes.Repeat([]byte{1}, 32))
	if err != nil {
		t.Fatal(err)
	}
	path := dbtest.Filled(t, 43)
	before := contents(t, path)
	for _, options := range [][]Option{nil, {WithKey(nil)}} {
		if _, err := Open(t.Context(), path, options...); !errors.Is(err, ErrKeyNeeded) {
			t.Fatalf("err = %v", err)
		}
		if !reflect.DeepEqual(contents(t, path), before) {
			t.Fatal("something has changed")
		}
	}
	for name, box := range map[string]*secrets.Box{"another key": other, "no key": nil} {
		lost := 0
		copied := t.TempDir() + "/copy.db"
		copyFile(t, path, copied)
		database, err := Open(t.Context(), copied, WithKey(box), Without(&lost))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if left := ask(t, database, `SELECT COUNT(*) || COUNT(secret_enc) FROM logins`); lost != 6 || left != "60" {
			t.Errorf("%s: %d lost, and left are %s", name, lost, left)
		}
		database.Close()
	}
	// Without passwords, nobody needs a key.
	dbtest.Exec(t, path, `UPDATE accounts SET secret_enc = NULL`, `UPDATE dav_accounts SET password_enc = x''`)
	database, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	database.Close()
}

// What the tables for accounts refuse, whatever Go wants.
func TestAccountsRefuse(t *testing.T) {
	t.Parallel()
	database, err := Open(t.Context(), t.TempDir()+"/test.db")
	if err != nil {
		t.Fatal(err)
	}
	dbtest.CheckAtEnd(t, database)
	for _, s := range []string{`INSERT INTO users (id, name, password_hash) VALUES (1, 'a', 'x'), (2, 'b', 'x')`, dbtest.MailAccount(1, 1, "a@x.test"), dbtest.DAVAccount(2, 1), dbtest.MailAccount(3, 2, "b@x.test")} {
		if _, err := database.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	const collection = `INSERT INTO dav_collections (user_id, account_id, subscribed, kind, path, name, color, read_only) VALUES `
	for _, wrong := range []string{
		collection + `(2, 2, 0, 'calendar', '/', '', '', 0)`,         // in the account of someone else
		collection + `(1, NULL, 0, 'calendar', '/', '', '', 0)`,      // from nowhere
		collection + `(1, 2, 1, 'calendar', '/', '', '', 0)`,         // from an address and a server
		`UPDATE mail_settings SET login_id = 3 WHERE account_id = 1`, // the login of another account
		`UPDATE logins SET account_id = 3 WHERE id = 1`,
		`DELETE FROM logins WHERE id = 1`,
		`UPDATE logins SET method = 'xoauth2' WHERE id = 1`,
		`UPDATE logins SET oauth_provider = 'google' WHERE id = 1`,
		`UPDATE logins SET hosts = 'x' WHERE id = 1`,
		`UPDATE dav_settings SET address = 'https://x.test/'`, // the built-in server has none
		`UPDATE dav_settings SET builtin = 0`,
		`UPDATE mail_settings SET reply_from = 'x' WHERE account_id = 1`,
		`UPDATE accounts SET name = '' WHERE id = 1`,
		`INSERT INTO shares (owner_id, grantee_id, kind, account_id, permission, created_at) VALUES (1, 2, 'account', 2, 'read', '')`, // it has no mail
	} {
		if _, err := database.Exec(wrong); err == nil {
			t.Errorf("accepted: %s", wrong)
		}
	}
	// Changing something in a collection takes three to agree.
	if _, err := database.Exec(collection + `(1, 2, 0, 'calendar', '/', '', '', 0); ` + collection + `(1, NULL, 1, 'calendar', 'address:1', '', '', 1)`); err != nil {
		t.Fatal(err)
	}
	for _, change := range []string{``, `dav_collections SET read_only =`, `dav_collections SET user_read_only =`, `accounts SET read_only =`, `accounts SET enabled = NOT`} {
		want := "10"
		if change != "" {
			want = "00"
			if _, err := database.Exec(`UPDATE ` + change + ` 1`); err != nil {
				t.Fatal(err)
			}
		}
		if got := ask(t, database, `SELECT group_concat(writable, '') FROM collections`); got != want {
			t.Errorf("%s: writable = %s", change, got)
		}
		if change != "" {
			if _, err := database.Exec(`UPDATE ` + change + ` 0` + map[bool]string{true: ` WHERE NOT subscribed`}[strings.Contains(change, "SET read_only") && strings.HasPrefix(change, "dav")]); err != nil {
				t.Fatal(err)
			}
		}
	}
	// Everything goes with an account, and nothing of another one.
	if _, err := database.Exec(`DELETE FROM accounts WHERE id IN (1, 2)`); err != nil {
		t.Fatal(err)
	}
	if got := ask(t, database, `SELECT (SELECT COUNT(*) FROM logins) || (SELECT COUNT(*) FROM mail_settings) || (SELECT COUNT(*) FROM dav_settings) || (SELECT COUNT(*) FROM senders) || (SELECT COUNT(*) FROM dav_collections)`); got != "11011" {
		t.Errorf("left: %s", got)
	}
}
