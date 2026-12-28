package db

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"path/filepath"
	"time"

	"modernc.org/sqlite"
)

// IsFull reports whether something could not be stored because the disk is full. The
// database is as it was before then.
func IsFull(err error) bool {
	var failed *sqlite.Error
	return errors.As(err, &failed) && failed.Code()&0xff == 13 // SQLITE_FULL
}

// worthShrinking is how many bytes have to be unused. SQLite fills them again, so a little is no loss.
const worthShrinking = 50 << 20

// Shrink gives the space back that is left when much was deleted, such as an account. This
// builds the database anew, and everyone else has to wait meanwhile, so it is for when Scrinium
// starts. It does nothing unless more than half of the file is empty, and is never a reason not to start.
func Shrink(ctx context.Context, db *sql.DB, path string) {
	started := time.Now()
	var used, unused int64
	// No queries for sqlc, which does not know pragmas.
	err := db.QueryRowContext(ctx, `SELECT (page_count - freelist_count) * page_size, freelist_count * page_size
		FROM pragma_page_count, pragma_freelist_count, pragma_page_size`).Scan(&used, &unused)
	if err == nil && (unused < worthShrinking || unused < used) {
		return
	}
	if err == nil {
		var free int64
		// The new one is written to a temporary file, and from there to the -wal file.
		if free, err = FreeSpace(filepath.Dir(path)); err == nil && free < 3*used {
			slog.Info("half of the database is empty, but there is not enough free space for making it smaller", "unused", unused)
			return
		}
	}
	if err == nil {
		_, err = db.ExecContext(ctx, `VACUUM`)
	}
	if err != nil {
		slog.Warn("cannot make the database smaller", "err", err)
		return
	}
	slog.Info("made the database smaller", "from", used+unused, "to", used, "took", time.Since(started).Round(time.Millisecond))
}
