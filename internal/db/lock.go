package db

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"modernc.org/sqlite"
)

var (
	// ErrInUse means that Scrinium or one of its commands uses the database.
	ErrInUse = errors.New("the database is in use")
	// ErrReplaced means that a backup is being restored right now.
	ErrReplaced = errors.New("a backup is being restored, try again afterwards")

	errLocked = errors.New("locked by someone else")
)

// lockFile is next to the database and not the database itself: closing any file
// handle of that one would end the locks that SQLite has on it.
func lockFile(path string) (*os.File, error) {
	return os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
}

// share says that the database is in use, for as long as the file is open. The
// lock ends with the process, and also counts between containers.
func share(path string) (*os.File, error) {
	f, err := lockFile(path)
	if err != nil {
		return nil, err
	}
	switch err := flock(f, false); {
	case errors.Is(err, errLocked):
		f.Close()
		return nil, ErrReplaced
	case err != nil: // some network file systems have no locks
		slog.Warn("cannot lock the database, so do not restore a backup while Scrinium runs", "err", err)
	}
	return f, nil
}

// Reserve takes the database for replacing it, and fails with ErrInUse if anyone has
// it open. Nobody can open it until release is called.
func Reserve(ctx context.Context, path string) (release func(), err error) {
	f, err := lockFile(path)
	if err != nil {
		return nil, err
	}
	if err := flock(f, true); errors.Is(err, errLocked) {
		f.Close()
		return nil, ErrInUse
	} else if err != nil {
		f.Close()
		return nil, fmt.Errorf("lock the database: %w", err)
	}
	if err := unused(ctx, path); err != nil {
		f.Close()
		return nil, err
	}
	return func() { f.Close() }, nil
}

// unused also finds programs that do not know the lock, such as earlier versions:
// SQLite leaves the WAL mode only for the last one who has the database open. This
// also puts everything into one file. One that cannot be read is not in use.
func unused(ctx context.Context, path string) error {
	if _, err := os.Stat(path); err != nil {
		return nil
	}
	database, err := OpenFile(path, "rw")
	if err != nil {
		return err
	}
	defer database.Close()
	var mode string
	err = database.QueryRowContext(ctx, `PRAGMA journal_mode = DELETE`).Scan(&mode)
	var failed *sqlite.Error
	if errors.As(err, &failed) && failed.Code()&0xff == 5 { // SQLITE_BUSY
		return ErrInUse
	}
	return ctx.Err()
}

// connector opens connections to a database that is locked until it is closed.
type connector struct {
	driver driver.Driver
	dsn    string
	lock   *os.File
	db     *sql.DB
}

func (c *connector) Connect(context.Context) (driver.Conn, error) { return c.driver.Open(c.dsn) }
func (c *connector) Driver() driver.Driver                        { return c.driver }

// lastWait is less than the time that containers have to stop.
const lastWait = 3 * time.Second

// Close is called by sql.DB at the end of its own Close, which only closes the connections that nobody
// uses. After a context has ended, it rolls back a transaction in the background, and may still open
// another connection in place of the old one. So this waits for them: the database is in use until then.
func (c *connector) Close() error {
	for deadline := time.Now().Add(lastWait); c.db.Stats().OpenConnections > 0; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			slog.Warn("something still uses the database while it closes")
			break
		}
	}
	return c.lock.Close()
}
