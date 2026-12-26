package main

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/auth"
	"github.com/juggle55/scrinium/internal/backup"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/secrets"
)

// backups runs the commands for a database with alice, who has a sealed password, a
// message on its way and a calendar.
type backups struct {
	t          *testing.T
	cli        backupCLI
	out, notes bytes.Buffer
	dir        string
}

func newBackups(t *testing.T) *backups {
	t.Helper()
	b := &backups{t: t, dir: t.TempDir()}
	b.cli = backupCLI{database: filepath.Join(b.dir, "scrinium.db"), out: &b.out, notes: &b.notes,
		now: func() time.Time { return time.Date(2026, 12, 26, 15, 30, 0, 0, time.UTC) }}
	var err error
	if b.cli.box, err = secrets.New(bytes.Repeat([]byte{7}, 32)); err != nil {
		t.Fatal(err)
	}
	b.with(func(database *sql.DB) {
		if _, _, err := auth.New(database).Create(t.Context(), auth.NewUser{Name: "alice", Password: testPassword}); err != nil {
			t.Fatal(err)
		}
		sealed, _ := b.cli.box.Seal([]byte("secret"), "account:1:secret")
		b.exec(database, `INSERT INTO accounts (id, user_id, display_name, email, imap_host, smtp_host, username, secret_enc) VALUES (1, 1, '', 'marked@example.test', '', '', '', ?)`, sealed)
		b.exec(database, `INSERT INTO outbox (user_id, account_id, message_id, sender, recipients, subject, message, next_attempt_at, created_at) VALUES (1, 1, '', '', '[]', 'Marked subject', x'00', '', '')`)
		b.exec(database, `INSERT INTO dav_accounts (user_id, username, password_enc) VALUES (1, 'alice', ?)`, sealed)
		b.exec(database, `INSERT INTO dav_collections (id, user_id, kind, path, name, color, read_only) VALUES (1, 1, 'calendar', '/c/', 'Work', '', 0)`)
		b.exec(database, `INSERT INTO dav_objects (collection_id, path, etag, uid, data) VALUES (1, '/c/a', '', 'a', ?)`,
			"BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:a\r\nDTSTART:20261224T180000Z\r\nSUMMARY:Dinner\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n")
	})
	return b
}

func (b *backups) with(do func(database *sql.DB)) {
	b.t.Helper()
	database, err := db.Open(b.t.Context(), b.cli.database)
	if err != nil {
		b.t.Fatal(err)
	}
	defer database.Close()
	do(database)
}

func (b *backups) exec(database *sql.DB, query string, args ...any) {
	b.t.Helper()
	if _, err := database.Exec(query, args...); err != nil {
		b.t.Fatal(err)
	}
}

func (b *backups) run(input io.Reader, args ...string) error {
	b.t.Helper()
	b.out.Reset()
	b.notes.Reset()
	b.cli.in = input
	run, err := b.cli.parse(args)
	if err == nil {
		err = run(b.t.Context())
	}
	for _, unfinished := range []string{"backup-*", "restore-*"} {
		if left, _ := filepath.Glob(filepath.Join(b.dir, unfinished)); len(left) > 0 {
			b.t.Errorf("%v left %v behind", args, left)
		}
	}
	return err
}

func (b *backups) says(want ...string) {
	b.t.Helper()
	for _, w := range want {
		if !strings.Contains(b.notes.String(), w) {
			b.t.Errorf("%q is missing in:\n%s", w, &b.notes)
		}
	}
	if strings.Contains(strings.ToLower(b.notes.String()), "marked") {
		b.t.Errorf("shows an address or a subject:\n%s", &b.notes)
	}
}

func TestBackupCommandsNeedTheRightArguments(t *testing.T) {
	for _, line := range []string{"backup a b", "backup -", "backup --yes", "restore", "restore --yes", "restore a b", "restore --no a", "export", "export alice", "export --from a", "export --from a b c"} {
		if _, err := new(backupCLI).parse(strings.Fields(line)); err == nil || err.Error() != backupUsage {
			t.Errorf("%s: %v", line, err)
		}
	}
}

func TestBackupAndRestoreCommands(t *testing.T) {
	b := newBackups(t)
	file := filepath.Join(t.TempDir(), "copy.db")
	b.with(func(*sql.DB) { // while Scrinium runs
		if err := b.run(nil, "backup", file); err != nil {
			t.Fatal(err)
		}
		b.says("made and checked: 1 user")
		if err := b.run(nil, "restore", file); err == nil || !strings.Contains(err.Error(), "running") {
			t.Errorf("restored while it runs: %v", err)
		}
	})

	for _, answer := range []string{"", "y\n", "no\n"} {
		if err := b.run(strings.NewReader(answer), "restore", file); err == nil || err.Error() != "nothing was changed" {
			t.Errorf("answer %q: %v", answer, err)
		}
		b.says("Backup made 20", "1 user", "The secret key fits.")
	}
	if err := b.run(strings.NewReader("yes\n"), "restore", file); err != nil {
		t.Fatal(err)
	}
	b.says("scrinium-before-2026-12-26-153000.db", "1 message in the outbox")
	b.with(func(database *sql.DB) {
		var state string
		if err := database.QueryRow(`SELECT state FROM outbox`).Scan(&state); err != nil || state != "unclear" {
			t.Errorf("state = %s, %v", state, err)
		}
	})
}

func TestBackupThroughAPipe(t *testing.T) {
	b := newBackups(t)
	b.cli.terminal = true
	if err := b.run(nil, "backup"); !errors.Is(err, errTerminal) {
		t.Errorf("wrote to a terminal: %v", err)
	}
	b.cli.terminal = false
	if err := b.run(nil, "backup"); err != nil {
		t.Fatal(err)
	}
	data := bytes.Clone(b.out.Bytes())

	b.with(func(*sql.DB) {
		if err := b.run(bytes.NewReader(data), "restore", "-"); err != nil {
			t.Errorf("only looking at it, while Scrinium runs: %v", err)
		}
		b.says("Nothing was changed")
		if err := b.run(bytes.NewReader(data), "restore", "--yes", "-"); err == nil {
			t.Error("restored while it runs")
		}
	})
	if err := b.run(bytes.NewReader(data), "restore", "--yes", "-"); err != nil || !strings.HasPrefix(b.out.String(), "backup restored") {
		t.Errorf("%q, %v", &b.out, err)
	}
	if err := b.run(bytes.NewReader(data[:len(data)/2]), "restore", "--yes", "-"); !errors.Is(err, backup.ErrDamaged) {
		t.Errorf("a file that is cut off: %v", err)
	}
}

func TestRestoreSaysWhetherTheKeyFits(t *testing.T) {
	b := newBackups(t)
	if err := b.run(nil, "backup"); err != nil {
		t.Fatal(err)
	}
	data := bytes.Clone(b.out.Bytes())
	other, _ := secrets.New(bytes.Repeat([]byte{8}, 32))
	for want, box := range map[string]*secrets.Box{"does not fit 2 of 2": other, "no secret key is set": nil} {
		b.cli.box = box
		if err := b.run(bytes.NewReader(data), "restore", "-"); err != nil {
			t.Error(err)
		}
		b.says(want)
	}
}

func TestExportFromABackup(t *testing.T) {
	b := newBackups(t)
	file := filepath.Join(t.TempDir(), "copy.db")
	if err := b.run(nil, "backup", file); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(file)
	if err := os.Chmod(file, 0o400); err != nil {
		t.Fatal(err)
	}
	// As after losing the calendar server: the sync has emptied it here.
	b.with(func(database *sql.DB) { b.exec(database, `DELETE FROM dav_collections`) })
	if err := b.run(nil, "export", "--from", file, "Alice"); err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(b.out.Bytes()), int64(b.out.Len()))
	if err != nil || len(archive.File) != 1 || archive.File[0].Name != "Work.ics" {
		t.Fatalf("%v, %v", archive, err)
	}
	f, _ := archive.File[0].Open()
	if text, _ := io.ReadAll(f); !bytes.Contains(text, []byte("SUMMARY:Dinner")) {
		t.Errorf("file:\n%s", text)
	}
	if after, _ := os.ReadFile(file); !bytes.Equal(before, after) {
		t.Error("the backup has changed")
	}
	if err := b.run(nil, "export", "--from", file, "bob"); !errors.Is(err, auth.ErrUserNotFound) {
		t.Errorf("someone unknown: %v", err)
	}
}
