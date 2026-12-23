package db

import (
	"context"
	"path/filepath"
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

	for i, email := range []string{"a@example.test", "b@example.test"} {
		id := i + 1
		mustExec(`INSERT INTO accounts (id, display_name, email, imap_host, smtp_host, username)
		          VALUES (?, ?, ?, 'imap.example.test', 'smtp.example.test', ?)`, id, email, email, email)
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
