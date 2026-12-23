package db

import (
	"context"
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
		"journal_mode": "wal",
		"foreign_keys": "1",
		"busy_timeout": "5000",
		"synchronous":  "1", // NORMAL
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
