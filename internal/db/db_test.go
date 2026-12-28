package db

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenMigratesAndIsIdempotent(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")

	for i := 0; i < 2; i++ { // second open must not re-run migrations
		database, err := Open(ctx, path)
		if err != nil {
			t.Fatalf("open #%d: %v", i+1, err)
		}
		v, err := SchemaVersion(ctx, database)
		if err != nil {
			t.Fatal(err)
		}
		if v < 1 {
			t.Fatalf("schema version = %d, want >= 1", v)
		}
		database.Close()
	}
}

func TestUnifiedInboxMergesAccounts(t *testing.T) {
	ctx := context.Background()
	database, err := Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := database.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}

	mustExec(`INSERT INTO users (id, name, password_hash) VALUES (1, 'me', 'x')`)
	for i, email := range []string{"a@example.test", "b@example.test"} {
		id := i + 1
		mustExec(`INSERT INTO accounts (id, user_id, display_name, email, imap_host, smtp_host, username)
		          VALUES (?, 1, ?, ?, 'imap.example.test', 'smtp.example.test', ?)`, id, email, email, email)
		mustExec(`INSERT INTO mailboxes (id, account_id, name, role) VALUES (?, ?, 'INBOX', 'inbox')`, id*10, id)
		mustExec(`INSERT INTO mailboxes (id, account_id, name, role) VALUES (?, ?, 'Sent', 'sent')`, id*10+1, id)
		mustExec(`INSERT INTO messages (mailbox_id, uid, subject, received_at) VALUES (?, 1, 'hello', '2026-12-21T08:00:00Z')`, id*10)
		mustExec(`INSERT INTO messages (mailbox_id, uid, subject, received_at) VALUES (?, 1, 'sent', '2026-12-21T09:00:00Z')`, id*10+1)
	}

	var n int
	if err := database.QueryRowContext(ctx, `SELECT COUNT(*) FROM unified_inbox`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("unified_inbox has %d rows, want 2 (one inbox message per account)", n)
	}

	// Deleting an account must cascade to its folders and messages.
	mustExec(`DELETE FROM accounts WHERE id = 1`)
	if err := database.QueryRowContext(ctx, `SELECT COUNT(*) FROM messages`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("messages = %d after deleting account 1, want 2", n)
	}
}

// The DSN options in driver.go are only strings to the driver, so check that
// SQLite really applied them.
func TestConnectionSettings(t *testing.T) {
	ctx := context.Background()
	database, err := Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	for pragma, want := range map[string]string{
		"journal_mode":       "wal",
		"foreign_keys":       "1",
		"busy_timeout":       "5000",
		"synchronous":        "1", // NORMAL
		"recursive_triggers": "1",
		"journal_size_limit": "16777216",
	} {
		var got string
		if err := database.QueryRowContext(ctx, "PRAGMA "+pragma).Scan(&got); err != nil {
			t.Fatalf("PRAGMA %s: %v", pragma, err)
		}
		if got != want {
			t.Errorf("PRAGMA %s = %q, want %q", pragma, got, want)
		}
	}
}

// With _txlock=immediate, BEGIN alone takes the write lock, so a second
// connection cannot write even though the transaction has not written yet.
func TestTransactionsTakeWriteLockAtBegin(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "test.db")

	first, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if _, err := second.ExecContext(ctx, `PRAGMA busy_timeout = 0`); err != nil {
		t.Fatal(err)
	}

	const write = `INSERT INTO settings (key, value) VALUES ('k', 'v')`

	tx, err := first.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback() //nolint:errcheck // released below
	if _, err := second.ExecContext(ctx, write); err == nil {
		t.Fatal("second connection could write while a transaction was open")
	} else if !strings.Contains(err.Error(), "locked") {
		t.Fatalf("write failed with %v, want a locked error", err)
	}

	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if _, err := second.ExecContext(ctx, write); err != nil {
		t.Fatalf("write after rollback: %v", err)
	}
}

// oldDatabase returns the path of a database with only the first migrations,
// and with what fill puts into it.
func oldDatabase(t *testing.T, migrations int, fill func(exec func(query string))) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	old, err := sql.Open(driverName, dsn(path))
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	exec := func(q string) {
		t.Helper()
		if _, err := old.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at TEXT NOT NULL DEFAULT '')`)
	files, _ := fs.Glob(migrationFS, "migrations/*.sql")
	for i, f := range files[:migrations] {
		b, _ := migrationFS.ReadFile(f)
		exec(string(b))
		exec(fmt.Sprintf(`INSERT INTO schema_migrations (version, name) VALUES (%d, 'x')`, i+1))
	}
	fill(exec)
	return path
}

// Accounts and mail from before 0005 get useful values.
func TestUpgradeToCompose(t *testing.T) {
	ctx := context.Background()
	path := oldDatabase(t, 4, func(exec func(string)) {
		exec(`INSERT INTO users (id, name, password_hash) VALUES (1, 'me', 'x')`)
		exec(`INSERT INTO accounts (id, user_id, display_name, email, imap_host, smtp_host, username) VALUES
		(1, 1, 'a', 'a', 'x', 'smtp.gmail.com', 'a'), (2, 1, 'b', 'b', 'x', 'smtp.example.test', 'b')`)
		exec(`INSERT INTO mailboxes (id, account_id, name, role) VALUES (1, 2, 'INBOX', 'inbox'), (2, 2, 'Sent', 'sent'), (3, 2, 'Junk', 'junk'), (4, 2, 'x', NULL)`)
		exec(`INSERT INTO messages (mailbox_id, uid, from_name, from_addr, to_json, cc_json, received_at) VALUES
		(1, 1, 'Bob', 'bob@x.test', '[]', NULL, '2026-01-01T00:00:00Z'), (1, 2, NULL, NULL, NULL, NULL, '2026-01-01T00:00:00Z'),
		(2, 1, '', 'b', '[{"name":"","addr":"BOB@x.test"}]', '[{"name":"C","addr":"c@x.test"}]', '2026-01-02T00:00:00Z'),
		(3, 1, '', 'spam@x.test', '[]', '[]', '2026-01-01T00:00:00Z'), (4, 1, '', 'd@x.test', '[]', '[]', '2026-01-01T00:00:00Z')`)
	})
	database, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	var got string
	if err := database.QueryRow(`SELECT (SELECT group_concat(save_sent, ' ') FROM accounts) || ' | ' ||
		(SELECT group_concat(lower(addr) || ' ' || name || ' ' || written || ' ' || substr(last_at, 1, 10), ', ') FROM (SELECT * FROM addresses ORDER BY addr))`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	var again int64
	if err := database.QueryRow(`DELETE FROM messages WHERE id = 5; INSERT INTO messages (mailbox_id, uid, received_at)
		VALUES (1, 9, '') RETURNING id`).Scan(&again); err != nil || again != 6 {
		t.Errorf("the id of a deleted message was used again: %d, %v", again, err)
	}
	var found, indexed int
	if err := database.QueryRow(`SELECT (SELECT count(*) FROM message_search WHERE message_search MATCH '"c@x.test"'),
		(SELECT count(*) FROM message_search)`).Scan(&found, &indexed); err != nil || found != 1 || indexed != 5 {
		t.Errorf("the index has %d messages and finds %d, %v", indexed, found, err)
	}
	if want := "0 1 | bob@x.test Bob 1 2026-01-02, c@x.test C 1 2026-01-02, d@x.test  0 2026-01-01"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestOnlyTheOwnerCanRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	for _, existing := range []bool{false, true} {
		if existing { // as an earlier version left it
			if err := os.Chmod(path, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		database, err := Open(context.Background(), path)
		if err != nil {
			t.Fatal(err)
		}
		files, err := filepath.Glob(path + "*")
		if err != nil || len(files) != 4 { // with -wal, -shm and .lock
			t.Errorf("files = %v, %v", files, err)
		}
		for _, name := range files {
			if info, err := os.Stat(name); err != nil || info.Mode().Perm() != 0o600 {
				t.Errorf("existing %v: %s has mode %v, %v", existing, filepath.Base(name), info.Mode(), err)
			}
		}
		database.Close()
	}
}

// Someone who already has a calendar gets the tables for contacts, and loses
// nothing.
func TestUpgradeToContacts(t *testing.T) {
	ctx := context.Background()
	path := oldDatabase(t, 12, func(exec func(string)) {
		exec(`INSERT INTO users (id, name, password_hash) VALUES (1, 'a', 'x')`)
		exec(`INSERT INTO dav_accounts (user_id, username, password_enc) VALUES (1, 'a', 'x')`)
		exec(`INSERT INTO dav_collections (id, user_id, kind, path, name, color, read_only, hidden, sync_token) VALUES (7, 1, 'calendar', '/c/', 'Work', '', 0, 1, 'token')`)
		exec(`INSERT INTO dav_objects (id, collection_id, path, etag, uid, data, unreadable) VALUES (9, 7, '/c/a', 'e', 'u', 'd', 1)`)
		exec(`INSERT INTO events (object_id, collection_id, first_at) VALUES (9, 7, 1)`)
	})
	database, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	var got string
	if err := database.QueryRow(`SELECT c.name || c.hidden || c.sync_token || o.data || e.first_at || (SELECT COUNT(*) FROM contacts)
		FROM dav_collections c JOIN dav_objects o ON o.collection_id = c.id JOIN events e ON e.object_id = o.id`).Scan(&got); err != nil || got != "Work1tokend10" {
		t.Errorf("%q %v", got, err)
	}
}

// Accounts, drafts and messages on their way from before 0016.
func TestUpgradeToSenders(t *testing.T) {
	path := oldDatabase(t, 15, func(exec func(string)) {
		exec(`INSERT INTO users (id, name, password_hash) VALUES (1, 'me', 'x')`)
		exec(`INSERT INTO accounts (id, user_id, display_name, email, imap_host, smtp_host, username) VALUES
			(3, 1, 'a', 'a@x.test', 'x', 'x', 'a'), (7, 1, 'b', 'b@x.test', 'x', 'x', 'b')`)
		exec(`INSERT INTO drafts (id, user_id, account_id, created_at, updated_at) VALUES (1, 1, 7, '', ''), (2, 1, NULL, '', ''), (3, 1, 3, '', '')`)
		exec(`INSERT INTO outbox (user_id, account_id, draft_id, message_id, sender, recipients, subject, message, next_attempt_at, created_at)
			VALUES (1, 3, 3, 'x', 'a@x.test', '[]', '', 'raw', '', '')`)
	})
	database, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	var got string
	if err := database.QueryRow(`SELECT (SELECT group_concat(account_id || ' ' || address || ' ' || (name IS NULL) || main || is_default, ', ') FROM senders) || ' | ' ||
		(SELECT group_concat(COALESCE((SELECT address FROM senders WHERE id = sender_id), '-'), ' ') FROM (SELECT * FROM drafts ORDER BY id)) || ' | ' ||
		(SELECT sender || ' ' || message FROM outbox)`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if want := "3 a@x.test 111, 7 b@x.test 111 | b@x.test - a@x.test | a@x.test raw"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// The oldest user becomes the administrator. Nobody is locked or logged out.
func TestUpgradeToAdministrators(t *testing.T) {
	path := oldDatabase(t, 25, func(exec func(string)) {
		exec(`INSERT INTO users (id, name, password_hash, created_at) VALUES (1, 'bob', 'b', '2026-12-22'), (2, 'alice', 'a', '2026-12-21'), (3, 'carol', 'c', '2026-12-22')`)
		exec(`INSERT INTO sessions (token_hash, user_id, created_at, last_seen_at, expires_at) VALUES (x'01', 1, '', '', '9999'), (x'02', 2, '', '', '9999')`)
	})
	database, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	var got string
	if err := database.QueryRow(`SELECT (SELECT group_concat(name || ' ' || password_hash || admin || locked, ', ') FROM (SELECT * FROM users ORDER BY id)) ||
		' | ' || (SELECT COUNT(*) FROM sessions) || ' | ' || (SELECT group_concat(id) FROM working_admins)`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if want := "bob b00, alice a10, carol c00 | 2 | 2"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}
