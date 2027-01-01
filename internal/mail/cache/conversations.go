package cache

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/mail/cache/queries"
)

// --- what belongs together ---------------------------------------------------------

// JoinConversations finds the conversations of messages from before Scrinium
// knew them. It returns how many messages it has looked at.
func (s *Store) JoinConversations(ctx context.Context) (n int, err error) {
	const batch = 5000
	for {
		accountID, err := s.q.AccountToJoin(ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return n, nil
		}
		if err != nil {
			return n, err
		}
		err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
			q := queries.New(db.Prepare(tx))
			list, err := q.AccountMessagesToJoin(ctx, queries.AccountMessagesToJoinParams{AccountID: accountID, Max: batch})
			if err != nil {
				return err
			}
			var messages []queries.MailboxMessagesToJoinRow
			for _, m := range list {
				messages = append(messages, queries.MailboxMessagesToJoinRow(m))
			}
			if err := join(ctx, q, accountID, messages); err != nil {
				return err
			}
			n += len(messages)
			return nil
		})
		if err != nil {
			return n, err
		}
	}
}

// join puts messages without a conversation into one. Two conversations become
// one if a message belongs to both.
func join(ctx context.Context, q *queries.Queries, accountID int64, list []queries.MailboxMessagesToJoinRow) error {
	if len(list) == 0 {
		return nil
	}
	last, err := q.LastConversation(ctx)
	if err != nil {
		return err
	}
	for _, m := range list {
		names := []string{m.MessageID, m.InReplyTo, m.ThreadKey} // its own id and those it names
		slices.Sort(names)
		names = slices.DeleteFunc(slices.Compact(names), func(name string) bool { return name == "" })
		if len(names) == 0 {
			if err := q.SetConversation(ctx, queries.SetConversationParams{Conversation: number(-m.ID), ID: m.ID}); err != nil {
				return err
			}
			continue
		}
		var known []int64
		for _, n := range names {
			if c, err := q.ConversationOf(ctx, queries.ConversationOfParams{AccountID: accountID, MessageID: n}); err == nil {
				known = append(known, c)
			} else if !errors.Is(err, sql.ErrNoRows) {
				return err
			}
		}
		slices.Sort(known)
		known = slices.Compact(known)
		if len(known) == 0 {
			last++
			known = []int64{last}
		}
		for _, other := range known[1:] {
			if err := q.MergeMessages(ctx, queries.MergeMessagesParams{Into: number(known[0]), Other: number(other)}); err != nil {
				return err
			}
			if err := q.MergeConversationIDs(ctx, queries.MergeConversationIDsParams{Into: known[0], Other: other}); err != nil {
				return err
			}
		}
		for _, n := range names {
			if err := q.AddConversationID(ctx, queries.AddConversationIDParams{AccountID: accountID, MessageID: n, Conversation: known[0]}); err != nil {
				return err
			}
		}
		if err := q.SetConversation(ctx, queries.SetConversationParams{Conversation: number(known[0]), ID: m.ID}); err != nil {
			return err
		}
	}
	return nil
}

// joinNew does this for the messages that were just saved.
func (s *Store) joinNew(ctx context.Context, mailboxID int64) error {
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := queries.New(db.Prepare(tx))
		accountID, err := q.MailboxAccount(ctx, mailboxID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil // the folder is gone meanwhile
		}
		if err != nil {
			return err
		}
		list, err := q.MailboxMessagesToJoin(ctx, mailboxID)
		if err != nil {
			return err
		}
		return join(ctx, q, accountID, list)
	})
}

// ForgetConversations deletes what is known about conversations of which no message is left,
// and returns how many ids that were. It works in steps, because everyone else waits for the
// database meanwhile.
func (s *Store) ForgetConversations(ctx context.Context) (n int64, err error) {
	for {
		some, err := s.q.ForgetConversations(ctx)
		n += some
		if err != nil || some == 0 {
			return n, err
		}
	}
}

// RunCleanup does this now and then once a day until ctx ends.
func (s *Store) RunCleanup(ctx context.Context) {
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		if _, err := s.ForgetConversations(ctx); err != nil && ctx.Err() == nil {
			slog.Error("cannot forget old conversations", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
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
	ID           int64    `json:"id"`
	Seen         bool     `json:"seen"`
	SeenOnServer bool     `json:"seenOnServer,omitempty"` // see Message
	Flagged      bool     `json:"flagged"`
	Keywords     []string `json:"keywords,omitempty"` // see Message
}

// newestOnly leaves one message of each conversation in the folder.
const newestOnly = ` AND NOT EXISTS (SELECT 1 FROM messages AS n
	WHERE n.conversation = m.conversation AND n.mailbox_id = m.mailbox_id AND (n.listed_at, n.id) > (m.listed_at, m.id))`

// describe fills in the conversations of a page. With members, they are the
// messages in the folder of each.
func (s *Store) describe(ctx context.Context, userID int64, p *Page, members bool) error {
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
	rows, err := s.q.Members(ctx, queries.MembersParams{UserID: s.readerOr(userID), Conversations: jsonList(ids)})
	if err != nil {
		return err
	}
	for _, m := range rows {
		for _, e := range byConversation[m.Conversation.Int64] {
			if members && m.MailboxID == e.mailboxID {
				e.Members = append(e.Members, Member{ID: m.ID, Seen: m.Seen || m.SeenHere, SeenOnServer: m.Seen, Flagged: m.Flagged, Keywords: strings.Fields(m.Keywords)})
			}
			if m.MailboxID != e.mailboxID && (m.Draft || !Role(m.Role).belongs()) || m.MessageID != "" && e.seen[m.MessageID] {
				continue
			}
			e.seen[m.MessageID] = true
			e.Count++
			e.add(Person{Name: m.Sender, Me: m.Me})
		}
	}
	for _, list := range byConversation {
		for _, e := range list {
			slices.Reverse(e.Members)
		}
	}
	return nil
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
	Me bool `json:"me"` // the user has written it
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
	rows, err := s.q.Conversation(ctx, queries.ConversationParams{UserID: s.readerOr(userID), ID: id})
	if err != nil {
		return nil, err
	}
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
	for _, r := range rows {
		m := ConversationMessage{
			Message: Message{
				ID: r.ID, MailboxID: r.MailboxID, AccountID: r.AccountID, Subject: r.Subject, FromName: r.FromName, FromAddr: r.FromAddr,
				ReceivedAt: r.ReceivedAt.Seconds(), Seen: r.Seen || r.SeenHere, SeenOnServer: r.Seen, Flagged: r.Flagged, Keywords: strings.Fields(r.Keywords), HasAttachments: r.HasAttachments, Snippet: r.Snippet, noPreview: r.NoPreview, conversation: r.Conversation,
			},
			Me: r.Me,
		}
		messageID, role := r.MessageID, Role(r.Role)
		if m.MailboxID != l.MailboxID && (r.Draft || !role.belongs()) {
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
	return out, nil
}
