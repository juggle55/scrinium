package storetest

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/juggle55/scrinium/internal/davstore"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/db/dbtest"
)

// Filled returns a store without a server that has n objects of user 1, for
// measuring.
func Filled(tb testing.TB, kind *davstore.Kind, n int, data func(i int) string) *davstore.Store {
	tb.Helper()
	ctx := context.Background()
	database, err := db.Open(ctx, filepath.Join(tb.TempDir(), "test.db"))
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { database.Close() })
	err = db.Transaction(ctx, database, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO users (id, name, password_hash) VALUES (1, 'a', 'x');
			` + dbtest.DAVAccount(1, 1) + `
			INSERT INTO dav_collections (id, user_id, account_id, kind, path, name, color, read_only) VALUES (1, 1, 1, '` + kind.Name + `', '/a/', 'A', '', 0)`); err != nil {
			return err
		}
		for i := range n {
			text := data(i)
			uid, index, err := kind.Read(text)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO dav_objects (id, collection_id, path, etag, uid, data) VALUES (?, 1, ?, 'e', ?, ?)`, i+1, fmt.Sprint("/a/", i), uid, text); err != nil {
				return err
			}
			if err := index(ctx, tx, 1, int64(i+1)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		tb.Fatal(err)
	}
	return davstore.NewStore(database, nil, kind)
}
