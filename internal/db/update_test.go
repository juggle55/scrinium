package db

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/db/dbtest"
	"github.com/juggle55/scrinium/internal/secrets"
)

// plain opens a database as Open does, but does not update it.
func plain(t testing.TB, path string) *sql.DB {
	t.Helper()
	database, err := sql.Open(driverName, dsn(path))
	if err != nil {
		t.Fatal(err)
	}
	database.SetMaxOpenConns(1)
	t.Cleanup(func() { database.Close() })
	return database
}

func contents(t testing.TB, path string) map[string][]dbtest.Row {
	t.Helper()
	database := plain(t, path)
	defer database.Close()
	return dbtest.Contents(t, database)
}

// gone are the columns that later versions no longer have.
var gone = map[string][]string{
	"accounts": {"later_validity"}, "messages": {"sent_at", "modseq"}, "mailboxes": {"subscribed"}, "outbox": {"error"}, "push_devices": {"last_sent_at"},
}

// compare finds every row of before again in after, with the same values in the columns that are
// still there. Only what allowed says may be different. New columns do not matter.
func compare(t *testing.T, before, after map[string][]dbtest.Row, allowed func(table, column, old, new string) bool) {
	t.Helper()
	for table, rows := range before {
		now, exists := after[table]
		if table == "schema_migrations" {
			now = now[:min(len(now), len(rows))]
		}
		if !exists || len(rows) != len(now) {
			t.Errorf("%s had %d rows and has %d", table, len(rows), len(now))
			continue
		}
		for i, row := range rows {
			for column, old := range row {
				new, exists := now[i][column]
				if !exists && !slices.Contains(gone[table], column) {
					t.Fatalf("%s.%s is gone", table, column)
				}
				if exists && slices.Contains(dbtest.Times[table], column) && dbtest.SameTime(old, new) {
					continue
				}
				if exists && new != old && !allowed(table, column, old, new) {
					t.Errorf("%s.%s, row %d: %.200s, was %.200s", table, column, i, new, old)
				}
			}
		}
	}
}

// readAgain is what 0038 to 0040 want to be read again in the background, and the time that 0042
// brings into the form of the others.
// The secrets are sealed anew, see dbtest.AsBefore, and an account without a colour has the usual one.
func readAgain(table, column, old, new string) bool {
	return column == "secret_enc" && strings.HasPrefix(new, "account:") || column == "password_enc" && strings.HasPrefix(new, "dav:") ||
		table == "accounts" && column == "color" && old == "<nil> <nil>" && new == "string #1f4e79" ||
		table == "messages" && (column == "returned_at" || column == "listed_at") && old == "string 2026-12-03T10:00:00.123Z" && new == "int64 1796292000000"
}

func TestUpdateLosesNothing(t *testing.T) {
	t.Parallel()
	for _, version := range dbtest.Versions {
		t.Run(fmt.Sprint("from ", version), func(t *testing.T) {
			t.Parallel()
			path := dbtest.Filled(t, version)
			before := contents(t, path)
			database, err := Open(t.Context(), path, WithKey(dbtest.Box()))
			if err != nil {
				t.Fatal(err)
			}
			dbtest.CheckAtEnd(t, database)
			compare(t, before, dbtest.AsBefore(t, database, version), readAgain)
			// The schema is the same as in a new installation.
			fresh, err := Open(t.Context(), filepath.Join(t.TempDir(), "fresh.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer fresh.Close()
			a, b := schema(t, database), schema(t, fresh)
			for _, s := range a {
				if !slices.Contains(b, s) {
					t.Errorf("a new database does not have\n%s", s)
				}
			}
			if len(a) != len(b) {
				t.Errorf("%d tables and indexes, and %d in a new database", len(a), len(b))
			}
		})
	}
}

// schema is without the table that dbtest writes in its own words.
func schema(t testing.TB, database *sql.DB) (out []string) {
	t.Helper()
	rows, err := database.Query(`SELECT COALESCE(sql, name) FROM sqlite_schema WHERE name <> 'schema_migrations' ORDER BY type, name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

// What Go never writes, and what the rules of 0042 and 0043 make of it.
func TestUpdateRepairsAndCounts(t *testing.T) { // not parallel, because of the log
	path := dbtest.Filled(t, 41)
	dbtest.Exec(t, path,
		`UPDATE mailboxes SET role = 'nonsense' WHERE id = 12`,
		`UPDATE users SET contact_order = '', notify_detail = 'all', color_mode = 'blue' WHERE id = 2`,
		`UPDATE drafts SET notice = 'what', remind_after = 60, remind_at = '2027-01-01T00:00:00.000Z' WHERE id = 10`,
		`UPDATE later SET state = 'lost' WHERE account_id = 1 AND message_id = 'x'`,
		`UPDATE outbox SET error_text = '', error = 'It said "no"' WHERE user_id = 1 AND state = 'failed'`)
	before := contents(t, path)

	var log bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	database, err := Open(t.Context(), path, WithKey(dbtest.Box()))
	slog.SetDefault(old)
	if err != nil {
		t.Fatal(err)
	}
	dbtest.CheckAtEnd(t, database)

	changed := map[string]string{}
	compare(t, before, dbtest.AsBefore(t, database, 41), func(table, column, old, new string) bool {
		if !readAgain(table, column, old, new) {
			changed[table+"."+column] = new
		}
		return true
	})
	want := map[string]string{
		"mailboxes.role": "<nil> <nil>", "users.contact_order": "string last", "users.notify_detail": "string none", "users.color_mode": "string system",
		"drafts.notice": "string ", "drafts.remind_after": "int64 0", "later.state": "string away", "outbox.error_text": `string [{"text":"It said \"no\""}]`,
	}
	if !maps.Equal(changed, want) {
		t.Errorf("changed %q", changed)
	}
	if n := strings.Count(log.String(), "has repaired rows"); n != len(want)+1 || strings.Count(log.String(), "rows=1") != n-1 { // both users have an account without a colour
		t.Errorf("the log says\n%s", log.String())
	}
	// And from now on:
	for _, wrong := range []string{
		`UPDATE mailboxes SET role = 'nonsense'`, `UPDATE user_settings SET contact_order = ''`, `UPDATE user_settings SET notify_detail = 'all'`, `UPDATE user_settings SET color_mode = 'blue'`,
		`UPDATE draft_sync SET notice = 'what'`, `UPDATE drafts SET remind_after = 60, remind_at = 1798791300000`, `UPDATE later SET state = 'lost'`,
	} {
		if _, err := database.Exec(wrong); err == nil || !strings.Contains(err.Error(), "CHECK") {
			t.Errorf("%s: %v", wrong, err)
		}
	}
}

// What nobody can read does not stop the update, and is counted. Above all, nothing goes out by itself.
func TestUpdateWithUnreadableTimes(t *testing.T) { // not parallel, because of the log
	path := dbtest.Filled(t, 53)
	dbtest.Exec(t, path,
		`UPDATE sessions SET expires_at = '', last_seen_at = 'now', confirmed_at = '12:00' WHERE id = 1`,
		`UPDATE user_invitations SET expires_at = '2026-12-01' WHERE user_id = 1`,
		`UPDATE user_invitations SET used_at = 'yes', expires_at = '' WHERE user_id = 2`,
		`UPDATE outbox SET next_attempt_at = '2026-99-99T00:00:00.000Z', send_at = 'soon' WHERE user_id = 1 AND state = 'queued'`,
		`UPDATE outbox SET next_attempt_at = '0001-01-01T00:00:00.000Z', send_at = '' WHERE user_id = 2 AND state = 'queued'`,
		`UPDATE later SET due_at = 'x' WHERE account_id = 1 AND message_id = 'x'`,
		`UPDATE drafts SET remind_at = 'x', updated_at = 'x', superseded_at = 'x', copy_at = 'x' WHERE id = 11`,
		`UPDATE messages SET received_at = 'x' WHERE mailbox_id = 10`,
		`UPDATE subscriptions SET next_at = 5 WHERE collection_id = 12`,
		`UPDATE users SET created_at = 'x', reminders_since = 5 WHERE id = 1`)
	var log bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	before := time.Now()
	database, err := Open(t.Context(), path, WithKey(dbtest.Box()))
	slog.SetDefault(old)
	if err != nil {
		t.Fatal(err)
	}
	dbtest.CheckAtEnd(t, database)
	// The time of the update is 1, and one that is over for long is 0.
	about := func(column string) string {
		return fmt.Sprintf(`CASE WHEN %[1]s IS NULL THEN 'none' WHEN %[1]s BETWEEN %[2]d AND %[3]d THEN 'now' WHEN %[1]s < 1000000000000 THEN 'over' ELSE 'kept' END`, column, before.UnixMilli(), time.Now().UnixMilli()+1000)
	}
	for query, want := range map[string]string{
		`SELECT ` + about("expires_at") + ` || ' ' || ` + about("last_seen_at") + ` || ' ' || ` + about("confirmed_at") + ` FROM sessions WHERE id = 1`:                                                                                 "over now none",
		`SELECT ` + about("expires_at") + ` || ' ' || ` + about("used_at") + ` FROM user_invitations WHERE user_id = 1`:                                                                                                                 "over none",
		`SELECT ` + about("expires_at") + ` || ' ' || ` + about("used_at") + ` FROM user_invitations WHERE user_id = 2`:                                                                                                                 "over now",
		`SELECT state || ' ' || ` + about("send_at") + ` || ' ' || (error_text LIKE '%tooLateToSend%' AND json_valid(error_text)) FROM outbox WHERE user_id = 1 ORDER BY id LIMIT 1`:                                                    "failed none 1",
		`SELECT state || ' ' || ` + about("send_at") + ` FROM outbox WHERE user_id = 2 ORDER BY id LIMIT 1`:                                                                                                                             "failed none",
		`SELECT state || ' ' || ` + about("due_at") + ` FROM later WHERE account_id = 1 AND message_id = 'x'`:                                                                                                                           "away now",
		`SELECT body || ' ' || ` + about("remind_at") + ` || ' ' || ` + about("updated_at") + ` || ' ' || ` + about("superseded_at") + ` || ' ' || ` + about("copy_at") + ` FROM drafts JOIN draft_sync ON draft_id = id WHERE id = 11`: "Half a sent none now now none",
		`SELECT received_at FROM messages WHERE mailbox_id = 10`:                                                                                                                                                                        "0",
		`SELECT ` + about("next_at") + ` FROM subscriptions WHERE collection_id = 12`:                                                                                                                                                   "now",
		`SELECT ` + about("created_at") + ` || ' ' || ` + about("reminders_since") + ` FROM users JOIN reminder_state ON user_id = id WHERE id = 1`:                                                                                     "now none",
	} {
		var got string
		if err := database.QueryRow(query).Scan(&got); err != nil || got != want {
			t.Errorf("%s\n%q, want %q, %v", query[strings.LastIndex(query, " FROM "):], got, want, err)
		}
	}
	for what, rows := range map[string]int{"logins and invitations": 2, "unsent messages": 2, "put away": 1, "time to remind": 1, "were written at": 1} {
		i := strings.Index(log.String(), what)
		if i < 0 || !strings.Contains(strings.SplitN(log.String()[i:], "\n", 2)[0], fmt.Sprintf("rows=%d", rows)) {
			t.Errorf("%s: not counted as %d in\n%s", what, rows, log.String())
		}
	}
}

// Whoever never changed a setting has those of a new user, and an id of a draft never comes back.
func TestUpdateDividesTables(t *testing.T) {
	t.Parallel()
	path := dbtest.Filled(t, 53)
	dbtest.Exec(t, path, `INSERT INTO users (id, name, password_hash) VALUES (3, 'plain', 'x')`,
		`INSERT INTO drafts (id, user_id, body, created_at, updated_at) VALUES (99, 3, 'gone', '2026-11-01T08:15:00.123Z', '2026-11-01T08:15:00.123Z')`, `DELETE FROM drafts WHERE id = 99`)
	database, err := Open(t.Context(), path, WithKey(dbtest.Box()))
	if err != nil {
		t.Fatal(err)
	}
	dbtest.CheckAtEnd(t, database)
	var user, draft int64
	if err := database.QueryRow(`INSERT INTO users (name, password_hash) VALUES ('new', 'x') RETURNING id`).Scan(&user); err != nil {
		t.Fatal(err)
	}
	if err := database.QueryRow(`INSERT INTO drafts (user_id, created_at, updated_at) VALUES (3, 1767225600000, 1767225600000) RETURNING id`).Scan(&draft); err != nil || user != 4 || draft != 100 {
		t.Errorf("user %d, draft %d, %v", user, draft, err)
	}
	for _, table := range []string{"user_settings", "reminder_state"} {
		rows := dbtest.Rows(t, database, `SELECT * FROM `+table+` WHERE user_id > 2 ORDER BY user_id`)
		if len(rows) != 2 {
			t.Fatalf("%s has %d rows", table, len(rows))
		}
		delete(rows[0], "user_id")
		delete(rows[1], "user_id")
		if !maps.Equal(rows[0], rows[1]) {
			t.Errorf("%s: %v, and %v for a new user", table, rows[0], rows[1])
		}
	}
	if got := dbtest.Rows(t, database, `SELECT version, copied, notice FROM draft_sync WHERE draft_id = 100`); len(got) != 1 || got[0]["copied"] != "int64 -1" || got[0]["version"] != "int64 0" {
		t.Errorf("a new draft: %v", got)
	}
}

// If the update lost something, it would end there, and change nothing.
func TestUpdateNoticesWhatIsLost(t *testing.T) {
	t.Parallel()
	path := dbtest.Filled(t, 53)
	before := contents(t, path)
	database := plain(t, path)
	list := waiting(t, database)
	i := slices.IndexFunc(list, func(m migration) bool { return m.version == 55 })
	whole := list[i].body
	for _, loss := range []string{
		`DELETE FROM drafts WHERE id = 10`, `DELETE FROM draft_sync WHERE draft_id = 10`, `UPDATE drafts SET body = '' WHERE id = 10`, `UPDATE drafts SET rich = NULL WHERE id = 10`,
		`DELETE FROM user_settings WHERE user_id = 1`, `DELETE FROM reminder_state WHERE user_id = 1`, `DELETE FROM users WHERE id = 2`,
	} {
		const check = "CREATE TABLE lost_0055"
		if list[i].body = strings.Replace(whole, check, loss+";\n"+check, 1); list[i].body == whole {
			t.Fatal("nothing is checked")
		}
		conn, err := database.Conn(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conn.ExecContext(t.Context(), `PRAGMA foreign_keys = OFF`); err != nil { // as migrate does
			t.Fatal(err)
		}
		if _, err := applyAll(t.Context(), conn, list[:i+1], &keyring{}); err == nil || !strings.Contains(err.Error(), "nothing_is_lost") {
			t.Errorf("%s: %v", loss, err)
		}
		conn.Close()
	}
	if !reflect.DeepEqual(dbtest.Contents(t, database), before) {
		t.Error("the database is not as before")
	}
}

// waiting are the migrations that a database does not have yet.
func waiting(t testing.TB, database *sql.DB) []migration {
	t.Helper()
	list, _, err := pending(context.Background(), database)
	if err != nil || len(list) == 0 {
		t.Fatalf("%d migrations, %v", len(list), err)
	}
	return list
}

func same(t *testing.T, when, path string, before map[string][]dbtest.Row, then []string) {
	t.Helper()
	database := plain(t, path)
	defer database.Close()
	if !reflect.DeepEqual(schema(t, database), then) || !reflect.DeepEqual(dbtest.Contents(t, database), before) {
		t.Errorf("%s: the database is not as before", when)
	}
	dbtest.Check(t, database)
}

func copyFile(t testing.TB, from, to string) {
	t.Helper()
	in, err := os.Open(from)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
}

// A mistake or the end of the power after each step leaves the old state, and the next start
// makes the new one of it.
func TestUpdateIsInterrupted(t *testing.T) {
	t.Parallel()
	for _, version := range dbtest.Versions {
		t.Run(fmt.Sprint("from ", version), func(t *testing.T) {
			t.Parallel()
			path := dbtest.Filled(t, version)
			before := contents(t, path)
			database := plain(t, path)
			then := schema(t, database)
			list := waiting(t, database)
			conn, err := database.Conn(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if _, err := conn.ExecContext(t.Context(), `PRAGMA foreign_keys = OFF`); err != nil { // as migrate does
				t.Fatal(err)
			}
			for i := range len(list) + 1 {
				broken := append(slices.Clone(list[:i]), migration{99, "broken", `INSERT INTO nothing VALUES (1)`, nil})
				if _, err := applyAll(t.Context(), conn, broken, &keyring{box: dbtest.Box()}); err == nil || !strings.Contains(err.Error(), "0099_broken") {
					t.Fatalf("after %d steps: %v", i, err)
				}
				// The files as they are in the middle of it are what the next start finds.
				tx, err := conn.BeginTx(t.Context(), nil)
				if err != nil {
					t.Fatal(err)
				}
				for _, m := range list[:i] {
					if _, err := tx.Exec(m.body); err != nil {
						t.Fatal(err)
					}
					if m.step != nil {
						if err := m.step(t.Context(), tx, &keyring{box: dbtest.Box()}); err != nil {
							t.Fatal(err)
						}
					}
				}
				crashed := filepath.Join(t.TempDir(), "crashed.db")
				copyFile(t, path, crashed)
				copyFile(t, path+"-wal", crashed+"-wal")
				if err := tx.Rollback(); err != nil {
					t.Fatal(err)
				}
				same(t, fmt.Sprintf("power off after %d steps", i), crashed, before, then)
				after, err := Open(t.Context(), crashed, WithKey(dbtest.Box()))
				if err != nil {
					t.Fatalf("the next start after %d steps: %v", i, err)
				}
				compare(t, before, dbtest.AsBefore(t, after, version), readAgain)
				after.Close()
			}
			conn.Close()
			database.Close()
			same(t, "after all mistakes", path, before, then)
		})
	}
}

// With less room than it needs, an update changes nothing. SQLite says the same when the
// database may not grow as when the disk is full.
func TestUpdateOnAFullDisk(t *testing.T) {
	t.Parallel()
	path := dbtest.Filled(t, 33)
	before := contents(t, path)
	database := plain(t, path)
	then := schema(t, database)
	var pages int
	if err := database.QueryRow(`SELECT page_count FROM pragma_page_count`).Scan(&pages); err != nil {
		t.Fatal(err)
	}
	refused := 0
	for ; ; refused++ {
		if _, err := database.Exec(fmt.Sprintf(`PRAGMA max_page_count = %d`, pages+refused)); err != nil {
			t.Fatal(err)
		}
		err := migrate(t.Context(), database, &keyring{box: dbtest.Box()})
		if err == nil {
			break
		}
		if !IsFull(err) {
			t.Fatalf("%d pages more: %v", refused, err)
		}
		if !reflect.DeepEqual(schema(t, database), then) || !reflect.DeepEqual(dbtest.Contents(t, database), before) {
			t.Fatalf("%d pages more: something has changed", refused)
		}
		var on bool
		if err := database.QueryRow(`PRAGMA foreign_keys`).Scan(&on); err != nil || !on {
			t.Fatalf("foreign keys are off after a failure, %v", err)
		}
	}
	if refused == 0 {
		t.Error("the update needed no room, so this has tested nothing")
	}
	compare(t, before, dbtest.AsBefore(t, database, 33), readAgain)
	dbtest.Check(t, database)
}

func TestUpdateRefusesRowsThatReferToNothing(t *testing.T) {
	t.Parallel()
	path := dbtest.Filled(t, 41)
	dbtest.Exec(t, path, `PRAGMA foreign_keys = OFF`, `INSERT INTO uploads (draft_id, name, type, size, data) VALUES (999, '', '', 0, x'')`)
	before := contents(t, path)
	database, err := Open(t.Context(), path, WithKey(dbtest.Box()))
	if err == nil {
		database.Close()
	}
	if err == nil || !strings.Contains(err.Error(), "nothing was changed: 1 rows of uploads refer to rows of drafts") {
		t.Errorf("err = %v", err)
	}
	if !reflect.DeepEqual(contents(t, path), before) {
		t.Error("something has changed")
	}
}

// A table that others refer to can be built anew without losing what they have.
func TestBuildingATableAnew(t *testing.T) {
	t.Parallel()
	path := dbtest.Filled(t, 41)
	before := contents(t, path)
	database := plain(t, path)
	conn, err := database.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(t.Context(), `PRAGMA foreign_keys = OFF`); err != nil { // as migrate does
		t.Fatal(err)
	}
	if _, err := applyAll(t.Context(), conn, []migration{{99, "anew", `
		CREATE TABLE templates_new (id INTEGER PRIMARY KEY AUTOINCREMENT, user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
			name TEXT NOT NULL, subject TEXT NOT NULL, body TEXT NOT NULL, rich TEXT, updated_at TEXT NOT NULL);
		INSERT INTO templates_new SELECT * FROM templates;
		DROP TABLE templates;
		ALTER TABLE templates_new RENAME TO templates;
		CREATE TABLE drafts_new AS SELECT * FROM drafts;
		DROP TABLE drafts;
		CREATE TABLE drafts (id INTEGER PRIMARY KEY AUTOINCREMENT);
		INSERT INTO drafts SELECT id FROM drafts_new;
		DROP TABLE drafts_new;`, nil}}, &keyring{}); err != nil {
		t.Fatal(err)
	}
	conn.Close()
	after := dbtest.Contents(t, database)
	for _, table := range []string{"templates", "uploads", "draft_copies", "outbox"} { // the last three refer to drafts
		if !reflect.DeepEqual(after[table], before[table]) {
			t.Errorf("%s: %v, was %v", table, after[table], before[table])
		}
	}
}

// A migration can go on in Go, with the secret key, in the same transaction.
func TestStepInGo(t *testing.T) {
	t.Parallel()
	sealed, err := dbtest.Box().Seal([]byte("secret"), "old place")
	if err != nil {
		t.Fatal(err)
	}
	other, err := secrets.New(bytes.Repeat([]byte{1}, 32))
	if err != nil {
		t.Fatal(err)
	}
	broken := errors.New("broken")
	for name, test := range map[string]struct {
		key  keyring
		fail error // of the step
		want error
		lost int
	}{
		"with the key":                 {key: keyring{box: dbtest.Box()}},
		"a step fails":                 {key: keyring{box: dbtest.Box()}, fail: broken, want: broken},
		"without a key":                {want: ErrKeyNeeded},
		"a copy, without a key":        {key: keyring{count: new(int)}, lost: 1},
		"with another key":             {key: keyring{box: other}, lost: 1},
		"a copy, and with another key": {key: keyring{box: other, count: new(int)}, lost: 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			path := dbtest.Old(t, 41)
			dbtest.Exec(t, path, `INSERT INTO settings (key, value) VALUES ('secret', '')`)
			database := plain(t, path)
			if _, err := database.Exec(`UPDATE settings SET value = ?`, sealed); err != nil {
				t.Fatal(err)
			}
			before := dbtest.Contents(t, database)
			step := func(ctx context.Context, tx *sql.Tx, key *keyring) error {
				next, err := key.move(sealed, "old place", "new place")
				if err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, `UPDATE settings SET value = ?`, append([]byte("moved"), next...)); err != nil {
					return err
				}
				return test.fail
			}
			conn, err := database.Conn(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			_, err = applyAll(t.Context(), conn, []migration{{99, "step", `CREATE TABLE more (id INTEGER PRIMARY KEY)`, step}}, &test.key)
			conn.Close()
			if !errors.Is(err, test.want) || test.key.lost != test.lost {
				t.Fatalf("err = %v, lost %d", err, test.key.lost)
			}
			if err != nil {
				if !reflect.DeepEqual(dbtest.Contents(t, database), before) {
					t.Error("something has changed")
				}
				return
			}
			var value []byte
			if err := database.QueryRow(`SELECT value FROM settings`).Scan(&value); err != nil {
				t.Fatal(err)
			}
			next, moved := bytes.CutPrefix(value, []byte("moved"))
			plain, err := dbtest.Box().Open(next, "new place")
			if !moved || (test.lost == 0) != (err == nil && string(plain) == "secret") || test.lost > 0 && len(next) > 0 {
				t.Errorf("moved %v: %q, %v", moved, plain, err)
			}
			if test.key.tell(); test.key.count != nil && *test.key.count != test.lost {
				t.Errorf("told about %d", *test.key.count)
			}
		})
	}
}

func TestNewerDatabaseIsRefused(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "test.db")
	database, err := Open(t.Context(), path, WithKey(dbtest.Box()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO schema_migrations (version, name) VALUES (?, 'later')`, LatestVersion()+1); err != nil {
		t.Fatal(err)
	}
	database.Close()
	if database, err := Open(t.Context(), path, WithKey(dbtest.Box())); !errors.Is(err, ErrNewer) {
		t.Errorf("err = %v", err)
		if err == nil {
			database.Close()
		}
	}
}

// Every repair belongs to a migration, and is counted with a query that this version can run.
func TestRepairsBelongToMigrations(t *testing.T) {
	t.Parallel()
	files, _ := fs.Glob(migrationFS, "migrations/*.sql")
	for version := range repairs {
		if !slices.ContainsFunc(files, func(f string) bool { return strings.HasPrefix(f, fmt.Sprintf("migrations/%04d_", version)) }) {
			t.Errorf("there is no migration %d", version)
		}
	}
}

// docs/database.md says of each table what it is for, and whether it can be thrown away.
func TestEveryTableIsDescribed(t *testing.T) {
	t.Parallel()
	text, err := os.ReadFile(filepath.Join(root, "docs", "database.md"))
	if err != nil {
		t.Fatal(err)
	}
	database, err := Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	tables, indexes := dbtest.Tables(t, database)
	described := map[string]bool{}
	for _, line := range strings.Split(string(text), "\n") {
		if cell, _, ok := strings.Cut(strings.TrimPrefix(line, "| "), " |"); ok && strings.HasPrefix(line, "| `") {
			for _, name := range strings.Split(cell, ", ") {
				described[strings.Trim(name, "`")] = true
			}
		}
	}
	for _, table := range append(tables, indexes...) {
		if !described[table] {
			t.Errorf("%s has no line in docs/database.md", table)
		}
		delete(described, table)
	}
	for table := range described {
		t.Errorf("docs/database.md describes %s, which does not exist", table)
	}
}

func TestShrink(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "test.db")
	database, err := Open(t.Context(), path, WithKey(dbtest.Box()))
	if err != nil {
		t.Fatal(err)
	}
	dbtest.CheckAtEnd(t, database)
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := database.Exec(query, args...); err != nil {
			t.Fatal(err)
		}
	}
	size := func() int64 {
		t.Helper()
		exec(`PRAGMA wal_checkpoint`)
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return info.Size() >> 20
	}
	exec(`INSERT INTO users (id, name, password_hash) VALUES (1, 'a', 'x')`)
	exec(`INSERT INTO drafts (id, user_id, body, created_at, updated_at) VALUES (1, 1, 'stays', 1767225600000, 1767225600000)`)
	add := func(id, megabytes int) {
		exec(`INSERT INTO uploads (id, draft_id, name, type, size, data) VALUES (?, 1, '', '', 0, zeroblob(?))`, id, megabytes<<20)
	}
	add(1, 30)
	add(2, 60)
	exec(`DELETE FROM uploads WHERE id = 1`)
	Shrink(t.Context(), database, path)
	if n := size(); n < 90 {
		t.Errorf("%d MB: a little empty space is no reason", n)
	}
	exec(`DELETE FROM uploads`)
	if n := size(); n < 90 {
		t.Errorf("%d MB: SQLite gives space back by itself, so Shrink is not needed", n)
	}
	Shrink(t.Context(), database, path)
	if n := size(); n > 2 {
		t.Errorf("%d MB after shrinking", n)
	}
	exec(`UPDATE users SET name = 'b'`) // the next change begins the -wal file anew
	if info, err := os.Stat(path + "-wal"); err != nil || info.Size() > 17<<20 {
		t.Errorf("the -wal file has %d MB, %v", info.Size()>>20, err)
	}
}

func TestDiskIsFull(t *testing.T) {
	t.Parallel()
	database, err := Open(t.Context(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	dbtest.CheckAtEnd(t, database)
	if _, err := database.Exec(`INSERT INTO settings (key, value) VALUES ('large', hex(zeroblob(100000))); PRAGMA max_page_count = 1`); err != nil {
		t.Fatal(err)
	}
	const add = `INSERT INTO settings (key, value) VALUES ('new', hex(zeroblob(200000)))`
	if _, err := database.Exec(add); !IsFull(fmt.Errorf("wrapped: %w", err)) {
		t.Errorf("err = %v", err)
	}
	if IsFull(nil) || IsFull(sql.ErrNoRows) {
		t.Error("not every error is a full disk")
	}
	// Whoever deletes something can go on.
	if _, err := database.Exec(`DELETE FROM settings WHERE key = 'large'; INSERT INTO settings (key, value) VALUES ('small', 'x')`); err != nil {
		t.Error(err)
	}
}

// How long an update takes with a large mailbox, and that nothing is lost:
//
//	SCRINIUM_MEASURE=1 go test ./internal/db -run MeasureUpdate -v
func TestMeasureUpdate(t *testing.T) {
	if os.Getenv("SCRINIUM_MEASURE") == "" {
		t.Skip("SCRINIUM_MEASURE is not set")
	}
	for _, version := range dbtest.Versions {
		path := dbtest.Filled(t, version)
		fill := `INSERT INTO messages (mailbox_id, uid, modseq, message_id, in_reply_to, thread_key, subject, from_name, from_addr, to_json, cc_json, sent_at, received_at, size, flags, seen, snippet, conversation)
			WITH RECURSIVE n (i) AS (SELECT 100 UNION ALL SELECT i + 1 FROM n WHERE i < 50099)
			SELECT 10 + i % 3, i, i, hex(randomblob(12)) || '@example.test', iif(i % 3, NULL, 'a@example.test'), iif(i % 3, NULL, 'a@example.test'), 'Subject of message ' || i || hex(randomblob(8)), 'Sender ' || i % 500,
				'sender' || i % 500 || '@example.test', '[{"name":"Me","addr":"me@example.test"}]', '[]', '2026-01-01T00:00:00Z', strftime('%Y-%m-%dT%H:%M:%SZ', 1700000000 + i * 1000, 'unixepoch'),
				i, iif(i % 20, '\Seen', ''), i % 20 > 0, iif(i % 4, NULL, hex(randomblob(90))), 1000 + i FROM n`
		if version > 41 { // without two columns that nobody has read
			fill = strings.NewReplacer("uid, modseq,", "uid,", "10 + i % 3, i, i,", "10 + i % 3, i,", "cc_json, sent_at,", "cc_json,", "'[]', '2026-01-01T00:00:00Z',", "'[]',").Replace(fill)
		}
		dbtest.Exec(t, path, fill)
		before := contents(t, path)
		size, _ := os.Stat(path)
		started := time.Now()
		database, err := Open(t.Context(), path, WithKey(dbtest.Box()))
		if err != nil {
			t.Fatal(err)
		}
		took := time.Since(started)
		compare(t, before, dbtest.AsBefore(t, database, version), readAgain)
		dbtest.Check(t, database)
		database.Close()
		t.Logf("from version %d, %d messages, %d MB: %v", version, len(before["messages"]), size.Size()>>20, took.Round(time.Millisecond))
	}
}

// No column with a time has another form. A new one needs its entry in dbtest.Times, its type in sqlc.yaml, and a check.
func TestEveryTimeHasOneForm(t *testing.T) {
	t.Parallel()
	database, err := Open(t.Context(), dbtest.Filled(t, 53), WithKey(dbtest.Box()))
	if err != nil {
		t.Fatal(err)
	}
	dbtest.CheckAtEnd(t, database)
	days := []string{"mail_settings.reply_from", "mail_settings.reply_until", "schema_migrations.applied_at"} // the last one is read before an update
	like := regexp.MustCompile(`(^|_)(at|since|until|from|later|login|success|expires)$`)
	yaml, err := os.ReadFile("../../sqlc.yaml")
	if err != nil {
		t.Fatal(err)
	}
	tables, _ := dbtest.Tables(t, database)
	for _, table := range tables {
		for _, c := range dbtest.Rows(t, database, fmt.Sprintf(`SELECT name, type FROM pragma_table_xinfo('%s')`, table)) {
			column := strings.TrimPrefix(c["name"], "string ")
			name := table + "." + column
			if !slices.Contains(dbtest.Times[table], column) {
				if like.MatchString(column) && !slices.Contains(days, name) {
					t.Errorf("%s looks like a time, and is not in dbtest.Times", name)
				}
				continue
			}
			if c["type"] != "string INTEGER" {
				t.Errorf("%s is %s", name, c["type"])
			}
			if !strings.Contains(string(yaml), `"*.`+column+`"`) && !strings.Contains(string(yaml), name) {
				t.Errorf("%s has no type in sqlc.yaml", name)
			}
			if column == "listed_at" {
				continue // made of two others
			}
			var stored sql.NullInt64
			if err := database.QueryRow(fmt.Sprintf(`SELECT MAX("%s") FROM %s`, column, table)).Scan(&stored); err != nil {
				t.Errorf("%s: %v", name, err)
			}
			for _, wrong := range []string{"'2027-01-01T08:15:00.123Z'", "''", "1798791300"} {
				if wrong == "1798791300" && slices.Contains([]string{"messages.received_at", "addresses.last_at", "events.first_at", "events.last_at", "tasks.done_at", "drafts.updated_at"}, name) {
					continue // these can be from any time
				}
				if _, err := database.Exec(fmt.Sprintf(`UPDATE %s SET "%s" = %s`, table, column, wrong)); err == nil || !strings.Contains(err.Error(), "CHECK") {
					t.Errorf("%s takes %s: %v", name, wrong, err)
				}
			}
		}
	}
}
