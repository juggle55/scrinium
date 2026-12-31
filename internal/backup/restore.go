package backup

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/juggle55/scrinium/internal/backup/queries"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/secrets"
)

// idGap is how far the ids of a restored database are ahead of the highest known one.
// Open pages remember ids, which must not belong to something else afterwards.
const idGap = 1_000_000

// Copy is a backup that can be opened and changed. The file it comes from stays as it
// is.
type Copy struct {
	Info
	// DB is up to date with the migrations.
	DB  *sql.DB
	dir string
	box *secrets.Box
	// lost is how many passwords could not be moved to where this version has them.
	lost int
}

func (c *Copy) path() string { return filepath.Join(c.dir, "scrinium.db") }

// Close deletes the copy, unless it has become the database.
func (c *Copy) Close() error { return errors.Join(c.DB.Close(), os.RemoveAll(c.dir)) }

// OpenFile copies a backup into a directory of its own below dir, checks it, and brings
// it up to date. A plain copy of the database works, too, with the -wal file next to it.
// box is the secret key of today, or nil.
func OpenFile(ctx context.Context, name, dir string, box *secrets.Box) (*Copy, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a file", name)
	}
	if err := roomFor(info.Size(), dir); err != nil {
		return nil, err
	}
	wal, err := os.Open(name + "-wal")
	if errors.Is(err, fs.ErrNotExist) {
		return Open(ctx, f, nil, dir, box)
	} else if err != nil {
		return nil, err
	}
	defer wal.Close()
	return Open(ctx, f, wal, dir, box)
}

// Open is like OpenFile for data from anywhere. wal can be nil.
func Open(ctx context.Context, data, wal io.Reader, dir string, box *secrets.Box) (c *Copy, err error) {
	own, err := os.MkdirTemp(dir, "restore-") // only for its owner
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			os.RemoveAll(own)
		}
	}()
	c = &Copy{dir: own, box: box}
	if err := write(c.path(), data); err != nil {
		return nil, err
	}
	if wal != nil {
		if err := write(c.path()+"-wal", wal); err != nil {
			return nil, err
		}
	}
	if c.Info, err = inspect(ctx, c.path()); err != nil {
		return nil, err
	}
	if c.DB, err = db.Open(ctx, c.path(), db.WithKey(box), db.Without(&c.lost)); err != nil {
		return nil, fmt.Errorf("bring the backup up to date: %w", err)
	}
	return c, nil
}

func write(path string, data io.Reader) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, data)
	return errors.Join(err, f.Close())
}

func inspect(ctx context.Context, path string) (Info, error) {
	database, err := db.OpenFile(path, "rw")
	if err != nil {
		return Info{}, err
	}
	defer database.Close()
	return check(ctx, database, path)
}

// Key says whether the passwords in a backup can be read.
type Key struct {
	Sealed int // how many there are, or were before the copy was brought up to date
	Fit    int // how many were sealed with the key of today
}

// Key compares the passwords with the secret key.
func (c *Copy) Key(ctx context.Context) (k Key, err error) {
	list, err := queries.New(c.DB).Sealed(ctx)
	k.Sealed = c.lost
	for _, sealed := range list {
		k.Sealed++
		if c.box.Matches(sealed) {
			k.Fit++
		}
	}
	return k, err
}

// Since is what is different in the database of today, and would be undone.
type Since struct {
	// Compared is false if there is no database, or it does not come from the same one.
	Compared bool
	// Locked are users who were locked or deleted. They come back locked.
	Locked []string
	// Unlocked is one of them who comes back as before, because nobody else could
	// manage the users.
	Unlocked string
	// Admins were administrators, and are again.
	Admins []string
	// Shares have ended or were limited to reading, and are as before again.
	Shares []Share

	lock []int64
}

// Share is one that comes back.
type Share struct {
	Owner, Grantee, Kind string
	Write                bool
}

// Compare looks for what was taken from users since the backup. path is the database
// of today, which is not changed.
func (c *Copy) Compare(ctx context.Context, path string) (since Since, err error) {
	then := queries.New(c.DB)
	users, err := then.Users(ctx)
	if err != nil {
		return since, err
	}
	if _, err := os.Stat(path); err != nil {
		return since, nil
	}
	database, err := db.OpenFile(path, "ro")
	if err != nil {
		return since, err
	}
	defer database.Close()
	now := queries.New(database)
	// Perhaps it is damaged, which is why there is a restore, or too old to be asked.
	usersNow, err := now.Users(ctx)
	if err != nil {
		return since, ctx.Err()
	}
	sharesNow, err := now.Shares(ctx)
	if err != nil {
		return since, ctx.Err()
	}

	// After a new beginning, the same ids are other people.
	same := map[int64]queries.UsersRow{}
	for _, u := range usersNow {
		if slices.ContainsFunc(users, func(old queries.UsersRow) bool { return old.ID == u.ID && old.CreatedAt == u.CreatedAt }) {
			same[u.ID] = u
		}
	}
	if len(same) == 0 {
		return since, nil
	}
	since.Compared = true
	manager := false
	for _, old := range users {
		u, found := same[old.ID]
		switch {
		case old.Locked:
		case !found || u.Locked:
			since.lock = append(since.lock, old.ID)
			since.Locked = append(since.Locked, old.Name)
			continue
		case old.Admin && !u.Admin:
			since.Admins = append(since.Admins, old.Name)
		}
		manager = manager || old.CanManage
	}
	if !manager {
		for _, old := range users {
			if i := slices.Index(since.lock, old.ID); i >= 0 && old.CanManage {
				since.Unlocked = old.Name
				since.lock, since.Locked = slices.Delete(since.lock, i, i+1), slices.Delete(since.Locked, i, i+1)
				break
			}
		}
	}

	sharesThen, err := then.Shares(ctx)
	if err != nil {
		return since, err
	}
	for _, old := range sharesThen {
		if !slices.ContainsFunc(sharesNow, func(s queries.SharesRow) bool {
			return s.ID == old.ID && (s.Permission == old.Permission || s.Permission == "write")
		}) {
			since.Shares = append(since.Shares, Share{old.Owner, old.Grantee, old.Kind, old.Permission == "write"})
		}
	}
	return since, nil
}

// Restored is what Restore has done.
type Restored struct {
	// Held is how many messages in the outbox wait for a decision of their users.
	Held int
	// Kept is where the database is that was there before, or empty.
	Kept string
}

// Restore makes the copy the database at path, which the caller has reserved. What must
// not come back is taken out before. The copy is closed afterwards, in any case.
func (c *Copy) Restore(ctx context.Context, path string, since Since, now time.Time) (done Restored, err error) {
	defer c.Close()
	if done.Held, err = c.prepare(ctx, path, since); err != nil {
		return done, err
	}
	var mode string
	// No query for sqlc, which does not know pragmas. Afterwards, everything is in one file.
	if err := c.DB.QueryRowContext(ctx, `PRAGMA journal_mode = DELETE`).Scan(&mode); err != nil {
		return done, err
	}
	if err := c.DB.Close(); err != nil {
		return done, err
	}
	f, err := os.OpenFile(c.path(), os.O_RDWR, 0)
	if err != nil {
		return done, err
	}
	if err := errors.Join(f.Sync(), f.Close()); err != nil {
		return done, err
	}

	// From here on, nothing may stop it halfway.
	done.Kept, err = setAside(path, now)
	if err != nil {
		return done, err
	}
	if err := os.Rename(c.path(), path); err != nil {
		if done.Kept != "" {
			err = fmt.Errorf("%w; the database that was there is now %s", err, done.Kept)
		}
		return done, err
	}
	return done, syncDir(filepath.Dir(path))
}

// prepare takes out of the copy what belongs to the time of the backup.
func (c *Copy) prepare(ctx context.Context, path string, since Since) (held int, err error) {
	sequences, lastUser := highest(ctx, path)
	reason, _ := json.Marshal(phrase.FromBackup.Say()) // strings and maps of them
	err = db.Transaction(ctx, c.DB, func(tx *sql.Tx) error {
		q := queries.New(tx)
		n, err := q.HoldBack(ctx, string(reason))
		if err != nil {
			return err
		}
		held = int(n)
		for _, end := range []func(context.Context) error{q.EndDevices, q.EndSessions, q.EndInvitations, q.EndRecoveryCodes, q.ForgetMadeAt} {
			if err := end(ctx); err != nil {
				return err
			}
		}
		for _, id := range since.lock {
			if err := q.LockUser(ctx, id); err != nil {
				return err
			}
		}
		if lastUser > 0 {
			if err := q.SetLastUserID(ctx, fmt.Sprint(lastUser)); err != nil {
				return err
			}
		}
		return skipIDs(ctx, tx, sequences)
	})
	return held, err
}

// highest returns the highest ids that were given in the database at path. Without one
// that can be read there are none, and the gap has to be enough.
func highest(ctx context.Context, path string) (sequences map[string]int64, user int64) {
	if _, err := os.Stat(path); err != nil {
		return nil, 0
	}
	database, err := db.OpenFile(path, "ro")
	if err != nil {
		return nil, 0
	}
	defer database.Close()
	q := queries.New(database)
	user, _ = q.LastUserID(ctx) // 0 if none was deleted
	users, _ := q.Users(ctx)
	for _, u := range users {
		user = max(user, u.ID)
	}
	sequences, _ = readSequences(ctx, database)
	return sequences, user
}

// The queries for sqlite_sequence are not in a .sql file: it is a table of SQLite
// itself, which sqlc does not know.

func readSequences(ctx context.Context, from interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}) (map[string]int64, error) {
	rows, err := from.QueryContext(ctx, `SELECT name, seq FROM sqlite_sequence`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var name string
		var seq int64
		if err := rows.Scan(&name, &seq); err != nil {
			return nil, err
		}
		out[name] = seq
	}
	return out, rows.Err()
}

// skipIDs sets the next ids of all tables that never use one again.
func skipIDs(ctx context.Context, tx *sql.Tx, others map[string]int64) error {
	own, err := readSequences(ctx, tx)
	if err != nil {
		return err
	}
	for name, seq := range others {
		own[name] = max(own[name], seq)
	}
	for name, seq := range own {
		if _, err := tx.ExecContext(ctx, `DELETE FROM sqlite_sequence WHERE name = ?`, name); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO sqlite_sequence (name, seq) VALUES (?, ?)`, name, seq+idGap); err != nil {
			return err
		}
	}
	return nil
}

// setAside gives the database at path another name, and returns that. The files next to
// it come first: a new database must never find an old -wal file.
func setAside(path string, now time.Time) (kept string, err error) {
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		// Without the database, these say nothing. But they are not ours to delete.
		return "", moveNext(path, unusedName(path, now))
	} else if err != nil {
		return "", err
	}
	kept = unusedName(path, now)
	if err := moveNext(path, kept); err != nil {
		return "", err
	}
	return kept, os.Rename(path, kept)
}

func moveNext(path, to string) error {
	for _, next := range []string{"-wal", "-shm"} {
		if err := os.Rename(path+next, to+next); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

func unusedName(path string, now time.Time) string {
	base := path[:len(path)-len(filepath.Ext(path))] + "-before-" + now.Format("2006-01-02-150405")
	for i := 1; ; i++ {
		name := base + ".db"
		if i > 1 {
			name = fmt.Sprintf("%s-%d.db", base, i)
		}
		if _, err := os.Lstat(name); errors.Is(err, fs.ErrNotExist) {
			return name
		}
	}
}
