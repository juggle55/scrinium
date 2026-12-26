// Package cache stores folders and message envelopes in SQLite. The IMAP
// server is the source of truth: everything here can be dropped and fetched
// again.
package cache

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/mail/cache/queries"
)

var (
	ErrNotFound  = errors.New("no such message")
	ErrNoFolder  = errors.New("no such folder")
	ErrBadCursor = errors.New("invalid cursor")
)

// Store reads and writes the cache.
type Store struct {
	db *sql.DB
	q  *queries.Queries
	// reader is 0 for the owner, see ReadBy.
	reader int64
}

func NewStore(db *sql.DB) *Store { return &Store{db: db, q: queries.New(db)} }

// Mailbox is a folder as shown in the sidebar.
type Mailbox struct {
	ID        int64  `json:"id"`
	AccountID int64  `json:"accountId"`
	Name      string `json:"name"`      // with all parent folders
	Delimiter string `json:"delimiter"` // separates parent folders in Name
	Role      Role   `json:"role"`
	Unread    int    `json:"unread"`
	// Shared means that it belongs to someone else. ReceivedShare says to whom.
	Shared bool `json:"shared,omitempty"`
	// OnlyRead is only set for shared ones. The user's own accounts say it themselves.
	OnlyRead bool `json:"onlyRead,omitempty"`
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
	ID         int64  `json:"id"`
	MailboxID  int64  `json:"mailboxId"`
	AccountID  int64  `json:"accountId"`
	Subject    string `json:"subject"`
	FromName   string `json:"fromName"`
	FromAddr   string `json:"fromAddr"`
	ReceivedAt string `json:"receivedAt"`
	// Seen means that the server or this user says so, see MarkHere.
	Seen bool `json:"seen"`
	// SeenOnServer is what the server says. In a read-only account, only the others
	// can be marked as unread.
	SeenOnServer   bool `json:"seenOnServer,omitempty"`
	Flagged        bool `json:"flagged"`
	HasAttachments bool `json:"hasAttachments"`
	// Snippet is the start of the text. The sync fills it in later than the rest.
	Snippet string `json:"snippet"`
	// Conversation is missing in lists of single messages.
	Conversation *Conversation `json:"conversation,omitempty"`

	conversation int64
	noPreview    bool // see NeedsPreview
}

// seenHere is a condition for the message m, with the user as its parameter. In the
// .sql files, it is written out.
const seenHere = `EXISTS (SELECT 1 FROM seen_here AS h WHERE h.message_id = m.id AND h.user_id = ?)`

// Page is a part of a message list, newest first. NextCursor is empty on the
// last page.
type Page struct {
	Messages   []Message `json:"messages"`
	NextCursor string    `json:"nextCursor"`
}

// ReadBy returns a Store for someone who reads what others share with them. What a method
// takes as the user is still the owner. This one decides what counts as read, and which
// messages of a conversation there are. Without it, that is the owner.
func (s *Store) ReadBy(userID int64) *Store {
	reading := *s
	reading.reader = userID
	return &reading
}

func (s *Store) readerOr(owner int64) int64 { return cmp.Or(s.reader, owner) }

// Mailboxes lists the folders of all accounts of a user, and then those that others share
// with them.
func (s *Store) Mailboxes(ctx context.Context, userID int64) ([]Mailbox, error) {
	rows, err := s.q.Mailboxes(ctx, userID)
	if err != nil {
		return nil, err
	}
	list := []Mailbox{}
	for _, b := range rows {
		list = append(list, Mailbox{ID: b.ID, AccountID: b.AccountID, Name: b.Name, Delimiter: b.Delimiter, Role: Role(b.Role), Unread: int(b.Unread)})
	}
	shared, err := s.q.SharedMailboxes(ctx, userID)
	for _, b := range shared {
		list = append(list, Mailbox{
			ID: b.ID, AccountID: b.AccountID, Name: b.Name, Delimiter: b.Delimiter, Role: Role(b.Role), Unread: int(b.Unread), Shared: true, OnlyRead: !b.Writable,
		})
	}
	return list, err
}

// messageColumns have the user as their parameter.
const messageColumns = `m.id, m.mailbox_id, COALESCE(m.subject, ''), COALESCE(m.from_name, ''),
	COALESCE(m.from_addr, ''), m.received_at, m.seen, ` + seenHere + `, m.flagged, m.has_attachments, COALESCE(m.snippet, ''), m.snippet IS NULL, COALESCE(m.conversation, -m.id)`

// Messages lists the messages of one mailbox, or its conversations.
func (s *Store) Messages(ctx context.Context, userID, mailboxID int64, grouped bool, before string, limit int) (Page, error) {
	ok, err := s.q.HasMailbox(ctx, queries.HasMailboxParams{ID: mailboxID, UserID: userID})
	if err != nil {
		return Page{}, err
	}
	if !ok {
		return Page{}, ErrNoFolder
	}
	p, err := s.folder(ctx, userID, mailboxID, grouped, before, limit)
	if err == nil && grouped {
		err = s.describe(ctx, userID, &p, true)
	}
	return p, err
}

// folder lists messages of a mailbox without describing conversations.
func (s *Store) folder(ctx context.Context, userID, mailboxID int64, grouped bool, before string, limit int) (Page, error) {
	query := `SELECT ` + messageColumns + `, b.account_id
		FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id
		WHERE m.mailbox_id = ?`
	if grouped {
		query += newestOnly
	}
	return s.page(ctx, before, limit, query, s.readerOr(userID), mailboxID)
}

// cut makes a page of messages, of which the ones after limit only tell that
// there are more.
func cut(messages []Message, limit int) Page {
	p := Page{Messages: messages}
	if len(messages) > limit {
		p.Messages = messages[:limit]
		last := messages[limit-1]
		p.NextCursor = base64.RawURLEncoding.EncodeToString(fmt.Appendf(nil, "%s|%d", last.ReceivedAt, last.ID))
	}
	return p
}

// page adds the place in the list to a query for messageColumns and the account. These
// queries are not in a .sql file, because a search puts its conditions together, and
// so do the lists: with or without conversations, from the start or a later place.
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
	list := []Message{}
	for rows.Next() {
		var m Message
		var server, here bool
		if err := rows.Scan(&m.ID, &m.MailboxID, &m.Subject, &m.FromName, &m.FromAddr, &m.ReceivedAt, &server, &here, &m.Flagged,
			&m.HasAttachments, &m.Snippet, &m.noPreview, &m.conversation, &m.AccountID); err != nil {
			return Page{}, err
		}
		m.Seen, m.SeenOnServer = server || here, server
		list = append(list, m)
	}
	return cut(list, limit), rows.Err()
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

	stored queries.Message // to store the message elsewhere
}

// Seen reports whether the message is marked as read on the server.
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

// LocateAll finds messages of a user. Unknown ones are left out.
func (s *Store) LocateAll(ctx context.Context, userID int64, ids []int64) ([]Location, error) {
	list, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := s.q.Locate(ctx, queries.LocateParams{IDs: string(list), UserID: userID})
	var out []Location
	for _, r := range rows {
		m := r.Message
		out = append(out, Location{
			ID: m.ID, AccountID: r.AccountID, MailboxID: m.MailboxID, Mailbox: r.Mailbox, UIDValidity: uint32(r.UIDValidity), UID: m.UID,
			Size: m.Size.Int64, ReceivedAt: m.ReceivedAt, Flags: strings.Fields(m.Flags), HasSnippet: m.Snippet.String != "", Role: Role(r.Role),
			MessageID: m.MessageID.String, stored: m,
		})
	}
	return out, err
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
	return target(s.q.Target(ctx, queries.TargetParams{ID: mailboxID, UserID: userID}))
}

// RoleTarget finds the folder with a role in an account of any user.
func (s *Store) RoleTarget(ctx context.Context, accountID int64, role Role) (Target, error) {
	t, err := s.q.RoleTarget(ctx, queries.RoleTargetParams{AccountID: accountID, Role: string(role)})
	return target(queries.TargetRow(t), err)
}

func target(t queries.TargetRow, err error) (Target, error) {
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNoFolder
	}
	return Target{ID: t.ID, AccountID: t.AccountID, Name: t.Name, Role: Role(t.Role)}, err
}

// SetArchive makes a folder the one for archiving. It keeps this role as long
// as it exists, see SyncFolders.
func (s *Store) SetArchive(ctx context.Context, t Target) error {
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.SetArchiveFolder(ctx, queries.SetArchiveFolderParams{ArchiveFolder: text(t.Name), ID: t.AccountID}); err != nil {
			return err
		}
		return q.SetArchiveRole(ctx, queries.SetArchiveRoleParams{ID: t.ID, AccountID: t.AccountID})
	})
}

// Move records that messages were moved to another folder, where they have
// new UIDs. They keep their ids. A sync may have noticed parts of the move
// already: it may have removed the message, or stored it again with a new id.
func (s *Store) Move(ctx context.Context, messages []Location, to Target, uidValidity uint32, uids map[int64]uint32) error {
	// Only matters if the folder was never synced. Otherwise it is the same.
	if err := s.StartValidity(ctx, to.ID, uidValidity); err != nil {
		return err
	}
	ids := make([]int64, len(messages))
	for i, l := range messages {
		ids[i] = l.ID
	}
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := queries.New(db.Prepare(tx))
		readers, err := q.SeenHere(ctx, jsonList(ids)) // they go with the old row
		if err != nil {
			return err
		}
		// Replaces the message by its id, and a copy by its UID.
		for _, l := range messages {
			m := l.stored
			m.MailboxID, m.UID = to.ID, uids[m.ID]
			if _, err := q.ReplaceMessage(ctx, queries.ReplaceMessageParams(m)); err != nil {
				return err
			}
		}
		for _, r := range readers {
			if _, err := q.MarkSeenHere(ctx, queries.MarkSeenHereParams(r)); err != nil {
				return err
			}
		}
		return nil
	})
}

// MarkHere remembers that a user has read messages, or has not, without the server
// knowing it. The sync never changes that, and it goes with the message. A message
// that the server counts as read stays read. It returns whether anything changed.
func (s *Store) MarkHere(ctx context.Context, userID int64, ids []int64, seen bool) (changed bool, err error) {
	return s.each(ctx, len(ids), func(q *queries.Queries, i int) (int64, error) {
		if seen {
			return q.MarkSeenHere(ctx, queries.MarkSeenHereParams{UserID: userID, MessageID: ids[i]})
		}
		return q.MarkUnseenHere(ctx, queries.MarkUnseenHereParams{UserID: userID, MessageID: ids[i]})
	})
}

// SetSnippet stores the start of a message's text.
func (s *Store) SetSnippet(ctx context.Context, l Location, snippet string) error {
	return s.q.SetSnippet(ctx, queries.SetSnippetParams{Snippet: text(snippet), MailboxID: l.MailboxID, UID: l.UID})
}

// Newest returns the UIDs of the newest messages in the folder with a role, and
// where they are.
func (s *Store) Newest(ctx context.Context, accountID int64, role Role, n int) (folder Location, uids []uint32, err error) {
	rows, err := s.q.Newest(ctx, queries.NewestParams{AccountID: accountID, Role: string(role), Max: int64(n)})
	if err != nil {
		return folder, nil, err
	}
	folder.AccountID = accountID
	for _, m := range rows {
		folder.MailboxID, folder.Mailbox, folder.UIDValidity = m.ID, m.Name, uint32(m.UIDValidity)
		uids = append(uids, m.UID)
	}
	return folder, uids, nil
}

// text is for columns that can be NULL. An empty text is not.
func text(s string) sql.NullString { return sql.NullString{String: s, Valid: true} }

// orNull makes NULL of an empty text.
func orNull(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }

// number is for columns that can be NULL. 0 is not.
func number[N uint32 | int64](n N) sql.NullInt64 { return sql.NullInt64{Int64: int64(n), Valid: true} }

// modSeqOrNull makes NULL of 0, which means that there is none.
func modSeqOrNull(n uint64) sql.NullInt64 { return sql.NullInt64{Int64: int64(n), Valid: n != 0} }
