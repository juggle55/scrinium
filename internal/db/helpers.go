package db

import (
	"context"
	"database/sql"
	"time"
)

// Transaction runs change in a transaction. If change fails, nothing of it is
// stored. There is only one connection, so change must use tx for everything:
// waiting for another one would never end.
func Transaction(ctx context.Context, db *sql.DB, change func(tx *sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	if err := change(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// Changed takes the result of a statement and tells whether it changed a row.
func Changed(res sql.Result, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// Timestamp formats a time like strftime in the schema, so that the order of
// the texts is the order of the times.
func Timestamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }
