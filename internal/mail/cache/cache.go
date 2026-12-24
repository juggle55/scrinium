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
	"strconv"
	"strings"

	"github.com/juggle55/scrinium/internal/db"
)

var (
	ErrNotFound  = errors.New("no such message")
	ErrNoFolder  = errors.New("no such folder")
	ErrBadCursor = errors.New("invalid cursor")
)

// Store reads and writes the cache.
type Store struct{ db *sql.DB }

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// Mailbox is a folder as shown in the sidebar.
type Mailbox struct {
	ID        int64  `json:"id"`
	AccountID int64  `json:"accountId"`
	Name      string `json:"name"`      // with all parent folders
	Delimiter string `json:"delimiter"` // separates parent folders in Name
	Role      Role   `json:"role"`
	Unread    int    `json:"unread"`
}

// Role is what a folder is for.
type Role string

const (
	Ordinary Role = "" // any other
	Inbox    Role = "inbox"
	Sent     Role = "sent"
	Drafts   Role = "drafts"
	Trash    Role = "trash"
	Junk     Role = "junk"
	Archive  Role = "archive"
)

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
		return Page{}, ErrNoFolder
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
	Role        Role // of the mailbox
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
	Role      Role
}

// Target finds a folder of a user.
func (s *Store) Target(ctx context.Context, userID, mailboxID int64) (Target, error) {
	return scanTarget(s.db.QueryRowContext(ctx, `
		SELECT b.id, b.account_id, b.name, COALESCE(b.role, '') FROM mailboxes AS b JOIN accounts AS a ON a.id = b.account_id
		WHERE b.id = ? AND a.user_id = ?`, mailboxID, userID))
}

// RoleTarget finds the folder with a role in an account of any user.
func (s *Store) RoleTarget(ctx context.Context, accountID int64, role Role) (Target, error) {
	return scanTarget(s.db.QueryRowContext(ctx,
		`SELECT id, account_id, name, role FROM mailboxes WHERE account_id = ? AND role = ? ORDER BY id`, accountID, role))
}

func scanTarget(row *sql.Row) (t Target, err error) {
	err = row.Scan(&t.ID, &t.AccountID, &t.Name, &t.Role)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNoFolder
	}
	return t, err
}

// SetArchive makes a folder the one for archiving. It keeps this role as long
// as it exists, see SyncFolders.
func (s *Store) SetArchive(ctx context.Context, t Target) error {
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE accounts SET archive_folder = ? WHERE id = ?`, t.Name, t.AccountID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `
			UPDATE mailboxes SET role = iif(id = ?1, 'archive', NULL) WHERE id = ?1 OR (account_id = ?2 AND role = 'archive')`,
			t.ID, t.AccountID)
		return err
	})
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
	start := escapeLike(query) + "%"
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
