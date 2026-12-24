package cache

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

// Arrival is what a notification says about a new message.
type Arrival struct {
	ID      int64
	Sender  string // name or address
	Address string
	Subject string
}

// Unknown returns the messages that are not in the cache yet, neither in this
// folder nor in another one of the account: those were only moved. Sent
// messages and drafts do not count, since people write to themselves. everything
// says that the archive has a copy of all messages, as with Gmail.
func (s *Store) Unknown(ctx context.Context, accountID, mailboxID int64, messages []Envelope, everything bool) (unknown []Envelope, err error) {
	stmt, err := s.db.PrepareContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM messages WHERE mailbox_id = ? AND uid = ?) OR ? <> '' AND EXISTS (
			SELECT 1 FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id
			WHERE m.message_id = ? AND b.account_id = ? AND COALESCE(b.role, '') NOT IN ('sent', 'drafts', ?))`)
	if err != nil {
		return nil, err
	}
	defer stmt.Close()
	without := Sent
	if everything {
		without = Archive
	}
	for _, m := range messages {
		var known bool
		if err := stmt.QueryRowContext(ctx, mailboxID, m.UID, m.MessageID, m.MessageID, accountID, without).Scan(&known); err != nil {
			return nil, err
		}
		if !known {
			unknown = append(unknown, m)
		}
	}
	return unknown, nil
}

// IDs returns the ids of messages in a folder, by UID.
func (s *Store) IDs(ctx context.Context, mailboxID int64, messages []Envelope) (ids map[uint32]int64, err error) {
	ids = map[uint32]int64{}
	for _, m := range messages {
		var id int64
		err := s.db.QueryRowContext(ctx, `SELECT id FROM messages WHERE mailbox_id = ? AND uid = ?`, mailboxID, m.UID).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			continue // moved on already
		}
		if err != nil {
			return nil, err
		}
		ids[m.UID] = id
	}
	return ids, nil
}

// StillNew returns those of the messages that are unread and in the inbox,
// newest first.
func (s *Store) StillNew(ctx context.Context, accountID int64, ids []int64) (list []Arrival, err error) {
	wanted, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT m.id, COALESCE(NULLIF(m.from_name, ''), m.from_addr, ''), COALESCE(m.from_addr, ''), COALESCE(m.subject, '')
		FROM messages AS m JOIN mailboxes AS b ON b.id = m.mailbox_id
		WHERE m.id IN (SELECT value FROM json_each(?)) AND b.account_id = ? AND b.role = 'inbox' AND NOT m.seen
		ORDER BY m.received_at DESC, m.id DESC`, string(wanted), accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var a Arrival
		if err := rows.Scan(&a.ID, &a.Sender, &a.Address, &a.Subject); err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	return list, rows.Err()
}
