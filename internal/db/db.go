// Package db opens the SQLite database and applies schema migrations.
package db

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// Open opens (or creates) the database at path and brings the schema up to date.
func Open(ctx context.Context, path string, options ...Option) (*sql.DB, error) {
	var key keyring
	for _, set := range options {
		set(&key)
	}
	lock, err := share(path) // first, or a restore could just be exchanging the file
	if err != nil {
		return nil, err
	}
	if err := protect(path); err != nil {
		lock.Close()
		return nil, err
	}
	c := &connector{driver: &sqlite.Driver{}, dsn: dsn(path), lock: lock}
	db := sql.OpenDB(c)
	c.db = db

	// SQLite allows one writer at a time, so a single connection for everything
	// avoids SQLITE_BUSY. That is fast enough while transactions stay short.
	db.SetMaxOpenConns(1)
	db.SetConnMaxIdleTime(0)

	// No limit of our own: SQLite waits only so long for a lock, and a slow disk, or what a crash
	// has left to clean up, is no reason not to start.
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}

	if err := migrate(ctx, db, &key); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// OpenFile opens a database as it is, without migrations and without the lock. mode
// is that of SQLite: ro or rw. It does not create one.
func OpenFile(path, mode string) (*sql.DB, error) {
	db, err := sql.Open(driverName, "file:"+path+"?mode="+mode+"&_pragma=busy_timeout(1000)")
	if err == nil {
		db.SetMaxOpenConns(1)
	}
	return db, err
}

// protect creates the database, which contains mail and drafts, so that only
// its owner can read it, and takes the rights of others away from one that
// exists. SQLite gives the files next to it the same rights.
func protect(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	f.Close()
	for _, name := range []string{path, path + "-wal", path + "-shm"} {
		info, err := os.Stat(name)
		if err != nil || info.Mode().Perm()&0o077 == 0 {
			continue
		}
		if err := os.Chmod(name, info.Mode().Perm()&0o700); err != nil {
			slog.Warn("other users of this computer may be able to read the database", "err", err)
		}
	}
	return nil
}

// The queries here are not in a .sql file for sqlc: the table with the versions is
// what the migrations need to be there before them, so it is in none of them.

// SchemaVersion returns the highest applied migration number.
func SchemaVersion(ctx context.Context, db *sql.DB) (int, error) {
	var v sql.NullInt64
	err := db.QueryRowContext(ctx, `SELECT MAX(version) FROM schema_migrations`).Scan(&v)
	return int(v.Int64), err
}

// LatestVersion is the schema version that this Scrinium makes.
func LatestVersion() int {
	files, _ := fs.Glob(migrationFS, "migrations/*.sql") // the pattern is right
	latest := 0
	for _, file := range files {
		num, _, _ := strings.Cut(path.Base(file), "_")
		version, _ := strconv.Atoi(num)
		latest = max(latest, version)
	}
	return latest
}

// ErrNewer means that a later Scrinium has changed the database. This one does not know
// what is in it now, and could damage it.
var ErrNewer = errors.New("the database is from a newer version of Scrinium")

type migration struct {
	version    int
	name, body string
	step       func(ctx context.Context, tx *sql.Tx, key *keyring) error // or nil, see steps
}

// pending returns the migrations that have not run yet, in order.
func pending(ctx context.Context, db *sql.DB) (list []migration, newest int, err error) {
	applied := map[int]bool{}
	rows, err := db.QueryContext(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			return nil, 0, err
		}
		applied[v], newest = true, max(newest, v)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	files, err := fs.Glob(migrationFS, "migrations/*.sql")
	if err != nil {
		return nil, 0, err
	}
	sort.Strings(files)
	for _, file := range files {
		base := path.Base(file)
		num, rest, ok := strings.Cut(base, "_")
		version, convErr := strconv.Atoi(num)
		if !ok || convErr != nil {
			return nil, 0, fmt.Errorf("migration %q: name must look like 0001_description.sql", base)
		}
		if applied[version] {
			continue
		}
		body, err := migrationFS.ReadFile(file)
		if err != nil {
			return nil, 0, err
		}
		list = append(list, migration{version, strings.TrimSuffix(rest, ".sql"), string(body), steps[version]})
	}
	return list, newest, nil
}

// migrate applies every migrations/NNNN_name.sql file that has not run yet, in order and
// all in one transaction: whatever happens, there is the old state or the new one.
// Migrations are append-only: never edit one that has been released, add a new file instead.
//
// Foreign keys are off meanwhile. Otherwise DROP TABLE would delete everything that refers
// to a table that is only built anew. So nothing cascades in a migration either: it has to
// delete by itself what belongs to a row. All references are checked before the end.
func migrate(ctx context.Context, db *sql.DB, key *keyring) (err error) {
	if _, err := db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    INTEGER PRIMARY KEY,
			name       TEXT NOT NULL,
			applied_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
		)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}
	list, before, err := pending(ctx, db)
	if err != nil {
		return err
	}
	if latest := LatestVersion(); before > latest {
		return fmt.Errorf("%w: its version is %d, and this one knows %d. Start the newer one again, or restore a backup from before the update", ErrNewer, before, latest)
	}
	if len(list) == 0 {
		return nil
	}

	started := time.Now()
	conn, err := db.Conn(ctx) // the setting belongs to a connection, and is ignored in a transaction
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, `PRAGMA foreign_keys = OFF`); err != nil {
		return err
	}
	defer func() {
		_, on := conn.ExecContext(context.WithoutCancel(ctx), `PRAGMA foreign_keys = ON`)
		err = errors.Join(err, on)
	}()
	repaired, err := applyAll(ctx, conn, list, key)
	if err != nil {
		return err
	}
	key.tell()
	for _, r := range repaired {
		slog.Warn("the update of the database has repaired rows", "what", r.what, "rows", r.rows)
	}
	if before > 0 {
		slog.Info("updated the database", "from", before, "to", list[len(list)-1].version, "took", time.Since(started).Round(time.Millisecond))
	}
	return nil
}

func applyAll(ctx context.Context, conn *sql.Conn, list []migration, key *keyring) (repaired []repair, err error) {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	for _, m := range list {
		failed := func(err error) error { return fmt.Errorf("migration %04d_%s: %w", m.version, m.name, err) }
		for _, r := range repairs[m.version] { // before it is too late to count
			if err := tx.QueryRowContext(ctx, r.count).Scan(&r.rows); err != nil {
				return nil, failed(err)
			}
			if r.rows > 0 {
				repaired = append(repaired, r)
			}
		}
		if _, err := tx.ExecContext(ctx, m.body); err != nil {
			return nil, failed(err)
		}
		if m.step != nil {
			if err := m.step(ctx, tx, key); err != nil {
				return nil, failed(err)
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, name) VALUES (?, ?)`, m.version, m.name); err != nil {
			return nil, failed(err)
		}
	}
	if err := checkReferences(ctx, tx); err != nil {
		return nil, err
	}
	return repaired, tx.Commit()
}

// checkReferences fails if a row refers to one that does not exist.
func checkReferences(ctx context.Context, tx *sql.Tx) error {
	var table, parent string
	var rows int
	err := tx.QueryRowContext(ctx, `SELECT "table", parent, COUNT(*) FROM pragma_foreign_key_check GROUP BY 1, 2 ORDER BY 1, 2 LIMIT 1`).Scan(&table, &parent, &rows)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return fmt.Errorf("nothing was changed: %d rows of %s refer to rows of %s that do not exist", rows, table, parent)
}
