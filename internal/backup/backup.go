// Package backup copies the database while Scrinium uses it, checks such copies, and
// puts one back.
package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/juggle55/scrinium/internal/backup/queries"
	"github.com/juggle55/scrinium/internal/db"
)

var (
	ErrNoDatabase = errors.New("there is no database")
	ErrNoRoom     = errors.New("not enough free space")
	ErrExists     = errors.New("this file exists already")
	// ErrDamaged means that a file is no database, or not a whole one.
	ErrDamaged = errors.New("the file is damaged or not a backup of Scrinium")
	ErrNewer   = errors.New("the backup is from a newer version of Scrinium")
)

// Info is what there is to know about a backup.
type Info struct {
	// MadeAt is zero for a database that was copied in another way.
	MadeAt  time.Time
	Version int // of the schema
	Users   int
	Size    int64
}

// partial is the ending of files that are not complete.
const partial = ".partial"

// Make copies the database at path into a new file, which only its owner can read. The
// file gets its name when it is complete and was checked.
func Make(ctx context.Context, path, target string, now time.Time) (info Info, err error) {
	if _, err := os.Lstat(target); err == nil {
		return info, fmt.Errorf("%s: %w", target, ErrExists)
	}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return info, ErrNoDatabase
	}
	source, err := db.OpenFile(path, "ro")
	if err != nil {
		return info, err
	}
	defer source.Close()
	if err := room(ctx, source, filepath.Dir(target)); err != nil {
		return info, err
	}

	// SQLite writes into an empty file, and that has the right permissions already.
	unfinished := target + partial
	if err := os.Remove(unfinished); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return info, err
	}
	f, err := os.OpenFile(unfinished, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err != nil {
		return info, err
	}
	defer func() {
		f.Close()
		if err != nil {
			os.Remove(unfinished)
		}
	}()
	// sqlc does not know this statement.
	if _, err := source.ExecContext(ctx, `VACUUM INTO ?`, unfinished); err != nil {
		return info, fmt.Errorf("copy the database: %w", err)
	}
	if info, err = finish(ctx, unfinished, now); err != nil {
		return info, err
	}
	if err := f.Sync(); err != nil { // SQLite does not wait for the disk here
		return info, err
	}
	if err := os.Rename(unfinished, target); err != nil {
		return info, err
	}
	return info, syncDir(filepath.Dir(target))
}

// room finds out whether there is space for a copy of the database.
func room(ctx context.Context, source *sql.DB, dir string) error {
	var size int64
	// No query for sqlc: these are functions with tables of SQLite itself.
	if err := source.QueryRowContext(ctx, `SELECT page_count * page_size FROM pragma_page_count, pragma_page_size`).Scan(&size); err != nil {
		return fmt.Errorf("read the database: %w", err)
	}
	return roomFor(size, dir)
}

func roomFor(size int64, dir string) error {
	free, err := db.FreeSpace(dir)
	if err != nil {
		return err
	}
	if size > free {
		return fmt.Errorf("%s: %w, %d MB are needed", dir, ErrNoRoom, size>>20+1)
	}
	return nil
}

// finish writes into a copy when it was made, and checks it.
func finish(ctx context.Context, path string, now time.Time) (Info, error) {
	database, err := db.OpenFile(path, "rw")
	if err != nil {
		return Info{}, err
	}
	defer database.Close()
	if err := queries.New(database).SetMadeAt(ctx, now.UTC().Format(time.RFC3339)); err != nil {
		return Info{}, fmt.Errorf("write to the copy: %w", err)
	}
	return check(ctx, database, path)
}

// check reads all of a database and says what it is.
func check(ctx context.Context, database *sql.DB, path string) (info Info, err error) {
	damaged := func(cause any) (Info, error) {
		if ctx.Err() != nil {
			return Info{}, ctx.Err()
		}
		return Info{}, fmt.Errorf("%w (%v)", ErrDamaged, cause)
	}
	// No query for sqlc, which does not know pragmas.
	var result string
	if err := database.QueryRowContext(ctx, `PRAGMA integrity_check(1)`).Scan(&result); err != nil {
		return damaged(err)
	} else if result != "ok" {
		return damaged(result)
	}
	if info.Version, err = db.SchemaVersion(ctx, database); err != nil {
		return damaged(err)
	}
	if info.Version > db.LatestVersion() {
		return info, ErrNewer
	}
	q := queries.New(database)
	users, err := q.CountUsers(ctx)
	if err != nil {
		return damaged(err)
	}
	info.Users = int(users)
	if at, err := q.MadeAt(ctx); err == nil {
		info.MadeAt, _ = time.Parse(time.RFC3339, at) // else it stays zero
	} else if !errors.Is(err, sql.ErrNoRows) {
		return damaged(err)
	}
	file, err := os.Stat(path)
	if err != nil {
		return info, err
	}
	info.Size = file.Size()
	return info, nil
}

// syncDir makes sure that new names in a directory survive a power cut. Not every
// file system can do that.
func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	d.Sync() //nolint:errcheck // see above
	return nil
}
