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
