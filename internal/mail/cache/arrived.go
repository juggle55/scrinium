package cache

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/juggle55/scrinium/internal/mail/cache/queries"
)

// Arrival is what a notification says about a new message.
type Arrival struct {
	ID        int64
	Sender    string // name or address
	Address   string
	Subject   string
	MailboxID int64
}

// Unknown returns the messages that are not in the cache yet, neither in this
// folder nor in another one of the account: those were only moved. Sent
// messages and drafts do not count, since people write to themselves. everything
// says that the archive has a copy of all messages, as with Gmail.
func (s *Store) Unknown(ctx context.Context, accountID, mailboxID int64, messages []Envelope, everything bool) (unknown []Envelope, err error) {
	without := Sent
	if everything {
		without = Archive
	}
	for _, m := range messages {
		known, err := s.q.IsKnown(ctx, queries.IsKnownParams{
			MailboxID: mailboxID, UID: m.UID, MessageID: m.MessageID, AccountID: accountID, Without: string(without),
		})
		if err != nil {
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
		id, err := s.q.MessageID(ctx, queries.MessageIDParams{MailboxID: mailboxID, UID: m.UID})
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

// StillNew returns those of the messages that a user has not read and that are in the
// inbox, newest first. The account can be someone else's.
func (s *Store) StillNew(ctx context.Context, userID, accountID int64, ids []int64) (list []Arrival, err error) {
	wanted, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := s.q.StillNew(ctx, queries.StillNewParams{IDs: string(wanted), AccountID: accountID, UserID: userID})
	for _, m := range rows {
		list = append(list, Arrival(m))
	}
	return list, err
}

// Arrivals describes messages in the same way, wherever they are and whether they were read or
// not, newest first.
func (s *Store) Arrivals(ctx context.Context, userID int64, ids []int64) (list []Arrival, err error) {
	rows, err := s.q.Arrivals(ctx, queries.ArrivalsParams{IDs: jsonList(ids), UserID: userID})
	for _, m := range rows {
		list = append(list, Arrival(m))
	}
	return list, err
}
