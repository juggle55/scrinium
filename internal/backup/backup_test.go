package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/db/dbtest"
)

var now = time.Date(2026, 12, 26, 3, 0, 0, 0, time.UTC)

// bench is a directory with a database in it.
type bench struct {
	*testing.T
	dir, path string
}

func newBench(t *testing.T) bench {
	dir := t.TempDir()
	return bench{t, dir, filepath.Join(dir, "scrinium.db")}
}

// exec runs statements on a database, which is closed afterwards.
func (b bench) exec(statements ...string) {
	b.Helper()
	database, err := db.Open(b.Context(), b.path)
	if err != nil {
		b.Fatal(err)
	}
	defer database.Close()
	for _, s := range statements {
		if _, err := database.Exec(s); err != nil {
			b.Fatalf("%s: %v", s, err)
		}
	}
}

func (b bench) ask(query string) (out string) {
	b.Helper()
	database, err := db.OpenFile(b.path, "ro")
	if err != nil {
		b.Fatal(err)
	}
	defer database.Close()
	if err := database.QueryRow(query).Scan(&out); err != nil {
		b.Fatalf("%s: %v", query, err)
	}
	return out
}

func (b bench) make(name string) string {
	b.Helper()
	target := filepath.Join(b.dir, name)
	if _, err := Make(b.Context(), b.path, target, now); err != nil {
		b.Fatal(err)
	}
	return target
}

func (b bench) open(name string) *Copy {
	b.Helper()
	c, err := OpenFile(b.Context(), name, b.dir, nil)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { c.Close() })
	return c
}

func (b bench) compare(c *Copy) Since {
	b.Helper()
	since, err := c.Compare(b.Context(), b.path)
	if err != nil {
		b.Fatal(err)
	}
	return since
}

func (b bench) restore(name string) Restored {
	b.Helper()
	release, err := db.Reserve(b.Context(), b.path)
	if err != nil {
		b.Fatal(err)
	}
	defer release()
	c := b.open(name)
	done, err := c.Restore(b.Context(), b.path, b.compare(c), now)
	if err != nil {
		b.Fatal(err)
	}
	return done
}

// files are the names in the directory, without those that belong to scrinium.db.
func (b bench) files() (names []string) {
	entries, _ := os.ReadDir(b.dir)
	for _, e := range entries {
		if !slices.Contains([]string{"scrinium.db.lock", "scrinium.db-wal", "scrinium.db-shm"}, e.Name()) {
			names = append(names, e.Name())
		}
	}
	return names
}

const alice = `INSERT INTO users (id, name, password_hash, admin, created_at) VALUES (1, 'alice', 'x', 1, 1767312000000)`
const bob = `INSERT INTO users (id, name, password_hash, created_at) VALUES (2, 'bob', 'x', 1767398400000)`

func TestMakeWhileSomeoneWrites(t *testing.T) {
	b := newBench(t)
	b.exec(alice)
	database, err := db.Open(t.Context(), b.path)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if _, err := database.Exec(`WITH RECURSIVE n (i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 20000)
		INSERT INTO settings (key, value) SELECT 'k' || i, hex(randomblob(500)) FROM n`); err != nil {
		t.Fatal(err)
	}
	var writes atomic.Int64
	ctx, stop := context.WithCancel(t.Context())
	ended := make(chan error, 1)
	go func() {
		for ctx.Err() == nil {
			// Both always change together, so no copy may have only one of them.
			if err := db.Transaction(context.Background(), database, func(tx *sql.Tx) error {
				_, err := tx.Exec(`INSERT INTO settings (key, value) VALUES ('a', 1), ('b', 1) ON CONFLICT (key) DO UPDATE SET value = value + 1`)
				return err
			}); err != nil {
				ended <- err
				return
			}
			writes.Add(1)
		}
		ended <- nil
	}()
	for writes.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	before := writes.Load()
	info, err := Make(t.Context(), b.path, filepath.Join(b.dir, "copy"), now)
	during := writes.Load() - before
	stop()
	if err := errors.Join(err, <-ended); err != nil {
		t.Fatal(err)
	}
	if info.Users != 1 || !info.MadeAt.Equal(now) || info.Version != db.LatestVersion() || info.Size < 20<<20 || during == 0 {
		t.Errorf("%+v, %d writes meanwhile", info, during)
	}
	b.path = filepath.Join(b.dir, "copy")
	if got := b.ask(`SELECT group_concat(value = (SELECT value FROM settings WHERE key = 'a')) FROM settings WHERE key IN ('a', 'b')`); got != "1,1" {
		t.Errorf("half a transaction: %s", got)
	}
	if file, _ := os.Stat(b.path); file.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v", file.Mode())
	}
}

// Migrations run in transactions, so a backup has the state before or after one.
func TestMakeDuringAMigration(t *testing.T) {
	b := newBench(t)
	b.exec(alice)
	database, err := db.Open(t.Context(), b.path)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if err := db.Transaction(t.Context(), database, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`ALTER TABLE users ADD COLUMN something TEXT; DELETE FROM users`); err != nil {
			return err
		}
		info, err := Make(t.Context(), b.path, filepath.Join(b.dir, "copy"), now)
		if info.Users != 1 {
			t.Errorf("%+v", info)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

func TestMakeLeavesNothingBehind(t *testing.T) {
	b := newBench(t)
	target := filepath.Join(b.dir, "copy")
	if _, err := Make(t.Context(), b.path, target, now); !errors.Is(err, ErrNoDatabase) {
		t.Errorf("no database: %v", err)
	}
	b.exec(alice)
	want := b.files()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Make(ctx, b.path, target, now); !errors.Is(err, context.Canceled) {
		t.Errorf("stopped: %v", err)
	}
	if _, err := Make(t.Context(), b.path, filepath.Join(b.dir, "nowhere", "copy"), now); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("no such directory: %v", err)
	}
	if err := roomFor(1<<62, b.dir); !errors.Is(err, ErrNoRoom) {
		t.Errorf("no room: %v", err)
	}
	if os.Getuid() != 0 {
		closed := t.TempDir()
		if err := os.Chmod(closed, 0o500); err != nil {
			t.Fatal(err)
		}
		if _, err := Make(t.Context(), b.path, filepath.Join(closed, "copy"), now); !errors.Is(err, os.ErrPermission) {
			t.Errorf("not writable: %v", err)
		}
	}
	if got := b.files(); !slices.Equal(got, want) {
		t.Errorf("files = %v, want %v", got, want)
	}

	// What an interrupted one has left is replaced, a complete one is not.
	if err := os.WriteFile(target+partial, []byte("half"), 0o600); err != nil {
		t.Fatal(err)
	}
	b.make("copy")
	if _, err := Make(t.Context(), b.path, target, now); !errors.Is(err, ErrExists) {
		t.Errorf("twice: %v", err)
	}
}

func TestOpenRefusesWhatIsNoBackup(t *testing.T) {
	b := newBench(t)
	b.exec(alice)
	whole, err := os.ReadFile(b.make("copy"))
	if err != nil {
		t.Fatal(err)
	}
	future := bench{t, b.dir, b.make("newer")}
	later, err := db.OpenFile(future.path, "rw")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := later.Exec(`INSERT INTO schema_migrations (version, name) VALUES (9999, 'future')`); err != nil {
		t.Fatal(err)
	}
	later.Close()
	newer, _ := os.ReadFile(future.path)
	other := newBench(t)
	empty, err := db.OpenFile(other.path, "rwc")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := empty.Exec(`CREATE TABLE something (x)`); err != nil {
		t.Fatal(err)
	}
	empty.Close()
	foreign, _ := os.ReadFile(other.path)
	want := b.files()

	broken := slices.Clone(whole)
	for i := len(broken) / 3; i < len(broken)*2/3; i++ {
		broken[i] = 0x55
	}
	for name, test := range map[string]struct {
		data []byte
		want error
	}{
		"empty": {nil, ErrDamaged}, "text": {[]byte(strings.Repeat("no database ", 1000)), ErrDamaged},
		"cut off": {whole[:len(whole)/2], ErrDamaged}, "cut off at the end": {whole[:len(whole)-4096], ErrDamaged},
		"broken": {broken, ErrDamaged}, "of another program": {foreign, ErrDamaged}, "newer": {newer, ErrNewer},
	} {
		c, err := Open(t.Context(), strings.NewReader(string(test.data)), nil, b.dir, nil)
		if !errors.Is(err, test.want) {
			t.Errorf("%s: %v, want %v", name, err, test.want)
		}
		if err == nil {
			c.Close()
		}
	}
	if _, err := OpenFile(t.Context(), b.dir, b.dir, nil); err == nil {
		t.Error("opened a directory")
	}
	if got := b.files(); !slices.Equal(got, want) {
		t.Errorf("files = %v, want %v", got, want)
	}
}

// Whoever copied the volume by hand, as the docs said until now, can restore that.
func TestRestoreAPlainCopy(t *testing.T) {
	b := newBench(t)
	database, err := db.Open(t.Context(), b.path)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	if _, err := database.Exec(alice); err != nil { // is only in the -wal file so far
		t.Fatal(err)
	}
	old := newBench(t)
	for _, ending := range []string{"", "-wal"} {
		data, err := os.ReadFile(b.path + ending)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(old.path+ending, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if c := b.open(old.path); c.Users != 1 || !c.MadeAt.IsZero() {
		t.Errorf("%+v", c.Info)
	}
}

func TestRestoreKeepsTheDatabaseThatWasThere(t *testing.T) {
	b := newBench(t)
	b.exec(alice)
	copied := b.make("copy")
	b.exec(bob)
	first := b.restore(copied)
	if b.ask(`SELECT COUNT(*) FROM users`) != "1" {
		t.Error("not restored")
	}
	b.exec() // starts, and uses it
	second := b.restore(copied)
	if first.Kept == second.Kept {
		t.Error("overwrote the first one")
	}
	for name, users := range map[string]string{first.Kept: "2", second.Kept: "1"} {
		kept := b
		kept.path = name
		if got := kept.ask(`SELECT COUNT(*) FROM users`); got != users {
			t.Errorf("%s has %s users, want %s", name, got, users)
		}
	}
	for _, name := range b.files() {
		if info, _ := os.Stat(filepath.Join(b.dir, name)); info.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v", name, info.Mode())
		}
	}
	if got := b.files(); len(got) != 4 { // the copy, the database, and two that were kept
		t.Errorf("files = %v", got)
	}
}

func TestRestoreInPlaceOfADamagedOne(t *testing.T) {
	b := newBench(t)
	b.exec(alice)
	copied := b.make("copy")
	junk := strings.Repeat("junk", 5000)
	for _, ending := range []string{"", "-wal", "-shm"} {
		if err := os.WriteFile(b.path+ending, []byte(junk), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if b.compare(b.open(copied)).Compared {
		t.Error("compared with junk")
	}
	kept := b.restore(copied).Kept
	if data, _ := os.ReadFile(kept); string(data) != junk {
		t.Error("the damaged one was not kept as it was")
	}
	b.exec()
	if b.ask(`SELECT name FROM users`) != "alice" {
		t.Error("not restored")
	}

	// And after everything was lost.
	if err := os.Remove(b.path); err != nil {
		t.Fatal(err)
	}
	if done := b.restore(copied); done.Kept != "" || b.ask(`SELECT name FROM users`) != "alice" {
		t.Errorf("%+v", done)
	}
}

func TestRestoreOnlyWhileNobodyUsesTheDatabase(t *testing.T) {
	b := newBench(t)
	b.exec(alice)
	running, err := db.Open(t.Context(), b.path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Reserve(t.Context(), b.path); !errors.Is(err, db.ErrInUse) {
		t.Errorf("while it runs: %v", err)
	}
	// An earlier version does not know the lock. This is as if there was none.
	if err := os.Remove(b.path + ".lock"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Reserve(t.Context(), b.path); !errors.Is(err, db.ErrInUse) {
		t.Errorf("while an earlier version runs: %v", err)
	}
	running.Close()

	release, err := db.Reserve(t.Context(), b.path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Open(t.Context(), b.path); !errors.Is(err, db.ErrReplaced) {
		t.Errorf("starting during a restore: %v", err)
	}
	release()
	b.exec()
}

func TestWhatDoesNotComeBack(t *testing.T) {
	b := newBench(t)
	b.exec(alice, `INSERT INTO accounts (id, user_id, name, color) VALUES (1, 1, 'a@example.test', ''); INSERT INTO logins (id, account_id, username) VALUES (1, 1, ''); INSERT INTO mail_settings (account_id, login_id, email, imap_host, smtp_host) VALUES (1, 1, 'a@example.test', '', '')`,
		`INSERT INTO sessions (id, token_hash, user_id, created_at, last_seen_at, expires_at) VALUES (1, x'01', 1, 1767225600000, 1767225600000, 1767225600000)`,
		`INSERT INTO push_devices (user_id, session_id, endpoint_hash, subscription_enc, contact, name, language, created_at) VALUES (1, 1, x'01', x'', '', '', '', 1767225600000)`,
		`INSERT INTO user_invitations (user_id, token_hash, created_at, expires_at) VALUES (1, x'01', 1767225600000, 1767225600000)`)
	for _, state := range []string{"queued", "sending", "unclear", "failed", "sent"} {
		b.exec(fmt.Sprintf(`INSERT INTO outbox (user_id, account_id, message_id, sender, recipients, subject, message, state, next_attempt_at, created_at) VALUES (1, 1, '', '', '[]', '%s', x'', '%[1]s', 1767225600000, 1767225600000)`, state))
	}
	b.exec(`INSERT INTO drafts (user_id, created_at, updated_at) VALUES (1, 1767225600000, 1767225600000)`)
	copied := b.make("copy")
	b.exec(`INSERT INTO drafts (id, user_id, created_at, updated_at) VALUES (5000000, 1, 1767225600000, 1767225600000)`, bob, `DELETE FROM users WHERE id = 2`)

	if done := b.restore(copied); done.Held != 4 {
		t.Errorf("held = %d", done.Held)
	}
	if got := b.ask(`SELECT group_concat(subject || ' ' || state || (error_text LIKE '%fromBackup%')) FROM outbox`); got != "queued unclear1,sending unclear1,unclear unclear1,failed unclear1,sent sent0" {
		t.Errorf("outbox = %s", got)
	}
	if got := b.ask(`SELECT (SELECT COUNT(*) FROM sessions) + (SELECT COUNT(*) FROM push_devices) + (SELECT COUNT(*) FROM user_invitations)`); got != "0" {
		t.Errorf("%s logins, devices and invitations are left", got)
	}
	// Ids that were given since the backup do not come again.
	b.exec(`INSERT INTO drafts (user_id, created_at, updated_at) VALUES (1, 1767225600000, 1767225600000)`)
	if got := b.ask(`SELECT MAX(id) > 5000000 FROM drafts`); got != "1" {
		t.Error("used the id of a draft again")
	}
	if got := b.ask(`SELECT value FROM settings WHERE key = 'last_user_id'`); got != "2" {
		t.Errorf("last user = %s", got)
	}
	if got := b.ask(`SELECT COUNT(*) FROM settings WHERE key = 'backup_made_at'`); got != "0" {
		t.Error("still says that it is a backup")
	}
}

func TestWhoWasLockedStaysLocked(t *testing.T) {
	const others = `INSERT INTO users (id, name, password_hash, admin, created_at) VALUES (3, 'carol', 'x', 1, 1767484800000), (4, 'dave', 'x', 0, 1767571200000)`
	for name, test := range map[string]struct {
		since []string
		want  string // locked, unlocked and administrators
		users string // who can log in afterwards
	}{
		"nothing":            {nil, "[]  []", "alice,bob,carol,dave"},
		"locked and deleted": {[]string{`UPDATE users SET locked = 1 WHERE id = 2`, `DELETE FROM users WHERE id = 4`}, "[bob dave]  []", "alice,carol"},
		"no administrator":   {[]string{`UPDATE users SET admin = 0 WHERE id = 3`}, "[]  [carol]", "alice,bob,carol,dave"},
		"all administrators": {[]string{`UPDATE users SET admin = 1 WHERE id = 2`, `UPDATE users SET locked = 1 WHERE id IN (1, 3)`}, "[carol] alice []", "alice,bob,dave"},
		"a new user":         {[]string{`INSERT INTO users (id, name, password_hash) VALUES (5, 'eve', 'x')`}, "[]  []", "alice,bob,carol,dave"},
		"the same name again": {[]string{`DELETE FROM users WHERE id = 2`, `INSERT INTO users (id, name, password_hash, created_at) VALUES (6, 'bob', 'x', 1769472000000)`},
			"[bob]  []", "alice,carol,dave"},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t)
			b.exec(alice, bob, others)
			copied := b.make("copy")
			b.exec(test.since...)
			since := b.compare(b.open(copied))
			if got := fmt.Sprintf("%v %s %v", since.Locked, since.Unlocked, since.Admins); got != test.want || !since.Compared {
				t.Errorf("got %q, want %q", got, test.want)
			}
			b.restore(copied)
			if got := b.ask(`SELECT group_concat(name) FROM users WHERE NOT locked`); got != test.users {
				t.Errorf("users = %s, want %s", got, test.users)
			}
		})
	}

	// After losing everything, somebody has begun anew before restoring.
	b, fresh := newBench(t), newBench(t)
	b.exec(alice, bob, others)
	copied := b.make("copy")
	fresh.exec(`INSERT INTO users (id, name, password_hash, admin, created_at) VALUES (1, 'alice', 'x', 1, 1793145600000)`)
	if since := fresh.compare(b.open(copied)); since.Compared || len(since.Locked) > 0 {
		t.Errorf("%+v", since)
	}
}

func TestSharesThatHaveEnded(t *testing.T) {
	b := newBench(t)
	b.exec(alice, bob, `INSERT INTO accounts (id, user_id, name, color) VALUES (1, 1, 'a@example.test', ''); INSERT INTO logins (id, account_id, username) VALUES (1, 1, ''); INSERT INTO mail_settings (account_id, login_id, email, imap_host, smtp_host) VALUES (1, 1, 'a@example.test', '', '')`,
		`INSERT INTO mailboxes (id, account_id, name) VALUES (1, 1, 'A'), (2, 1, 'B'), (3, 1, 'C')`,
		`INSERT INTO shares (id, owner_id, grantee_id, kind, mailbox_id, permission, created_at) VALUES (1, 1, 2, 'mailbox', 1, 'read', 1767225600000), (2, 1, 2, 'mailbox', 2, 'write', 1767225600000), (3, 1, 2, 'mailbox', 3, 'read', 1767225600000)`)
	copied := b.make("copy")
	b.exec(`DELETE FROM shares WHERE id = 1`, `UPDATE shares SET permission = 'read' WHERE id = 2`, `UPDATE shares SET permission = 'write' WHERE id = 3`)
	if got := fmt.Sprint(b.compare(b.open(copied)).Shares); got != "[{alice bob mailbox false} {alice bob mailbox true}]" {
		t.Errorf("shares = %s", got)
	}
}

// A backup that an earlier version has made comes back with everything, but for what never does.
func TestRestoreFromAnEarlierVersion(t *testing.T) {
	t.Parallel()
	for _, version := range dbtest.Versions {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			t.Parallel()
			contents := func(path string) map[string][]dbtest.Row {
				t.Helper()
				database, err := db.OpenFile(path, "rw")
				if err != nil {
					t.Fatal(err)
				}
				defer database.Close()
				return dbtest.Contents(t, database)
			}
			old, dir := dbtest.Filled(t, version), t.TempDir()
			before := contents(old)
			name, target := filepath.Join(dir, "backup.db"), filepath.Join(dir, "restored.db")
			if info, err := Make(t.Context(), old, name, time.Now()); err != nil || info.Version != version {
				t.Fatalf("version %d, %v", info.Version, err)
			}
			c, err := OpenFile(t.Context(), name, dir, dbtest.Box())
			if err != nil {
				t.Fatal(err)
			}
			if k, err := c.Key(t.Context()); err != nil || k.Sealed != k.Fit || k.Fit < 6 {
				t.Errorf("the key: %+v, %v", k, err)
			}
			if done, err := c.Restore(t.Context(), target, Since{}, time.Now()); err != nil || done.Held != 4 {
				t.Fatalf("%+v, %v", done, err)
			}
			database, err := db.Open(t.Context(), target)
			if err != nil {
				t.Fatal(err)
			}
			dbtest.CheckAtEnd(t, database)
			after := dbtest.AsBefore(t, database, version)
			for table, rows := range before {
				switch table {
				case "sessions", "push_devices", "user_invitations", "recovery_codes": // they must not come back
					rows = nil
				case "schema_migrations":
					continue
				}
				if len(after[table]) != len(rows) {
					t.Errorf("%s has %d rows, and had %d", table, len(after[table]), len(rows))
				}
			}
			for _, table := range []string{"accounts", "senders", "drafts", "uploads", "templates", "dav_accounts", "dav_collections", "shares", "subscriptions"} {
				for i, row := range before[table] {
					for column, value := range row {
						if slices.Contains(dbtest.Times[table], column) && dbtest.SameTime(value, after[table][i][column]) {
							continue
						}
						if column == "later_validity" {
							continue // 0053 takes it out
						}
						if column == "password_enc" || column == "secret_enc" {
							value = "dav:" // the secrets say where they come from, and AsBefore has compared that
							if table == "accounts" {
								value = "account:"
							}
							if now := after[table][i][column]; strings.HasPrefix(now, value) {
								continue
							}
						}
						if now := after[table][i][column]; now != value && !(column == "color" && value == "<nil> <nil>") {
							t.Errorf("%s.%s: %s, was %s", table, column, now, value)
						}
					}
				}
			}
		})
	}
}
