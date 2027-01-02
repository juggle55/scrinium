// Package dbtest makes databases of earlier versions, filled with everything there is, and checks
// that a database is sound. It does not need package db, so that its tests can use this one.
package dbtest

import (
	"bytes"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/juggle55/scrinium/internal/secrets"
)

// Versions of the schema that are out there: that of the release v0.13.0, and the last one before
// the database was put in order (task 59), the one after that, and the last one before all times had one form (task 81). Released migrations never change, so the first ones
// make exactly the schema of that time.
var Versions = []int{33, 41, 43, 53}

func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// Old makes a database as a Scrinium with this schema version would have left it. Without
// foreign keys, rows can refer to nothing.
func Old(t testing.TB, version int) (path string) {
	t.Helper()
	_, self, _, _ := runtime.Caller(0)
	files, err := filepath.Glob(filepath.Join(filepath.Dir(self), "..", "migrations", "*.sql"))
	must(t, err)
	if len(files) < version {
		t.Fatalf("only %d migrations", len(files))
	}
	path = filepath.Join(t.TempDir(), "scrinium.db")
	database := open(t, path)
	defer database.Close()
	exec(t, database, `CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')))`)
	for i, file := range files[:version] {
		b, err := os.ReadFile(file)
		must(t, err)
		exec(t, database, string(b))
		exec(t, database, `INSERT INTO schema_migrations (version, name) VALUES (?, ?)`, i+1, filepath.Base(file))
	}
	return path
}

func open(t testing.TB, path string) *sql.DB {
	t.Helper()
	database, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=recursive_triggers(1)")
	must(t, err)
	database.SetMaxOpenConns(1)
	return database
}

// Exec runs statements in a database that nobody else has open.
func Exec(t testing.TB, path string, statements ...string) {
	t.Helper()
	database := open(t, path)
	defer database.Close()
	for _, s := range statements {
		exec(t, database, s)
	}
}

func exec(t testing.TB, database *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := database.Exec(query, args...); err != nil {
		t.Fatalf("%.200s: %v", query, err)
	}
}

// Filled is like Old, with two users who have something in every table of that version.
func Filled(t testing.TB, version int) (path string) {
	t.Helper()
	path = Old(t, version)
	database := open(t, path)
	defer database.Close()
	for user := 1; user <= 2; user++ {
		for _, s := range filling {
			if s.since <= version && (s.until == 0 || version <= s.until) {
				exec(t, database, s.sql, user)
			}
		}
	}
	for _, s := range sealed {
		if s.since <= version && (s.until == 0 || version <= s.until) {
			seal(t, database, s.table, s.column, s.id, s.context)
		}
	}
	for table, rows := range Contents(t, database) {
		if len(rows) == 0 && table != "tasks_to_read" { // what was read is gone
			t.Fatalf("%s has no rows in version %d: add some to filling", table, version)
		}
	}
	return path
}

// Box has the key for the secrets in the databases that Filled makes.
func Box() *secrets.Box {
	box, err := secrets.New(bytes.Repeat([]byte{42}, 32))
	if err != nil {
		panic(err)
	}
	return box
}

// sealed are the secrets that are bound to their row, with the context they had until 0043. What is
// in each is its context, so that a test can see where it comes from.
var sealed = []struct {
	table, column, id, context string
	since, until               int // versions of the schema
}{
	{"accounts", "secret_enc", "id", `'account:' || id || iif(oauth_provider IS NULL, ':secret', ':oauth:' || oauth_provider)`, 0, 43},
	{"dav_accounts", "password_enc", "user_id", `'dav:' || user_id || ':password'`, 0, 43},
	{"logins", "secret_enc", "id", `'login:' || id || ':password'`, 44, 0},
	{"subscriptions", "address_enc", "collection_id", `'calendar:' || collection_id || ':address'`, 0, 0},
	{"second_factors", "key_enc", "user_id", `'user:' || user_id || ':second-factor'`, 51, 0},
	{"pgp_keys", "key_enc", "id", `'user:' || user_id || ':pgp'`, 52, 0},
}

func seal(t testing.TB, database *sql.DB, table, column, key, origin string) {
	t.Helper()
	rows, err := database.Query(fmt.Sprintf(`SELECT %s, %s FROM %s`, key, origin, table))
	must(t, err)
	contexts := map[int64]string{}
	for rows.Next() {
		var id int64
		var context string
		must(t, rows.Scan(&id, &context))
		contexts[id] = context
	}
	must(t, rows.Err())
	rows.Close()
	for id, context := range contexts {
		value, err := Box().Seal([]byte(context), context)
		must(t, err)
		exec(t, database, fmt.Sprintf(`UPDATE %s SET %s = ? WHERE %s = ?`, table, column, key), value, id)
	}
}

type statement struct {
	since, until int // versions of the schema
	sql          string
}

// filling is for the user ?1, whose id is that of most of their things, too.
var filling = []statement{
	{0, 0, `INSERT INTO users (id, name, password_hash, created_at, language, theme, color_mode, contact_order, notify_detail, undo_seconds, reminders, time_zone, birthdays, birthdays_remind, passkey_handle, admin)
		VALUES (?1, 'user' || ?1, 'hash' || ?1, '2026-12-0' || ?1 || 'T00:00:00.000Z', 'de', 'contrast', 'dark', 'first', 'sender', 30, 1, 'Europe/Berlin', 1, 'dayBefore', randomblob(16), ?1 = 1)`},
	{44, 0, `INSERT INTO accounts (id, user_id, name, color, enabled, read_only, created_at, updated_at) VALUES (?1, ?1, 'Work', '#112233', 1, ?1 = 2, '2026-11-01T08:15:00.123Z', '2026-11-02T23:59:59.999Z'),
		(?1 + 4, ?1, 'Calendar', '#445566', 1, 0, '2026-11-01T08:15:00.123Z', '2026-11-02T23:59:59.999Z')`},
	{44, 0, `INSERT INTO logins (id, account_id, username, secret_enc) VALUES (?1, ?1, 'me', randomblob(40)), (?1 + 4, ?1 + 4, 'me', randomblob(40))`},
	{44, 0, `INSERT INTO mail_settings (account_id, login_id, email, imap_host, smtp_host, archive_folder, later_folder) VALUES (?1, ?1, 'me' || ?1 || '@example.test', 'imap.example.test', 'smtp.example.test', 'Old', 'Later')`},
	{44, 0, `INSERT INTO dav_settings (account_id, login_id, address) VALUES (?1 + 4, ?1 + 4, 'https://dav.example.test/')`},
	{44, 0, `INSERT INTO dav_collections (id, user_id, account_id, kind, path, name, color, read_only, sync_token, seen_token, hidden, user_read_only, subscribed)
		VALUES (?1 * 10, ?1, ?1 + 4, 'calendar', '/c/', 'Work', '#445566', 0, 't', 'u', 1, 0, 0), (?1 * 10 + 1, ?1, ?1 + 4, 'addressbook', '/a/', 'People', '', 0, 't', 'u', 0, 1, 0), (?1 * 10 + 2, ?1, NULL, 'calendar', 'subscribed:1', 'Holidays', '', 1, '', '', 0, 0, 1)`},
	{45, 0, `UPDATE accounts SET icon = 'music' WHERE id = ?1`},
	{50, 0, `INSERT INTO tags (user_id, keyword, name, color, position, hidden) VALUES (?1, 'tax', 'Tax', '#b5473a', 1, 0), (?1, '$label1', 'Important', '#8a5f0e', 2, 1)`},
	{48, 0, `INSERT INTO account_pictures (account_id, version, png) VALUES (?1, 'v', x'89504e47')`},
	{46, 0, `UPDATE users SET sync_folders_minutes = 15, sync_dav_minutes = 60, sync_feeds_minutes = 1440 WHERE id = ?1`},
	{0, 0, `INSERT INTO settings (key, value) VALUES ('something' || ?1, 'x')`},
	{0, 0, `INSERT OR IGNORE INTO push_key (id, key_enc) VALUES (1, x'0102')`},
	{0, 0, `INSERT INTO sessions (id, token_hash, user_id, created_at, last_seen_at, expires_at, user_agent, method, confirmed_at) VALUES (?1, randomblob(32), ?1, '2026-11-01T08:15:00.123Z', '2026-11-02T23:59:59.999Z', '2028-02-29T12:00:00.000Z', 'Firefox', 'passkey', '2026-11-04T00:00:00.001Z')`},
	{0, 0, `INSERT INTO passkeys (user_id, credential_id, public_key, algorithm, rp_id, counter, name, created_at) VALUES (?1, randomblob(16), x'07', -7, 'example.test', 5, 'Key', '2026-11-01T08:15:00.123Z')`},
	{51, 0, `INSERT INTO second_factors (user_id, key_enc, last_step, created_at) VALUES (?1, x'0a0b', 5, '2026-11-01T08:15:00.123Z')`},
	{52, 0, `INSERT INTO pgp_keys (user_id, fingerprint, public_key, key_enc, created_at) VALUES (?1, 'A', x'01', x'02', '2026-11-01T08:15:00.123Z')`},
	{52, 0, `INSERT INTO pgp_others (user_id, address, fingerprint, public_key, source, verified, added_at) VALUES (?1, 'friend@x.test', 'B', x'03', 'domain', 1, '2026-11-01T08:15:00.123Z')`},
	{51, 0, `INSERT INTO recovery_codes (user_id, code_hash) VALUES (?1, x'01'), (?1, x'02')`},
	{0, 0, `INSERT INTO browsers (user_id, token_hash, last_login) VALUES (?1, randomblob(32), '2026-11-01T08:15:00.123Z')`},
	{0, 0, `INSERT INTO user_invitations (user_id, token_hash, created_by, created_at, expires_at) VALUES (?1, randomblob(32), 1, '2026-11-01T08:15:00.123Z', '2026-11-02T23:59:59.999Z')`},
	{0, 41, `INSERT INTO push_devices (user_id, session_id, endpoint_hash, subscription_enc, contact, name, language, created_at, last_sent_at) VALUES (?1, ?1, randomblob(32), x'09', 'https://x.test', 'Phone', 'de', '2026-11-01T08:15:00.123Z', 'b')`},
	{42, 0, `INSERT INTO push_devices (user_id, session_id, endpoint_hash, subscription_enc, contact, name, language, created_at) VALUES (?1, ?1, randomblob(32), x'09', 'https://x.test', 'Phone', 'de', '2026-11-01T08:15:00.123Z')`},
	{0, 0, `INSERT INTO shown_reminders (user_id, mark, expires_at) VALUES (?1, randomblob(8), 1798791300)`},
	{41, 0, `INSERT INTO shown_reminders (user_id, mark, expires_at, at, again_at) VALUES (?1, randomblob(8), 1798791300, 1798618500, 1798618560)`},
	{0, 0, `UPDATE users SET reminders_since = 1798618500, reminders_checked_at = 1798618501 WHERE id = ?1 AND ?1 = 1`},
	{0, 0, `INSERT INTO image_senders (user_id, address) VALUES (?1, 'news@example.test')`},
	{0, 0, `INSERT INTO templates (user_id, name, subject, body, rich, updated_at) VALUES (?1, 'Thanks', 'Thank you', 'Body', '[]', '2026-11-01T08:15:00.123Z'), (?1, 'Plain', '', 'Text', NULL, '2026-11-02T23:59:59.999Z')`},
	{0, 0, `INSERT INTO unsubscribed (user_id, list, way, at) VALUES (?1, 'from:news@example.test', 'mail', '2026-11-01T08:15:00.123Z')`},
	{40, 0, `INSERT INTO not_duplicates (user_id, uid, other) VALUES (?1, 'a', 'b')`},

	{0, 43, `INSERT INTO accounts (id, user_id, display_name, email, color, imap_host, smtp_host, username, secret_enc, save_sent, archive_folder, auth_server, notify, save_drafts, read_only)
		VALUES (?1, ?1, 'Work', 'me' || ?1 || '@example.test', '#112233', 'imap.example.test', 'smtp.example.test', 'me', randomblob(40), 0, 'Old', 'mx.example.test', 0, 0, ?1 = 2)`},
	{0, 43, `INSERT INTO accounts (id, user_id, display_name, email, color, imap_host, smtp_host, smtp_port, smtp_security, username, auth_method, oauth_provider, secret_enc, enabled)
		VALUES (?1 + 4, ?1, 'Private', 'me' || ?1 || '@gmail.test', NULL, 'imap.gmail.com', 'smtp.gmail.com', 587, 'starttls', 'me@gmail.test', 'xoauth2', 'google', randomblob(40), 0)`},
	{0, 0, `UPDATE senders SET name = 'Me', signature = 'Yours' WHERE account_id = ?1`},
	{0, 0, `INSERT INTO senders (account_id, address, name, signature) VALUES (?1, 'other@example.test', NULL, 'Bye')`},
	{0, 0, `INSERT INTO addresses (account_id, addr, name, written, last_at) VALUES (?1, 'Friend@example.test', 'Friend', 1, '2026-12-01T10:00:00Z')`},
	{0, 0, `INSERT INTO mailboxes (id, account_id, name, delimiter, role, uidvalidity, uidnext, highestmodseq, last_synced_at)
		VALUES (?1 * 10, ?1, 'INBOX', '/', 'inbox', 7, 100, 12345, '2026-11-01T08:15:00.123Z'), (?1 * 10 + 1, ?1, 'Old', '/', 'archive', 8, 5, NULL, NULL), (?1 * 10 + 2, ?1, 'Other', NULL, NULL, NULL, NULL, NULL, NULL)`},
	{0, 41, `INSERT INTO messages (mailbox_id, uid, modseq, message_id, in_reply_to, thread_key, subject, from_name, from_addr, to_json, cc_json, sent_at, received_at, size, flags, seen, flagged, has_attachments, snippet, conversation)
		VALUES (?1 * 10, 1, 9, 'one@' || ?1, NULL, NULL, 'Caf' || char(233), 'Friend', 'friend@example.test', '[{"name":"","addr":"me@example.test"}]', '[]', '2026-12-01T09:59:00Z', '2026-12-01T10:00:00Z', 1234, '\Seen \Flagged', 1, 1, 1, 'Hello', ?1),
			(?1 * 10 + 1, 1, NULL, NULL, 'one@' || ?1, 'one@' || ?1, NULL, NULL, NULL, NULL, NULL, NULL, '2026-12-02T10:00:00Z', NULL, '', 0, 0, 0, NULL, ?1)`},
	{42, 0, `INSERT INTO messages (mailbox_id, uid, message_id, in_reply_to, thread_key, subject, from_name, from_addr, to_json, cc_json, received_at, size, flags, seen, flagged, has_attachments, snippet, conversation)
		VALUES (?1 * 10, 1, 'one@' || ?1, NULL, NULL, 'Caf' || char(233), 'Friend', 'friend@example.test', '[{"name":"","addr":"me@example.test"}]', '[]', '2026-12-01T10:00:00Z', 1234, '\Seen \Flagged', 1, 1, 1, 'Hello', ?1),
			(?1 * 10 + 1, 1, NULL, 'one@' || ?1, 'one@' || ?1, NULL, NULL, NULL, NULL, NULL, '2026-12-02T10:00:00Z', NULL, '', 0, 0, 0, NULL, ?1)`},
	{0, 0, `UPDATE messages SET received_at = '1969-12-31T23:59:59Z' WHERE mailbox_id = 21 AND ?1 = 2`}, // mail can say that
	{36, 0, `UPDATE messages SET returned_at = '2026-12-03T10:00:00.123Z' WHERE mailbox_id = ?1 * 10`},
	{0, 0, `INSERT INTO conversation_ids (account_id, message_id, conversation) VALUES (?1, 'one@' || ?1, ?1)`},
	{0, 0, `INSERT INTO seen_here (user_id, message_id) SELECT ?1, id FROM messages WHERE mailbox_id = ?1 * 10 + 1`},
	{36, 0, `INSERT INTO later (account_id, cached_id, message_id, home_id, since, due_at, state, told) VALUES (?1, 1, 'x', ?1 * 10, '2026-11-01T08:15:00.123Z', '2026-11-02T23:59:59.999Z', 'away', 0), (?1, 2, 'y', NULL, '2026-11-01T08:15:00.123Z', '2026-11-02T23:59:59.999Z', 'returning', 0), (?1, 3, 'z', NULL, '2026-11-01T08:15:00.123Z', '2026-11-02T23:59:59.999Z', 'back', 1)`},
	{36, 0, `INSERT INTO awaited (account_id, message_id, due_at, reminded) VALUES (?1, 'x', '2026-11-01T08:15:00.123Z', 1)`},

	{0, 0, `INSERT INTO drafts (id, user_id, account_id, sender_id, to_text, cc_text, bcc_text, subject, body, in_reply_to, refs, edited, created_at, updated_at, rich, message_id, version, copied, copy_digest, copy_at, notice, superseded_by, superseded_at, unsubscribes)
		VALUES (?1 * 10, ?1, ?1, (SELECT MAX(id) FROM senders WHERE account_id = ?1), 'a@x.test', 'b@x.test', 'c@x.test', 'Subject', 'Only here', 'r', 's t', 1, '2026-11-01T08:15:00.123Z', '2026-11-02T23:59:59.999Z', '[]', 'm', 4, 3, 'd', '2026-11-05T08:15:00.000Z', 'changedTwice', 0, '', ''),
			(?1 * 10 + 1, ?1, NULL, NULL, '', '', '', '', 'Half a sent', '', '', 1, '2026-11-01T08:15:00.123Z', '2026-11-02T23:59:59.999Z', NULL, '', 0, -1, '', '', '', ?1 * 10, '2026-11-06T08:15:00.500Z', 'list'),
			(?1 * 10 + 2, ?1, ?1, NULL, '', '', '', 'Tomorrow', 'Later', '', '', 1, '2026-11-01T08:15:00.123Z', '2026-11-02T23:59:59.999Z', NULL, '', 0, -1, '', '', 'copyUnknown', 0, '', '')`},
	{0, 0, `UPDATE drafts SET updated_at = '1969-12-31T23:59:59.999Z' WHERE id = 20 AND ?1 = 2`},
	{36, 0, `UPDATE drafts SET remind_after = 86400 WHERE id = ?1 * 10`},
	{36, 0, `UPDATE drafts SET remind_at = '2027-01-01T00:00:00.000Z' WHERE id = ?1 * 10 + 1`},
	{0, 0, `INSERT INTO uploads (draft_id, name, type, size, data, in_text, width) VALUES (?1 * 10, 'a.png', 'image/png', 100000, randomblob(100000), 1, 640)`},
	{0, 0, `INSERT INTO draft_copies (account_id, draft_id, message_id, digest, mailbox, uidvalidity, uid, adopted, later) VALUES (?1, ?1 * 10, 'm', 'd', 'Drafts', 3, 4, 1, '2026-11-07T08:15:00.120Z'), (?1, NULL, 'n', 'e', '', 0, 0, 0, '')`},
	{0, 41, `INSERT INTO outbox (user_id, account_id, draft_id, message_id, sender, recipients, subject, bcc_header, message, state, error, attempts, next_attempt_at, created_at, error_text, save_copy, send_at)
		VALUES (?1, ?1, ?1 * 10 + 2, 'm', 'me@example.test', '["a@x.test"]', 'Tomorrow', NULL, x'', 'queued', '', 0, '2026-11-01T08:15:00.123Z', '2026-11-02T23:59:59.999Z', '', 1, '2028-02-29T12:00:00.000Z'),
			(?1, ?1, NULL, 'n', 'me@example.test', '["a@x.test"]', 'Failed', x'42', x'48656c6c6f', 'failed', '', 3, '2026-11-01T08:15:00.123Z', '2026-11-02T23:59:59.999Z', '[{"code":"diskFull","text":"No"}]', 0, '')`},
	{42, 0, `INSERT INTO outbox (user_id, account_id, draft_id, message_id, sender, recipients, subject, bcc_header, message, state, attempts, next_attempt_at, created_at, error_text, save_copy, send_at)
		VALUES (?1, ?1, ?1 * 10 + 2, 'm', 'me@example.test', '["a@x.test"]', 'Tomorrow', NULL, x'', 'queued', 0, '2026-11-01T08:15:00.123Z', '2026-11-02T23:59:59.999Z', '', 1, '2028-02-29T12:00:00.000Z'),
			(?1, ?1, NULL, 'n', 'me@example.test', '["a@x.test"]', 'Failed', x'42', x'48656c6c6f', 'failed', 3, '2026-11-01T08:15:00.123Z', '2026-11-02T23:59:59.999Z', '[{"code":"diskFull","text":"No"}]', 0, '')`},

	{0, 43, `INSERT INTO dav_accounts (user_id, username, password_enc) VALUES (?1, 'me', randomblob(40))`},
	{0, 43, `INSERT INTO dav_collections (id, user_id, kind, path, name, color, read_only, sync_token, seen_token, hidden, user_read_only, subscribed)
		VALUES (?1 * 10, ?1, 'calendar', '/c/', 'Work', '#445566', 0, 't', 'u', 1, 0, 0), (?1 * 10 + 1, ?1, 'addressbook', '/a/', 'People', '', 0, 't', 'u', 0, 1, 0), (?1 * 10 + 2, ?1, 'calendar', 'subscribed:1', 'Holidays', '', 1, '', '', 0, 0, 1)`},
	{0, 0, `INSERT INTO subscriptions (collection_id, address_enc, host, next_at, remind) VALUES (?1 * 10 + 2, randomblob(40), 'example.test', 1798791300, 1)`},
	{0, 0, `UPDATE subscriptions SET last_success = '2026-11-08T08:15:00Z' WHERE collection_id = 12 AND ?1 = 1`},
	{0, 0, `INSERT INTO dav_objects (id, collection_id, path, etag, uid, data, unreadable) VALUES (?1 * 10, ?1 * 10, '/c/e', '1', 'e', 'BEGIN:VCALENDAR', 0), (?1 * 10 + 1, ?1 * 10 + 1, '/a/p', '2', 'p', 'BEGIN:VCARD', 0), (?1 * 10 + 2, ?1 * 10, '/c/t', '3', 't', 'BEGIN:VTODO', 0)`},
	{0, 0, `INSERT INTO events (object_id, collection_id, first_at, last_at) VALUES (?1 * 10, ?1 * 10, -86400 * ?1, iif(?1 = 1, NULL, 5))`},
	{0, 0, `INSERT INTO event_texts (id, object_id, key, repeats) VALUES (?1, ?1 * 10, '', 1)`},
	{0, 0, `INSERT INTO event_search (rowid, text) VALUES (?1, 'Birthday')`},
	{0, 0, `INSERT INTO contacts (object_id, collection_id, name, first_name, last_name, nickname, organization, phones, has_photo, birthday) VALUES (?1 * 10 + 1, ?1 * 10 + 1, 'A Friend', 'A', 'Friend', '', '', '["1"]', 0, '--12-10')`},
	{0, 0, `INSERT INTO contact_emails (object_id, position, addr, domain) VALUES (?1 * 10 + 1, 0, 'friend@example.test', 'example.test')`},
	{0, 0, `INSERT INTO contact_words (rowid, words) VALUES (?1 * 10 + 1, 'friend')`},
	{0, 0, `INSERT INTO contact_search (rowid, name) VALUES (?1 * 10 + 1, 'friend')`},
	{34, 0, `INSERT INTO tasks (object_id, collection_id, done, done_at, parent) VALUES (?1 * 10 + 2, ?1 * 10, ?1 = 1, iif(?1 = 1, 1798618500, 0), '')`},
	{34, 0, `INSERT INTO task_search (rowid, text) VALUES (?1 * 10 + 2, 'Milk')`},
	{39, 0, `INSERT INTO contact_groups (object_id, collection_id, name) VALUES (?1 * 10 + 1, ?1 * 10 + 1, 'Choir')`},
	{39, 0, `INSERT INTO contact_group_members (group_id, position, uid, addr) VALUES (?1 * 10 + 1, 0, 'x', '')`},
	{39, 0, `INSERT INTO contact_categories (object_id, name) VALUES (?1 * 10 + 1, 'Choir')`},
	{0, 0, `UPDATE users SET invitation_calendar = ?1 * 10 WHERE id = ?1`},

	// Both directions, once the second user is there.
	{0, 0, `INSERT INTO shares (owner_id, grantee_id, kind, account_id, permission, created_at, in_inbox) SELECT 2, 1, 'account', 2, 'write', '2026-11-01T08:15:00.123Z', 1 WHERE ?1 = 2`},
	{0, 0, `INSERT INTO shares (owner_id, grantee_id, kind, mailbox_id, permission, created_at) SELECT 1, 2, 'mailbox', 10, 'read', '2026-11-01T08:15:00.123Z' WHERE ?1 = 2`},
	{0, 0, `INSERT INTO shares (owner_id, grantee_id, kind, collection_id, permission, created_at, remind) SELECT 1, 2, 'calendar', 10, 'write', '2026-11-01T08:15:00.123Z', 1 WHERE ?1 = 2`},
	{53, 0, `INSERT INTO ended_shares (owner_id, account_id, grantee_id, folder, since, at) SELECT 1, 1, 2, 'Family', '2026-11-01T08:15:00.123Z', '2026-11-02T23:59:59.999Z' WHERE ?1 = 2`},
	{53, 0, `INSERT INTO seen_again (mailbox_id, message_id, user_id) VALUES (?1 * 10, 'one', ?1)`},
	{0, 0, `INSERT INTO share_log (at, owner_id, actor_id, actor_name, kind, target_id, target_name, action, count) VALUES ('2026-11-01T08:15:00.123Z', ?1, ?1, 'me', 'mailbox', 1, 'INBOX', 'seen', 2)`},
}

// Times are all columns with a time. Since 0054, each is in Unix milliseconds. What 0055 has moved is also there with its old table, for AsBefore.
var Times = map[string][]string{
	"accounts":         {"created_at", "updated_at"},
	"addresses":        {"last_at"},
	"awaited":          {"due_at"},
	"browsers":         {"last_login"},
	"draft_copies":     {"later"},
	"draft_sync":       {"copy_at", "superseded_at"},
	"drafts":           {"created_at", "updated_at", "copy_at", "superseded_at", "remind_at"},
	"ended_shares":     {"since", "at"},
	"events":           {"first_at", "last_at"},
	"later":            {"since", "due_at"},
	"mailboxes":        {"last_synced_at"},
	"messages":         {"received_at", "returned_at", "listed_at"},
	"outbox":           {"next_attempt_at", "created_at", "send_at"},
	"passkeys":         {"created_at", "last_used_at"},
	"pgp_keys":         {"created_at"},
	"pgp_others":       {"added_at"},
	"push_devices":     {"created_at"},
	"reminder_state":   {"reminders_since", "reminders_checked_at"},
	"second_factors":   {"created_at"},
	"sessions":         {"created_at", "last_seen_at", "expires_at", "confirmed_at"},
	"share_log":        {"at"},
	"shares":           {"created_at"},
	"shown_reminders":  {"expires_at", "at", "again_at"},
	"subscriptions":    {"next_at", "last_success"},
	"tasks":            {"done_at"},
	"templates":        {"updated_at"},
	"unsubscribed":     {"at"},
	"user_invitations": {"created_at", "expires_at", "used_at"},
	"users":            {"created_at", "updated_at", "reminders_since", "reminders_checked_at"},
}

// SameTime tells whether a value from before 0054 is the same time as one after it. Both are as in a Row.
func SameTime(old, new string) bool {
	kind, value, _ := strings.Cut(old, " ")
	want := "<nil> <nil>"
	switch kind {
	case "string":
		if t, err := time.Parse(time.RFC3339, value); err == nil {
			want = fmt.Sprint("int64 ", t.UnixMilli())
		} else if value != "" {
			return false
		}
	case "int64":
		if seconds, err := strconv.ParseInt(value, 10, 64); err != nil {
			return false
		} else if seconds != 0 {
			want = fmt.Sprint("int64 ", seconds*1000)
		}
	}
	return new == want
}

// Row is one row of a table, by the names of its columns.
type Row map[string]string

// Contents returns all rows of all tables but those that SQLite keeps for itself and those behind
// an index of texts. The ones of an index are its row ids, and its texts if it has any.
func Contents(t testing.TB, database *sql.DB) map[string][]Row {
	t.Helper()
	out := map[string][]Row{}
	tables, indexes := Tables(t, database)
	for _, table := range append(tables, indexes...) {
		columns := "*"
		if slices.Contains(indexes, table) {
			columns = "rowid, *"
		}
		out[table] = Rows(t, database, fmt.Sprintf(`SELECT %s FROM "%s"`, columns, table))
	}
	return out
}

// Rows returns what a query finds.
func Rows(t testing.TB, database *sql.DB, query string) []Row {
	t.Helper()
	rows, err := database.Query(query)
	if err != nil {
		t.Fatalf("%.200s: %v", query, err)
	}
	defer rows.Close()
	names, err := rows.Columns()
	must(t, err)
	out := []Row{}
	for rows.Next() {
		values, into := make([]any, len(names)), make([]any, len(names))
		for i := range values {
			into[i] = &values[i]
		}
		must(t, rows.Scan(into...))
		row := Row{}
		for i, name := range names {
			row[name] = fmt.Sprintf("%T %[1]v", values[i])
		}
		out = append(out, row)
	}
	must(t, rows.Err())
	return out
}

// Tables returns the names of the tables, and those of the indexes for searching texts.
func Tables(t testing.TB, database *sql.DB) (tables, indexes []string) {
	t.Helper()
	rows, err := database.Query(`SELECT name, sql LIKE 'CREATE VIRTUAL%' FROM sqlite_schema WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	must(t, err)
	defer rows.Close()
	for rows.Next() {
		var name string
		var virtual bool
		must(t, rows.Scan(&name, &virtual))
		if virtual {
			indexes = append(indexes, name)
		} else {
			tables = append(tables, name)
		}
	}
	must(t, rows.Err())
	return slices.DeleteFunc(tables, func(name string) bool {
		return slices.ContainsFunc(indexes, func(index string) bool { return strings.HasPrefix(name, index+"_") })
	}), indexes
}

// Check fails the test if a database is damaged, if a row refers to one that does not exist, or if
// an index of texts does not fit its rows.
func Check(t testing.TB, database *sql.DB) {
	t.Helper()
	var result string
	if err := database.QueryRow(`SELECT group_concat(integrity_check, '; ') FROM pragma_integrity_check`).Scan(&result); err != nil || result != "ok" {
		t.Errorf("the database is damaged: %s, %v", result, err)
	}
	var orphans sql.NullString
	if err := database.QueryRow(`SELECT group_concat(DISTINCT "table" || ' -> ' || parent) FROM pragma_foreign_key_check`).Scan(&orphans); err != nil || orphans.Valid {
		t.Errorf("rows refer to nothing: %s, %v", orphans.String, err)
	}
	_, indexes := Tables(t, database)
	for _, index := range indexes {
		if _, err := database.Exec(fmt.Sprintf(`INSERT INTO %s (%[1]s) VALUES ('integrity-check')`, index)); err != nil {
			t.Errorf("%s: %v", index, err)
		}
	}
}

// CheckAtEnd does this when a test and everything it has started is over. Call it right after
// opening the database, which it closes.
func CheckAtEnd(t testing.TB, database *sql.DB) {
	t.Helper()
	t.Cleanup(func() {
		defer database.Close()
		if !t.Failed() {
			Check(t, database)
		}
	})
}

// MailAccount returns the statements for an account that has only mail. Its login has the same id.
func MailAccount(id, user int64, address string) string {
	return fmt.Sprintf(`INSERT INTO accounts (id, user_id, name, color) VALUES (%[1]d, %[2]d, '%[3]s', '#1f4e79');
		INSERT INTO logins (id, account_id, username) VALUES (%[1]d, %[1]d, 'x');
		INSERT INTO mail_settings (account_id, login_id, email, imap_host, smtp_host) VALUES (%[1]d, %[1]d, '%[3]s', 'x', 'x');`, id, user, address)
}

// DAVAccount returns those for an account that has only calendars and contacts, on the built-in server.
func DAVAccount(id, user int64) string {
	return fmt.Sprintf(`INSERT INTO accounts (id, user_id, name, color) VALUES (%[1]d, %[2]d, 'Scrinium', '#1f4e79');
		INSERT INTO logins (id, account_id, username) VALUES (%[1]d, %[1]d, 'x');
		INSERT INTO dav_settings (account_id, login_id, builtin) VALUES (%[1]d, %[1]d, 1);`, id, user)
}

// AsBefore returns everything for comparing it with a database of an earlier version. Before 55, users and drafts have what 0055 has put into tables of their own. Before 44, it puts the tables that 0044 has cut anew together again, with their secrets opened in their
// new place. Those in the databases of Filled say where they come from.
func AsBefore(t testing.TB, database *sql.DB, version int) map[string][]Row {
	t.Helper()
	all := Contents(t, database)
	if version < 55 {
		all["users"] = Rows(t, database, `SELECT * FROM users AS u JOIN user_settings AS s ON s.user_id = u.id JOIN reminder_state AS r ON r.user_id = u.id ORDER BY u.id`)
		all["drafts"] = Rows(t, database, `SELECT * FROM drafts AS d JOIN draft_sync AS s ON s.draft_id = d.id ORDER BY d.id`)
	}
	if version > 43 {
		return all
	}
	const mail = `FROM accounts AS a JOIN mail_settings AS m ON m.account_id = a.id JOIN logins AS l ON l.id = m.login_id ORDER BY a.id`
	const dav = `FROM accounts AS a JOIN dav_settings AS d ON d.account_id = a.id JOIN logins AS l ON l.id = d.login_id ORDER BY a.user_id`
	all["accounts"] = Rows(t, database, `SELECT a.id, a.user_id, a.name AS display_name, m.email, a.color, a.enabled, a.read_only, a.created_at, a.updated_at, l.username, l.method AS auth_method,
		l.oauth_provider, m.imap_host, m.imap_port, m.imap_security, m.smtp_host, m.smtp_port, m.smtp_security, m.sieve_host, m.sieve_port, m.sieve_security, m.save_sent, m.save_drafts, m.notify,
		m.auth_server, m.archive_folder, m.later_folder, m.has_rules, m.reply_on, m.reply_from, m.reply_until `+mail)
	all["dav_accounts"] = Rows(t, database, `SELECT a.user_id, l.username `+dav)
	for table, query := range map[string]string{
		"accounts":     `SELECT l.id, l.secret_enc, COALESCE(l.oauth_provider, ''), 'account:' || a.id || iif(l.oauth_provider IS NULL, ':secret', ':oauth:' || l.oauth_provider) ` + mail,
		"dav_accounts": `SELECT l.id, l.secret_enc, '', 'dav:' || a.user_id || ':password' ` + dav,
	} {
		column := map[string]string{"accounts": "secret_enc", "dav_accounts": "password_enc"}[table]
		rows, err := database.Query(query)
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; rows.Next(); i++ {
			var id int64
			var sealed []byte
			var provider, was string
			if err := rows.Scan(&id, &sealed, &provider, &was); err != nil {
				t.Fatal(err)
			}
			place := fmt.Sprintf("login:%d:password", id)
			if provider != "" {
				place = fmt.Sprintf("login:%d:oauth:%s", id, provider)
			}
			all[table][i][column] = "nothing"
			if plain, err := Box().Open(sealed, place); err == nil {
				all[table][i][column] = string(plain)
				if string(plain) != was {
					t.Errorf("login %d has the secret %q, want %q", id, plain, was)
				}
			}
		}
		rows.Close()
	}
	writable := Rows(t, database, `SELECT read_only = 0 AND user_read_only = 0 AS writable FROM dav_collections`)
	for i, row := range all["dav_collections"] {
		row["writable"] = writable[i]["writable"]
	}
	return all
}
