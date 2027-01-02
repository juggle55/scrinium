// Package cache stores folders and message envelopes in SQLite. The IMAP
// server is the source of truth: everything here can be dropped and fetched
// again.
package cache

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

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
	left   *leavers // shared with the Store of every reader
}

func NewStore(db *sql.DB) *Store { return &Store{db: db, q: queries.New(db), left: &leavers{}} }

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
	Later    Role = "later" // for messages that were put away, see package later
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
	// ReturnedAt is set after the message was put away. Then it stands in the lists where that puts it.
	ReturnedAt string `json:"returnedAt,omitempty"`
	// Seen means that the server or this user says so, see MarkHere.
	Seen bool `json:"seen"`
	// SeenOnServer is what the server says. In a read-only account, only the others
	// can be marked as unread.
	SeenOnServer bool `json:"seenOnServer,omitempty"`
	Flagged      bool `json:"flagged"`
	// Keywords are what tags are on the server. There can be some that the user has no tag for.
	Keywords       []string `json:"keywords,omitempty"`
	HasAttachments bool     `json:"hasAttachments"`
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
	// Places is only there if Part.Places asks for it.
	Places *Places `json:"places,omitempty"`
}

// Part says which page of a list to load.
type Part struct {
	// Before is a cursor: the page has what is below it. Without one, it begins at the top.
	Before string
	// Until is one, too. What is below it does not belong to the page any more.
	Until string
	Limit int
	// Places asks for the length of the whole list, with a mark after each so many rows.
	Places int
}

// Places says how long a list is, and how to begin in the middle of it. So the browser can draw a list at its full length
// and load only what is on the screen.
type Places struct {
	Total int    `json:"total"`
	Every int    `json:"every"` // so many rows are between two marks
	Marks []Mark `json:"marks"`
}

// Mark is a place in a list. A page with its cursor begins right below it, also after other messages have come or gone.
type Mark struct {
	Before string `json:"before"`
	At     string `json:"at"` // the time of the message there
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
	COALESCE(m.from_addr, ''), m.received_at, m.returned_at, m.seen, ` + seenHere + `, m.flagged, m.has_attachments, COALESCE(m.snippet, ''), m.snippet IS NULL, COALESCE(m.conversation, -m.id), m.keywords`

// Messages lists the messages of one mailbox, or its conversations.
func (s *Store) Messages(ctx context.Context, userID, mailboxID int64, grouped bool, part Part) (Page, error) {
	ok, err := s.q.HasMailbox(ctx, queries.HasMailboxParams{ID: mailboxID, UserID: userID})
	if err != nil {
		return Page{}, err
	}
	if !ok {
		return Page{}, ErrNoFolder
	}
	p, err := s.folder(ctx, userID, mailboxID, grouped, part)
	if err == nil && grouped {
		err = s.describe(ctx, userID, &p, true)
	}
	if err == nil {
		p.Places, err = s.placesIn(ctx, []int64{mailboxID}, grouped, part.Places)
	}
	return p, err
}

// folder lists messages of a mailbox without describing conversations.
func (s *Store) folder(ctx context.Context, userID, mailboxID int64, grouped bool, part Part) (Page, error) {
	query := `SELECT ` + messageColumns + `, b.account_id
		FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id
		WHERE m.mailbox_id = ?`
	if grouped {
		query += newestOnly
	}
	return s.page(ctx, listed, part, query, s.readerOr(userID), mailboxID)
}

// cut makes a page of messages, of which the ones after limit only tell that
// there are more.
func cut(messages []Message, by order, limit int) Page {
	p := Page{Messages: messages}
	if len(messages) > limit {
		p.Messages = messages[:limit]
		last := messages[limit-1]
		p.NextCursor = cursorAt(by.of(last), last.ID)
	}
	return p
}

// order is what a list is sorted by, always the newest first. Each has an index.
type order string

const (
	received order = "received_at" // for searches
	listed   order = "listed_at"   // the same, but what was put away stands where it came back
)

func (o order) of(m Message) string {
	if o == listed {
		return cmp.Or(m.ReturnedAt, m.ReceivedAt)
	}
	return m.ReceivedAt
}

// page adds the place in the list to a query for messageColumns and the account. These
// queries are not in a .sql file, because a search puts its conditions together, and
// so do the lists: with or without conversations, from the start or a later place.
func (s *Store) page(ctx context.Context, by order, part Part, query string, args ...any) (Page, error) {
	if part.Before != "" {
		at, id, err := parseCursor(part.Before)
		if err != nil {
			return Page{}, err
		}
		query += ` AND (m.` + string(by) + `, m.id) < (?, ?)`
		args = append(args, at, id)
	}
	if part.Until != "" {
		at, id, err := parseCursor(part.Until)
		if err != nil {
			return Page{}, err
		}
		query += ` AND (m.` + string(by) + `, m.id) >= (?, ?)`
		args = append(args, at, id)
	}
	query += ` ORDER BY m.` + string(by) + ` DESC, m.id DESC LIMIT ?`
	rows, err := s.db.QueryContext(ctx, query, append(args, part.Limit+1)...)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	list := []Message{}
	for rows.Next() {
		var m Message
		var server, here bool
		var keywords string
		var receivedAt db.Time
		var returnedAt db.MaybeTime
		if err := rows.Scan(&m.ID, &m.MailboxID, &m.Subject, &m.FromName, &m.FromAddr, &receivedAt, &returnedAt, &server, &here, &m.Flagged,
			&m.HasAttachments, &m.Snippet, &m.noPreview, &m.conversation, &keywords, &m.AccountID); err != nil {
			return Page{}, err
		}
		m.ReceivedAt, m.ReturnedAt = receivedAt.Seconds(), returnedAt.Seconds()
		m.Seen, m.SeenOnServer, m.Keywords = server || here, server, strings.Fields(keywords)
		list = append(list, m)
	}
	return cut(list, by, part.Limit), rows.Err()
}

// cursorAt has the time as the browser knows it, and as it was before there were numbers in the database. So a page that
// was open during that update goes on.
func cursorAt(at string, id int64) string {
	return base64.RawURLEncoding.EncodeToString(fmt.Appendf(nil, "%s|%d", at, id))
}

func parseCursor(cursor string) (at db.Time, id int64, err error) {
	b, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return 0, 0, ErrBadCursor
	}
	text, num, _ := strings.Cut(string(b), "|")
	t, err1 := time.Parse(time.RFC3339, text)
	id, err2 := strconv.ParseInt(num, 10, 64)
	if err1 != nil || err2 != nil {
		return 0, 0, ErrBadCursor
	}
	return db.At(t), id, nil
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

// Unseen returns the same message, but not read.
func (l Location) Unseen() Location {
	l.Flags = slices.DeleteFunc(slices.Clone(l.Flags), func(f string) bool { return strings.EqualFold(f, `\Seen`) })
	l.stored.Flags, l.stored.Seen = l.Flags.String(), false
	return l
}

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
	rows, err := s.q.Locate(ctx, queries.LocateParams{IDs: jsonList(ids), UserID: userID})
	var out []Location
	for _, r := range rows {
		m := r.Message
		out = append(out, Location{
			ID: m.ID, AccountID: r.AccountID, MailboxID: m.MailboxID, Mailbox: r.Mailbox, UIDValidity: uint32(r.UIDValidity), UID: m.UID,
			Size: m.Size.Int64, ReceivedAt: m.ReceivedAt.Seconds(), Flags: strings.Fields(m.Flags), HasSnippet: m.Snippet.String != "", Role: Role(r.Role),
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
		if err := q.SetArchiveFolder(ctx, queries.SetArchiveFolderParams{ArchiveFolder: text(t.Name), AccountID: t.AccountID}); err != nil {
			return err
		}
		return q.SetArchiveRole(ctx, queries.SetArchiveRoleParams{ID: t.ID, AccountID: t.AccountID})
	})
}

// SetLater makes a folder the one for what is put away, by its name. It gets its role with the
// next look at the folders.
func (s *Store) SetLater(ctx context.Context, accountID int64, name string) error {
	return s.q.SetLaterFolder(ctx, queries.SetLaterFolderParams{LaterFolder: text(name), AccountID: accountID})
}

// ByID lists messages of a user in no particular order. Unknown ones are left out.
func (s *Store) ByID(ctx context.Context, userID int64, ids []int64) ([]Message, error) {
	p, err := s.page(ctx, received, Part{Limit: len(ids)}, `SELECT `+messageColumns+`, b.account_id
		FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id JOIN accounts AS a ON a.id = b.account_id
		WHERE a.user_id = ? AND +m.id IN (SELECT value FROM json_each(?))`, s.readerOr(userID), userID, jsonList(ids))
	return p.Messages, err
}

// Move records that messages were moved to another folder, where they have
// new UIDs. They keep their ids. A sync may have noticed parts of the move
// already: it may have removed the message, or stored it again with a new id.
//
// What leaves the folder for later is not due any more. returned is set if it is back in time.
func (s *Store) Move(ctx context.Context, messages []Location, to Target, uidValidity uint32, uids map[int64]uint32, returned time.Time) error {
	// Only matters if the folder was never synced. Otherwise it is the same.
	if err := s.StartValidity(ctx, to.ID, uidValidity); err != nil {
		return err
	}
	ids := make([]int64, len(messages))
	for i, l := range messages {
		ids[i] = l.ID
	}
	err := db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		s.left.add(messages) // in here, because there is only one transaction at a time
		q := queries.New(db.Prepare(tx))
		readers, err := q.SeenHere(ctx, jsonList(ids)) // they go with the old row
		if err != nil {
			return err
		}
		// Replaces the message by its id, and a copy by its UID.
		for _, l := range messages {
			m := l.stored
			m.MailboxID, m.UID = to.ID, uids[m.ID]
			if !returned.IsZero() {
				m.ReturnedAt = inList(returned).Some()
			}
			if _, err := q.ReplaceMessage(ctx, replacement(m)); err != nil {
				return err
			}
		}
		if err := q.IndexAgain(ctx, jsonList(ids)); err != nil {
			return err
		}
		if to.Role != Later && returned.IsZero() {
			if err := q.ForgetLater(ctx, jsonList(ids)); err != nil {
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
	if err != nil {
		s.left.forget(messages)
	}
	return err
}

// replacement has everything but listed_at, which SQLite makes.
func replacement(m queries.Message) queries.ReplaceMessageParams {
	return queries.ReplaceMessageParams{
		ID: m.ID, MailboxID: m.MailboxID, UID: m.UID, MessageID: m.MessageID, InReplyTo: m.InReplyTo, ThreadKey: m.ThreadKey,
		Subject: m.Subject, FromName: m.FromName, FromAddr: m.FromAddr, ToJSON: m.ToJSON, CcJSON: m.CcJSON, ReceivedAt: m.ReceivedAt,
		Size: m.Size, Flags: m.Flags, Seen: m.Seen, Flagged: m.Flagged, HasAttachments: m.HasAttachments, Snippet: m.Snippet, Conversation: m.Conversation,
		ReturnedAt: m.ReturnedAt, Automatic: m.Automatic, Keywords: m.Keywords,
	}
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

// SeenHere returns the UIDs of what a user has read in a folder without the server knowing it.
func (s *Store) SeenHere(ctx context.Context, userID, mailboxID int64) (map[uint32]bool, error) {
	uids, err := s.q.SeenHereIn(ctx, queries.SeenHereInParams{MailboxID: mailboxID, UserID: userID})
	out := make(map[uint32]bool, len(uids))
	for _, uid := range uids {
		out[uid] = true
	}
	return out, err
}

// Reach returns the UIDVALIDITY of a folder, and the UID after the last message that is here.
func (s *Store) Reach(ctx context.Context, mailboxID int64) (validity, next uint32, err error) {
	r, err := s.q.FolderReach(ctx, mailboxID)
	return uint32(r.UIDValidity), uint32(r.UIDNext), err
}

// MarkFolderHere is MarkHere for the unread messages of a folder with a UID below before, but not
// for more than limit of them. It returns their UIDs, and how many are left.
func (s *Store) MarkFolderHere(ctx context.Context, userID, mailboxID int64, validity, before uint32, limit int) (uids []uint32, left int, err error) {
	uids, err = s.q.UnreadIn(ctx, queries.UnreadInParams{MailboxID: mailboxID, UIDValidity: int64(validity), Before: before, UserID: userID})
	if err != nil {
		return nil, 0, err
	}
	left = max(0, len(uids)-limit)
	uids = uids[:len(uids)-left]
	return uids, left, s.q.MarkAllSeenHere(ctx, queries.MarkAllSeenHereParams{UserID: userID, MailboxID: mailboxID, UIDs: jsonList(uids)})
}

// UnmarkFolderHere takes that back.
func (s *Store) UnmarkFolderHere(ctx context.Context, userID, mailboxID int64, validity uint32, uids []uint32) error {
	return s.q.MarkAllUnseenHere(ctx, queries.MarkAllUnseenHereParams{UserID: userID, MailboxID: mailboxID, UIDValidity: int64(validity), UIDs: jsonList(uids)})
}

// SetSnippet stores the start of a message's text.
func (s *Store) SetSnippet(ctx context.Context, l Location, snippet string) error {
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		changed, err := q.SetSnippet(ctx, queries.SetSnippetParams{Snippet: text(snippet), MailboxID: l.MailboxID, UID: l.UID})
		if err != nil || len(changed) == 0 {
			return err
		}
		return q.IndexAgain(ctx, jsonList(changed))
	})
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
