// Package cache stores folders and message envelopes in SQLite. The IMAP
// server is the source of truth: everything here can be dropped and fetched
// again.
package cache

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

var (
	ErrNotFound  = errors.New("not in the cache")
	ErrBadCursor = errors.New("invalid cursor")
)

// Store reads and writes the cache.
type Store struct{ db *sql.DB }

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// --- for the API: always limited to one user ---------------------------------

// Mailbox is a folder as shown in the sidebar.
type Mailbox struct {
	ID        int64  `json:"id"`
	AccountID int64  `json:"accountId"`
	Name      string `json:"name"`
	Delimiter string `json:"delimiter"` // separates parent folders in Name
	Role      string `json:"role"`      // inbox, sent, ..., or empty
	Unread    int    `json:"unread"`
}

// Address is a name and an email address.
type Address struct {
	Name string `json:"name"`
	Addr string `json:"addr"`
}

// Message is one line in a message list.
type Message struct {
	ID             int64  `json:"id"`
	MailboxID      int64  `json:"mailboxId"`
	AccountID      int64  `json:"accountId"`
	Subject        string `json:"subject"`
	FromName       string `json:"fromName"`
	FromAddr       string `json:"fromAddr"`
	ReceivedAt     string `json:"receivedAt"`
	Seen           bool   `json:"seen"`
	Flagged        bool   `json:"flagged"`
	HasAttachments bool   `json:"hasAttachments"`
}

// Page is a part of a message list, newest first. NextCursor is empty on the
// last page.
type Page struct {
	Messages   []Message `json:"messages"`
	NextCursor string    `json:"nextCursor"`
}

// Mailboxes lists the folders of all accounts of a user.
func (s *Store) Mailboxes(ctx context.Context, userID int64) ([]Mailbox, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT b.id, b.account_id, b.name, COALESCE(b.delimiter, ''), COALESCE(b.role, ''),
			(SELECT COUNT(*) FROM messages AS m WHERE m.mailbox_id = b.id AND m.seen = 0)
		FROM mailboxes AS b JOIN accounts AS a ON a.id = b.account_id
		WHERE a.user_id = ?
		ORDER BY b.account_id, b.name`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Mailbox{}
	for rows.Next() {
		var b Mailbox
		if err := rows.Scan(&b.ID, &b.AccountID, &b.Name, &b.Delimiter, &b.Role, &b.Unread); err != nil {
			return nil, err
		}
		list = append(list, b)
	}
	return list, rows.Err()
}

const messageColumns = `m.id, m.mailbox_id, COALESCE(m.subject, ''), COALESCE(m.from_name, ''),
	COALESCE(m.from_addr, ''), m.received_at, m.seen, m.flagged, m.has_attachments`

// Messages lists the messages of one mailbox.
func (s *Store) Messages(ctx context.Context, userID, mailboxID int64, before string, limit int) (Page, error) {
	var ok bool
	err := s.db.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM mailboxes AS b JOIN accounts AS a ON a.id = b.account_id
		WHERE b.id = ? AND a.user_id = ?)`, mailboxID, userID).Scan(&ok)
	if err != nil {
		return Page{}, err
	}
	if !ok {
		return Page{}, ErrNotFound
	}
	return s.page(ctx, before, limit, `
		SELECT `+messageColumns+`, b.account_id
		FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id
		WHERE m.mailbox_id = ?`, mailboxID)
}

// UnifiedInbox lists the inbox messages of all enabled accounts of a user.
func (s *Store) UnifiedInbox(ctx context.Context, userID int64, before string, limit int) (Page, error) {
	return s.page(ctx, before, limit, `
		SELECT `+messageColumns+`, m.account_id
		FROM unified_inbox AS m
		WHERE m.account_id IN (SELECT id FROM accounts WHERE user_id = ?)`, userID)
}

func (s *Store) page(ctx context.Context, before string, limit int, query string, args ...any) (Page, error) {
	if before != "" {
		receivedAt, id, err := parseCursor(before)
		if err != nil {
			return Page{}, err
		}
		query += ` AND (m.received_at, m.id) < (?, ?)`
		args = append(args, receivedAt, id)
	}
	query += ` ORDER BY m.received_at DESC, m.id DESC LIMIT ?`
	rows, err := s.db.QueryContext(ctx, query, append(args, limit+1)...)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	p := Page{Messages: []Message{}}
	for rows.Next() {
		var m Message
		if err := rows.Scan(&m.ID, &m.MailboxID, &m.Subject, &m.FromName, &m.FromAddr, &m.ReceivedAt,
			&m.Seen, &m.Flagged, &m.HasAttachments, &m.AccountID); err != nil {
			return Page{}, err
		}
		p.Messages = append(p.Messages, m)
	}
	if len(p.Messages) > limit { // the extra row only tells that there is more
		p.Messages = p.Messages[:limit]
		last := p.Messages[limit-1]
		p.NextCursor = base64.RawURLEncoding.EncodeToString(fmt.Appendf(nil, "%s|%d", last.ReceivedAt, last.ID))
	}
	return p, rows.Err()
}

func parseCursor(cursor string) (receivedAt string, id int64, err error) {
	b, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return "", 0, ErrBadCursor
	}
	receivedAt, num, ok := strings.Cut(string(b), "|")
	if id, err = strconv.ParseInt(num, 10, 64); err != nil || !ok {
		return "", 0, ErrBadCursor
	}
	return receivedAt, id, nil
}

// Location is where a message is on the server, with what is cached about it.
type Location struct {
	ID          int64
	AccountID   int64
	MailboxID   int64
	Mailbox     string
	UIDValidity uint32
	UID         uint32
	Size        int64
	ReceivedAt  string
	Flags       Flags
	HasSnippet  bool
	Role        string // of the mailbox
	MessageID   string

	row []any // the values of rowColumns, to store the message elsewhere
}

// Seen reports whether the message is marked as read.
func (l Location) Seen() bool { return l.Flags.has(`\Seen`) }

// Locate finds a message of a user.
func (s *Store) Locate(ctx context.Context, userID, id int64) (Location, error) {
	list, err := s.LocateAll(ctx, userID, []int64{id})
	if err == nil && len(list) == 0 {
		err = ErrNotFound
	}
	if err != nil {
		return Location{ID: id}, err
	}
	return list[0], nil
}

// rowColumns is all of a message except where it is.
const rowColumns = `modseq, message_id, in_reply_to, thread_key, subject, from_name, from_addr, to_json, cc_json,
	sent_at, received_at, size, flags, seen, flagged, has_attachments, snippet`

var rowSize = strings.Count(rowColumns, ",") + 1

// LocateAll finds messages of a user. Unknown ones are left out.
func (s *Store) LocateAll(ctx context.Context, userID int64, ids []int64) ([]Location, error) {
	list, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT m.id, b.account_id, b.id, b.name, COALESCE(b.uidvalidity, 0), COALESCE(b.role, ''), m.uid, COALESCE(m.size, 0),
			m.received_at, m.flags, m.snippet IS NOT NULL, COALESCE(m.message_id, ''), `+rowColumns+`
		FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id JOIN accounts AS a ON a.id = b.account_id
		WHERE m.id IN (SELECT value FROM json_each(?)) AND a.user_id = ? ORDER BY m.id`, string(list), userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Location
	for rows.Next() {
		l := Location{row: make([]any, rowSize)}
		var flags string
		dest := []any{&l.ID, &l.AccountID, &l.MailboxID, &l.Mailbox, &l.UIDValidity, &l.Role, &l.UID, &l.Size,
			&l.ReceivedAt, &flags, &l.HasSnippet, &l.MessageID}
		for i := range l.row {
			dest = append(dest, &l.row[i])
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		l.Flags = strings.Fields(flags)
		out = append(out, l)
	}
	return out, rows.Err()
}

// Target is a folder that messages can be moved to.
type Target struct {
	ID        int64
	AccountID int64
	Name      string
	Role      string
}

// Target finds a folder of a user.
func (s *Store) Target(ctx context.Context, userID, mailboxID int64) (Target, error) {
	return scanTarget(s.db.QueryRowContext(ctx, `
		SELECT b.id, b.account_id, b.name, COALESCE(b.role, '') FROM mailboxes AS b JOIN accounts AS a ON a.id = b.account_id
		WHERE b.id = ? AND a.user_id = ?`, mailboxID, userID))
}

// RoleTarget finds the folder with a role in an account of any user.
func (s *Store) RoleTarget(ctx context.Context, accountID int64, role string) (Target, error) {
	return scanTarget(s.db.QueryRowContext(ctx,
		`SELECT id, account_id, name, role FROM mailboxes WHERE account_id = ? AND role = ? ORDER BY id`, accountID, role))
}

func scanTarget(row *sql.Row) (t Target, err error) {
	err = row.Scan(&t.ID, &t.AccountID, &t.Name, &t.Role)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return t, err
}

// SetArchive makes a folder the one for archiving. It keeps this role as long
// as it exists, see SyncFolders.
func (s *Store) SetArchive(ctx context.Context, t Target) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	if _, err := tx.ExecContext(ctx, `UPDATE accounts SET archive_folder = ? WHERE id = ?`, t.Name, t.AccountID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE mailboxes SET role = iif(id = ?1, 'archive', NULL) WHERE id = ?1 OR (account_id = ?2 AND role = 'archive')`,
		t.ID, t.AccountID); err != nil {
		return err
	}
	return tx.Commit()
}

// Move records that messages were moved to another folder, where they have
// new UIDs. They keep their ids. A sync may have noticed parts of the move
// already: it may have removed the message, or stored it again with a new id.
func (s *Store) Move(ctx context.Context, messages []Location, to Target, uidValidity uint32, uids map[int64]uint32) error {
	// Only matters if the folder was never synced. Otherwise it is the same.
	if _, err := s.db.ExecContext(ctx, `UPDATE mailboxes SET uidvalidity = ? WHERE id = ? AND uidvalidity IS NULL`,
		uidValidity, to.ID); err != nil {
		return err
	}
	// Replaces the message by its id, and a copy by its UID.
	_, err := s.each(ctx, len(messages), `INSERT OR REPLACE INTO messages (id, mailbox_id, uid, `+rowColumns+`)
		VALUES (?, ?, ?`+strings.Repeat(", ?", rowSize)+`)`,
		func(i int) []any {
			m := messages[i]
			return append([]any{m.ID, to.ID, uids[m.ID]}, m.row...)
		})
	return err
}

// SetSnippet stores the start of a message's text.
func (s *Store) SetSnippet(ctx context.Context, l Location, snippet string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE messages SET snippet = ? WHERE mailbox_id = ? AND uid = ?`, snippet, l.MailboxID, l.UID)
	return err
}

// Suggest finds addresses whose beginning, or that of a part of the name,
// matches. Those the user has written to come first.
func (s *Store) Suggest(ctx context.Context, userID int64, query string, limit int) ([]Address, error) {
	list := []Address{}
	if query = strings.TrimSpace(query); query == "" {
		return list, nil
	}
	start := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(query) + "%"
	rows, err := s.db.QueryContext(ctx, `
		SELECT x.name, x.addr, MAX(x.last_at) AS last FROM addresses AS x JOIN accounts AS a ON a.id = x.account_id
		WHERE a.user_id = ?1 AND (x.addr LIKE ?2 ESCAPE '\' OR x.addr LIKE '%@' || ?2 ESCAPE '\'
			OR x.name LIKE ?2 ESCAPE '\' OR x.name LIKE '% ' || ?2 ESCAPE '\')
		GROUP BY x.addr ORDER BY MAX(x.written) DESC, last DESC, x.addr LIMIT ?3`, userID, start, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var a Address
		var last string
		if err := rows.Scan(&a.Name, &a.Addr, &last); err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

// --- for the sync engine -----------------------------------------------------

// Folder is a folder found on the server.
type Folder struct {
	Name      string
	Delimiter string
	Role      string
}

// Bookmark is how far a mailbox is synced. Zero values mean "never".
type Bookmark struct {
	UIDValidity   uint32
	UIDNext       uint32
	HighestModSeq uint64
}

// SyncBox is a cached folder with its bookmark.
type SyncBox struct {
	ID int64
	Folder
	Bookmark
}

// Envelope is what the cache keeps of a message.
type Envelope struct {
	UID            uint32
	ModSeq         uint64
	MessageID      string
	InReplyTo      string
	ThreadKey      string
	Subject        string
	From           Address
	To, Cc         []Address
	SentAt         time.Time // zero if there is no valid Date header
	ReceivedAt     time.Time
	Size           int64
	Flags          Flags
	HasAttachments bool
}

// Flags are the IMAP flags of a message.
type Flags []string

func (f Flags) has(flag string) bool {
	return slices.ContainsFunc(f, func(s string) bool { return strings.EqualFold(s, flag) })
}

func (f Flags) String() string { return strings.Join(f, " ") }

// SyncFolders makes the cached folders match the server's. It returns all
// folders and the ids of those that appeared, disappeared or changed. The
// folder the user picked for archiving gets that role.
func (s *Store) SyncFolders(ctx context.Context, accountID int64, folders []Folder) (boxes []SyncBox, changed []int64, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit

	var archive string
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(archive_folder, '') FROM accounts WHERE id = ?`, accountID).Scan(&archive); err != nil {
		return nil, nil, err
	}
	if i := slices.IndexFunc(folders, func(f Folder) bool { return f.Name == archive }); i >= 0 && folders[i].Role == "" {
		for j := range folders {
			if folders[j].Role == "archive" {
				folders[j].Role = ""
			}
		}
		folders[i].Role = "archive"
	}

	old, err := syncBoxes(ctx, tx, accountID)
	if err != nil {
		return nil, nil, err
	}
	for _, b := range old {
		if !slices.ContainsFunc(folders, func(f Folder) bool { return f.Name == b.Name }) {
			if _, err := tx.ExecContext(ctx, `DELETE FROM mailboxes WHERE id = ?`, b.ID); err != nil {
				return nil, nil, err
			}
			changed = append(changed, b.ID)
		}
	}
	for _, f := range folders {
		i := slices.IndexFunc(old, func(b SyncBox) bool { return b.Name == f.Name })
		if i >= 0 && old[i].Folder == f {
			continue
		}
		var id int64
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO mailboxes (account_id, name, delimiter, role) VALUES (?, ?, ?, NULLIF(?, ''))
			ON CONFLICT (account_id, name) DO UPDATE SET delimiter = excluded.delimiter, role = excluded.role
			RETURNING id`, accountID, f.Name, f.Delimiter, f.Role).Scan(&id); err != nil {
			return nil, nil, err
		}
		changed = append(changed, id)
	}
	if boxes, err = syncBoxes(ctx, tx, accountID); err != nil {
		return nil, nil, err
	}
	return boxes, changed, tx.Commit()
}

func syncBoxes(ctx context.Context, tx *sql.Tx, accountID int64) ([]SyncBox, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT id, name, COALESCE(delimiter, ''), COALESCE(role, ''),
			COALESCE(uidvalidity, 0), COALESCE(uidnext, 0), COALESCE(highestmodseq, 0)
		FROM mailboxes WHERE account_id = ? ORDER BY id`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SyncBox
	for rows.Next() {
		var b SyncBox
		if err := rows.Scan(&b.ID, &b.Name, &b.Delimiter, &b.Role, &b.UIDValidity, &b.UIDNext, &b.HighestModSeq); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// Bookmark reads the current bookmark of a mailbox.
func (s *Store) Bookmark(ctx context.Context, mailboxID int64) (b Bookmark, err error) {
	err = s.db.QueryRowContext(ctx, `
		SELECT COALESCE(uidvalidity, 0), COALESCE(uidnext, 0), COALESCE(highestmodseq, 0)
		FROM mailboxes WHERE id = ?`, mailboxID).Scan(&b.UIDValidity, &b.UIDNext, &b.HighestModSeq)
	return b, err
}

// SetBookmark records that a mailbox is synced up to b.
func (s *Store) SetBookmark(ctx context.Context, mailboxID int64, b Bookmark) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE mailboxes SET uidvalidity = ?, uidnext = ?, highestmodseq = NULLIF(?, 0), last_synced_at = ?
		WHERE id = ?`, b.UIDValidity, b.UIDNext, int64(b.HighestModSeq), formatTime(time.Now()), mailboxID)
	return err
}

// LastSynced returns when any folder of an account was last synced, or "".
func (s *Store) LastSynced(ctx context.Context, accountID int64) (at string, err error) {
	err = s.db.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(last_synced_at), '') FROM mailboxes WHERE account_id = ?`, accountID).Scan(&at)
	return at, err
}

// Clear forgets all messages and the bookmark of a mailbox.
func (s *Store) Clear(ctx context.Context, mailboxID int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	if _, err := tx.ExecContext(ctx, `DELETE FROM messages WHERE mailbox_id = ?`, mailboxID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE mailboxes SET uidvalidity = NULL, uidnext = NULL, highestmodseq = NULL WHERE id = ?`, mailboxID); err != nil {
		return err
	}
	return tx.Commit()
}

// Count returns the number of cached messages in a mailbox.
func (s *Store) Count(ctx context.Context, mailboxID int64) (n int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM messages WHERE mailbox_id = ?`, mailboxID).Scan(&n)
	return n, err
}

// UIDs returns the UIDs of all cached messages in a mailbox.
func (s *Store) UIDs(ctx context.Context, mailboxID int64) (map[uint32]struct{}, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT uid FROM messages WHERE mailbox_id = ?`, mailboxID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	uids := map[uint32]struct{}{}
	for rows.Next() {
		var uid uint32
		if err := rows.Scan(&uid); err != nil {
			return nil, err
		}
		uids[uid] = struct{}{}
	}
	return uids, rows.Err()
}

// Save adds messages. For known ones only the flags are updated, the rest of
// a message never changes in IMAP. It reports whether anything changed.
func (s *Store) Save(ctx context.Context, mailboxID int64, messages []Envelope) (changed bool, err error) {
	if err := s.saveAddresses(ctx, mailboxID, messages); err != nil {
		return false, err
	}
	return s.each(ctx, len(messages), `
		INSERT INTO messages (mailbox_id, uid, modseq, message_id, in_reply_to, thread_key, subject, from_name, from_addr,
			to_json, cc_json, sent_at, received_at, size, flags, seen, flagged, has_attachments)
		VALUES (?, ?, NULLIF(?, 0), NULLIF(?, ''), NULLIF(?, ''), NULLIF(?, ''), ?, ?, ?, ?, ?, NULLIF(?, ''), ?, ?, ?, ?, ?, ?)
		ON CONFLICT (mailbox_id, uid) DO UPDATE SET
			modseq = excluded.modseq, flags = excluded.flags, seen = excluded.seen, flagged = excluded.flagged
		WHERE flags <> excluded.flags`,
		func(i int) []any {
			m := messages[i]
			var sent string
			if !m.SentAt.IsZero() {
				sent = formatTime(m.SentAt)
			}
			return []any{mailboxID, m.UID, int64(m.ModSeq), m.MessageID, m.InReplyTo, m.ThreadKey, m.Subject, m.From.Name, m.From.Addr,
				addressJSON(m.To), addressJSON(m.Cc), sent, formatTime(m.ReceivedAt), m.Size,
				m.Flags.String(), m.Flags.has(`\Seen`), m.Flags.has(`\Flagged`), m.HasAttachments}
		})
}

// FlagUpdate is the current flags of a message.
type FlagUpdate struct {
	UID    uint32
	ModSeq uint64
	Flags  Flags
}

// UpdateFlags changes the flags of cached messages and ignores others. It
// reports whether anything changed.
func (s *Store) UpdateFlags(ctx context.Context, mailboxID int64, updates []FlagUpdate) (changed bool, err error) {
	return s.each(ctx, len(updates), `
		UPDATE messages SET modseq = NULLIF(?, 0), flags = ?, seen = ?, flagged = ?
		WHERE mailbox_id = ? AND uid = ? AND flags <> ?`,
		func(i int) []any {
			u := updates[i]
			flags := u.Flags.String()
			return []any{int64(u.ModSeq), flags, u.Flags.has(`\Seen`), u.Flags.has(`\Flagged`), mailboxID, u.UID, flags}
		})
}

// saveAddresses remembers who appears in messages, to suggest them as
// recipients. Senders of junk mail are of no interest.
func (s *Store) saveAddresses(ctx context.Context, mailboxID int64, messages []Envelope) error {
	type seen struct {
		Address
		at       string
		receiver bool
	}
	var all []seen
	for _, m := range messages {
		at := formatTime(m.ReceivedAt)
		all = append(all, seen{m.From, at, false})
		for _, a := range slices.Concat(m.To, m.Cc) {
			all = append(all, seen{a, at, true})
		}
	}
	all = slices.DeleteFunc(all, func(a seen) bool { return !strings.Contains(a.Addr, "@") })
	_, err := s.each(ctx, len(all), `
		INSERT INTO addresses (account_id, addr, name, written, last_at)
		SELECT account_id, ?, ?, ? AND COALESCE(role, '') = 'sent', ? FROM mailboxes
		WHERE id = ? AND COALESCE(role, '') <> 'junk'
		ON CONFLICT (account_id, addr) DO UPDATE SET
			name = iif(name = '' OR (excluded.name <> '' AND excluded.last_at > last_at), excluded.name, name),
			written = MAX(written, excluded.written), last_at = MAX(last_at, excluded.last_at)
		WHERE excluded.last_at > last_at OR excluded.written > written OR name = ''`,
		func(i int) []any { return []any{all[i].Addr, all[i].Name, all[i].receiver, all[i].at, mailboxID} })
	return err
}

// each runs one statement n times in a transaction and reports whether any
// row changed.
func (s *Store) each(ctx context.Context, n int, query string, args func(i int) []any) (changed bool, err error) {
	if n == 0 {
		return false, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback() //nolint:errcheck // no-op after Commit
	stmt, err := tx.PrepareContext(ctx, query)
	if err != nil {
		return false, err
	}
	defer stmt.Close()
	for i := range n {
		res, err := stmt.ExecContext(ctx, args(i)...)
		if err != nil {
			return false, err
		}
		if rows, err := res.RowsAffected(); err != nil {
			return false, err
		} else if rows > 0 {
			changed = true
		}
	}
	return changed, tx.Commit()
}

// Delete removes messages that are gone from the server.
func (s *Store) Delete(ctx context.Context, mailboxID int64, uids []uint32) error {
	list, err := json.Marshal(uids)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx,
		`DELETE FROM messages WHERE mailbox_id = ? AND uid IN (SELECT value FROM json_each(?))`, mailboxID, string(list))
	return err
}

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func addressJSON(list []Address) string {
	if list == nil {
		list = []Address{}
	}
	b, _ := json.Marshal(list) // cannot fail for strings
	return string(b)
}
