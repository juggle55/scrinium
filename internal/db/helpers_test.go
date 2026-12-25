package db

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func TestTransaction(t *testing.T) {
	ctx := context.Background()
	database, err := Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	users := func() (n int) {
		if err := database.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	failure := errors.New("no")
	for _, want := range []error{failure, nil} {
		err := Transaction(ctx, database, func(tx *sql.Tx) error {
			if changed, err := Changed(tx.Exec(`INSERT INTO users (name, password_hash) VALUES ('alice', 'x')`)); err != nil || !changed {
				t.Errorf("insert: %v, %v", changed, err)
			}
			return want
		})
		if err != want {
			t.Errorf("err = %v, want %v", err, want)
		}
		if n := users(); (n == 1) != (want == nil) {
			t.Errorf("%d users after %v", n, want)
		}
	}
	if changed, err := Changed(database.Exec(`DELETE FROM users WHERE name = 'bob'`)); err != nil || changed {
		t.Errorf("delete: %v, %v", changed, err)
	}
	if _, err := Changed(database.Exec(`nonsense`)); err == nil {
		t.Error("the error was lost")
	}
}

func TestTimestampIsLikeTheSchema(t *testing.T) {
	database, err := Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	at := time.Date(2026, 1, 2, 4, 4, 5, 70e6, time.FixedZone("", 3600))
	var want string
	if err := database.QueryRow(`SELECT strftime('%Y-%m-%dT%H:%M:%fZ', ?)`, at.UTC().Format(time.RFC3339Nano)).Scan(&want); err != nil {
		t.Fatal(err)
	}
	if got := Timestamp(at); got != want {
		t.Errorf("%s, want %s", got, want)
	}
}

func TestPrepared(t *testing.T) {
	database, err := Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	const add, find = `INSERT INTO users (name, password_hash) VALUES (?, 'x')`, `SELECT id FROM users WHERE name = ?`
	if err := Transaction(t.Context(), database, func(tx *sql.Tx) error {
		p := Prepare(tx)
		for i, name := range []string{"alice", "bob", "carol"} {
			if changed, err := Changed(p.ExecContext(t.Context(), add, name)); err != nil || !changed {
				t.Errorf("%s: %v, %v", name, changed, err)
			}
			var id int
			if err := p.QueryRowContext(t.Context(), find, name).Scan(&id); err != nil || id != i+1 {
				t.Errorf("%s: %d, %v", name, id, err)
			}
			if err := p.QueryRowContext(t.Context(), find, "nobody").Scan(&id); err != sql.ErrNoRows {
				t.Errorf("nobody: %v", err)
			}
		}
		if len(p.statements) != 2 {
			t.Errorf("%d statements", len(p.statements))
		}
		if _, err := p.ExecContext(t.Context(), add, "alice"); err == nil {
			t.Error("alice is there twice")
		}
		if _, err := p.ExecContext(t.Context(), `nonsense`); err == nil {
			t.Error("the error of a statement was lost")
		}
		if err := p.QueryRowContext(t.Context(), `nonsense`).Scan(); err == nil || err == sql.ErrNoRows {
			t.Errorf("the error of a query was lost: %v", err)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := database.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n); err != nil || n != 3 {
		t.Errorf("%d users, %v", n, err)
	}
}
