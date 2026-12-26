// Package db opens the SQLite database and applies schema migrations.
package db

import (
	"context"
	"database/sql"
	"embed"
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
func Open(ctx context.Context, path string) (*sql.DB, error) {
	lock, err := share(path) // first, or a restore could just be exchanging the file
	if err != nil {
		return nil, err
	}
	if err := protect(path); err != nil {
		lock.Close()
		return nil, err
	}
	db := sql.OpenDB(&connector{&sqlite.Driver{}, dsn(path), lock})

	// SQLite allows one writer at a time, so a single connection for everything
	// avoids SQLITE_BUSY. That is fast enough while transactions stay short, see
	// docs/architecture.md.
	db.SetMaxOpenConns(1)
	db.SetConnMaxIdleTime(0)

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		db.Close()
		return nil, err
	}

	if err := migrate(ctx, db); err != nil {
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

// migrate applies every migrations/NNNN_name.sql file that has not run yet,
// in order, each inside its own transaction. Migrations are append-only:
// never edit one that has been released, add a new file instead.
func migrate(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    INTEGER PRIMARY KEY,
			name       TEXT NOT NULL,
			applied_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
		)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	applied := map[int]bool{}
	rows, err := db.QueryContext(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return err
		}
		applied[v] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	files, err := fs.Glob(migrationFS, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(files)

	for _, file := range files {
		base := path.Base(file)
		num, rest, ok := strings.Cut(base, "_")
		version, convErr := strconv.Atoi(num)
		if !ok || convErr != nil {
			return fmt.Errorf("migration %q: name must look like 0001_description.sql", base)
		}
		if applied[version] {
			continue
		}

		body, err := migrationFS.ReadFile(file)
		if err != nil {
			return err
		}
		if err := applyMigration(ctx, db, version, strings.TrimSuffix(rest, ".sql"), string(body)); err != nil {
			return fmt.Errorf("migration %s: %w", base, err)
		}
	}
	return nil
}

func applyMigration(ctx context.Context, db *sql.DB, version int, name, body string) error {
	return Transaction(ctx, db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, body); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, name) VALUES (?, ?)`, version, name)
		return err
	})
}
