package cache

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"

	"github.com/juggle55/scrinium/internal/db"
)

// --- what belongs together ---------------------------------------------------------

// JoinConversations finds the conversations of messages from before Scrinium
// knew them. It returns how many messages it has looked at.
func (s *Store) JoinConversations(ctx context.Context) (n int, err error) {
	const batch = 5000
	for {
		var accountID int64
		err := s.db.QueryRowContext(ctx, `SELECT b.account_id FROM mailboxes AS b
			WHERE EXISTS (SELECT 1 FROM messages WHERE mailbox_id = b.id AND conversation IS NULL) ORDER BY b.account_id LIMIT 1`).Scan(&accountID)
		if errors.Is(err, sql.ErrNoRows) {
			return n, nil
		}
		if err != nil {
			return n, err
		}
		err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
			done, err := join(ctx, tx, accountID, `mailbox_id IN (SELECT id FROM mailboxes WHERE account_id = ?) LIMIT ?`, accountID, batch)
			n += done
			return err
		})
		if err != nil {
			return n, err
		}
	}
}

// join puts messages without a conversation into one. Two conversations become
// one if a message belongs to both.
func join(ctx context.Context, tx *sql.Tx, accountID int64, where string, args ...any) (n int, err error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, COALESCE(message_id, ''), COALESCE(in_reply_to, ''), COALESCE(thread_key, '')
		FROM messages WHERE conversation IS NULL AND `+where, args...)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	type message struct {
		id    int64
		names []string // its own id and those it names
	}
	var list []message
	for rows.Next() {
		m := message{names: make([]string, 3)}
		if err := rows.Scan(&m.id, &m.names[0], &m.names[1], &m.names[2]); err != nil {
			return 0, err
		}
		slices.Sort(m.names)
		m.names = slices.DeleteFunc(slices.Compact(m.names), func(name string) bool { return name == "" })
		list = append(list, m)
	}
	if err := rows.Err(); err != nil || len(list) == 0 {
		return 0, err
	}
	rows.Close()

	find, err := tx.PrepareContext(ctx, `SELECT conversation FROM conversation_ids WHERE account_id = ? AND message_id = ?`)
	if err != nil {
		return 0, err
	}
	defer find.Close()
	name, err := tx.PrepareContext(ctx, `INSERT OR IGNORE INTO conversation_ids (account_id, message_id, conversation) VALUES (?, ?, ?)`)
	if err != nil {
		return 0, err
	}
	defer name.Close()
	set, err := tx.PrepareContext(ctx, `UPDATE messages SET conversation = ? WHERE id = ?`)
	if err != nil {
		return 0, err
	}
	defer set.Close()
	var last int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(conversation), 0) FROM conversation_ids`).Scan(&last); err != nil {
		return 0, err
	}

	for _, m := range list {
		if len(m.names) == 0 {
			if _, err := set.ExecContext(ctx, -m.id, m.id); err != nil {
				return 0, err
			}
			continue
		}
		var known []int64
		for _, n := range m.names {
			var c int64
			if err := find.QueryRowContext(ctx, accountID, n).Scan(&c); err == nil {
				known = append(known, c)
			} else if !errors.Is(err, sql.ErrNoRows) {
				return 0, err
			}
		}
		slices.Sort(known)
		known = slices.Compact(known)
		if len(known) == 0 {
			last++
			known = []int64{last}
		}
		for _, other := range known[1:] {
			for _, table := range []string{"messages", "conversation_ids"} {
				if _, err := tx.ExecContext(ctx, `UPDATE `+table+` SET conversation = ? WHERE conversation = ?`, known[0], other); err != nil {
					return 0, err
				}
			}
		}
		for _, n := range m.names {
			if _, err := name.ExecContext(ctx, accountID, n, known[0]); err != nil {
				return 0, err
			}
		}
		if _, err := set.ExecContext(ctx, known[0], m.id); err != nil {
			return 0, err
		}
	}
	return len(list), nil
}

// joinNew does this for the messages that were just saved.
func (s *Store) joinNew(ctx context.Context, mailboxID int64) error {
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		var accountID int64
		if err := tx.QueryRowContext(ctx, `SELECT account_id FROM mailboxes WHERE id = ?`, mailboxID).Scan(&accountID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil // the folder is gone meanwhile
			}
			return err
		}
		_, err := join(ctx, tx, accountID, `mailbox_id = ?`, mailboxID)
		return err
	})
}

// --- lists -------------------------------------------------------------------------

// Conversation is what a list shows of a conversation.
type Conversation struct {
	ID int64 `json:"id"`
	// Count has all messages, also those in other folders. Copies count once.
	Count  int      `json:"count"`
	People []Person `json:"people"` // oldest first
	// Members are the messages in the folder of the list, which actions concern,
	// newest first. A search has none.
	Members []Member `json:"members"`
}

// Person has written something in a conversation.
type Person struct {
	Name string `json:"name"` // or the address
	Me   bool   `json:"me"`
}

// Member is a message of a conversation.
type Member struct {
	ID      int64 `json:"id"`
	Seen    bool  `json:"seen"`
	Flagged bool  `json:"flagged"`
}

// newestOnly leaves one message of each conversation in the folder.
const newestOnly = ` AND NOT EXISTS (SELECT 1 FROM messages AS n
	WHERE n.conversation = m.conversation AND n.mailbox_id = m.mailbox_id AND (n.received_at, n.id) > (m.received_at, m.id))`

// ownMessage tells whether the user has written a message.
const ownMessage = `(COALESCE(b.role, '') = 'sent' OR EXISTS (SELECT 1 FROM senders AS s WHERE s.account_id = b.account_id AND s.address = m.from_addr COLLATE NOCASE))`

// isDraft finds drafts outside of their folder: Gmail's "All Mail" has them, too.
const isDraft = `(' ' || m.flags || ' ') LIKE '% \Draft %'`

// describe fills in the conversations of a page. With members, they are the
// messages in the folder of each.
func (s *Store) describe(ctx context.Context, p *Page, members bool) error {
	if len(p.Messages) == 0 {
		return nil
	}
	// Results of a search can have several messages of a conversation.
	type entry struct {
		*Conversation
		mailboxID int64
		seen      map[string]bool // message ids
	}
	byConversation := map[int64][]*entry{}
	var ids []int64
	for i := range p.Messages {
		m := &p.Messages[i]
		known := byConversation[m.conversation]
		j := slices.IndexFunc(known, func(e *entry) bool { return e.mailboxID == m.MailboxID })
		if j < 0 {
			if known == nil {
				ids = append(ids, m.conversation)
			}
			j, known = len(known), append(known, &entry{&Conversation{ID: m.conversation, People: []Person{}, Members: []Member{}}, m.MailboxID, map[string]bool{}})
			byConversation[m.conversation] = known
		}
		m.Conversation = known[j].Conversation
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT m.id, m.conversation, m.mailbox_id, COALESCE(b.role, ''), COALESCE(m.message_id, ''), m.seen, m.flagged,
			COALESCE(NULLIF(m.from_name, ''), m.from_addr, ''), `+ownMessage+`, `+isDraft+`
		FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id
		WHERE m.conversation IN (SELECT value FROM json_each(?)) ORDER BY m.received_at, m.id`, jsonList(ids))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var m Member
		var conversation, mailboxID int64
		var role Role
		var messageID string
		var person Person
		var draft bool
		if err := rows.Scan(&m.ID, &conversation, &mailboxID, &role, &messageID, &m.Seen, &m.Flagged, &person.Name, &person.Me, &draft); err != nil {
			return err
		}
		for _, e := range byConversation[conversation] {
			if members && mailboxID == e.mailboxID {
				e.Members = append(e.Members, m)
			}
			if mailboxID != e.mailboxID && (draft || !role.belongs()) || messageID != "" && e.seen[messageID] {
				continue
			}
			e.seen[messageID] = true
			e.Count++
			e.add(person)
		}
	}
	for _, list := range byConversation {
		for _, e := range list {
			slices.Reverse(e.Members)
		}
	}
	return rows.Err()
}

func (c *Conversation) add(p Person) {
	// Who wrote last is at the end.
	c.People = slices.DeleteFunc(c.People, func(q Person) bool { return p.Me && q.Me || !p.Me && !q.Me && strings.EqualFold(q.Name, p.Name) })
	c.People = append(c.People, p)
	const enough = 10
	if len(c.People) > enough {
		c.People = slices.Delete(c.People, 1, 2)
	}
}

// belongs is false for folders whose messages are no part of a conversation,
// unless it was opened there.
func (r Role) belongs() bool { return r != Junk && r != Trash && r != Drafts }

// --- reading -----------------------------------------------------------------------

// ConversationMessage is a message below others.
type ConversationMessage struct {
	Message
	Snippet string `json:"snippet"` // empty until it was opened once
	Me      bool   `json:"me"`      // the user has written it
}

// maxConversation is how many messages of a conversation can be read below each
// other. The newest ones count.
const maxConversation = 1000

// Conversation returns the messages that belong together with one, oldest first.
func (s *Store) Conversation(ctx context.Context, userID, id int64) ([]ConversationMessage, error) {
	l, err := s.Locate(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+messageColumns+`, b.account_id, COALESCE(m.snippet, ''), COALESCE(m.message_id, ''), COALESCE(b.role, ''), `+ownMessage+`, `+isDraft+`
		FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id
		WHERE m.conversation = (SELECT conversation FROM messages WHERE id = ?1) OR m.id = ?1
		ORDER BY m.received_at DESC, m.id DESC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ConversationMessage{}
	copies := map[string]int{} // where a message is in out
	better := func(m ConversationMessage, role Role) int {
		switch {
		case m.ID == id:
			return 3
		case m.MailboxID == l.MailboxID:
			return 2
		case role == Inbox:
			return 1
		}
		return 0
	}
	ranks := map[string]int{}
	for rows.Next() {
		var m ConversationMessage
		var messageID string
		var role Role
		var draft bool
		if err := rows.Scan(append(m.fields(), &m.AccountID, &m.Snippet, &messageID, &role, &m.Me, &draft)...); err != nil {
			return nil, err
		}
		if m.MailboxID != l.MailboxID && (draft || !role.belongs()) {
			continue
		}
		rank := better(m, role)
		if i, again := copies[messageID]; again && messageID != "" {
			if rank > ranks[messageID] {
				out[i], ranks[messageID] = m, rank
			}
			continue
		}
		if len(out) == maxConversation && m.ID != id {
			continue
		}
		copies[messageID], ranks[messageID] = len(out), rank
		out = append(out, m)
	}
	slices.Reverse(out)
	return out, rows.Err()
}
