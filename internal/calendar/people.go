package calendar

import (
	"context"
	"strings"

	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/mail/mime"
)

// ownAddress is one that the user can send from.
type ownAddress struct {
	senderID int64
	address  string
}

type ownAddresses []ownAddress

// own returns the addresses of the user, those of accountID first.
func (s *Store) own(ctx context.Context, userID, accountID int64) (out ownAddresses, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT s.id, s.address FROM senders s JOIN accounts a ON a.id = s.account_id
		WHERE a.user_id = ? ORDER BY s.account_id = ? DESC, s.account_id, s.main DESC, s.id`, userID, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var a ownAddress
		if err := rows.Scan(&a.senderID, &a.address); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (o ownAddresses) list() (out []string) {
	for _, a := range o {
		out = append(out, a.address)
	}
	return out
}

func (o ownAddresses) has(addr string) bool {
	for _, a := range o {
		if addr != "" && mime.BelongsTo(addr, a.address) {
			return true
		}
	}
	return false
}

// among finds the user among the participants. An exact match wins over one
// with a plus address. The result is spelled as in the invitation.
func (o ownAddresses) among(people []ics.Person) (person ics.Person, senderID int64, found bool) {
	for _, matches := range []func(addr, own string) bool{strings.EqualFold, mime.BelongsTo} {
		for _, a := range o {
			for _, p := range people {
				if p.Addr != "" && matches(p.Addr, a.address) {
					return p, a.senderID, true
				}
			}
		}
	}
	return ics.Person{}, 0, false
}

// MyAnswer is what the user has answered to someone else's invitation.
type MyAnswer struct {
	// Address is the one that was invited.
	Address  string `json:"address"`
	SenderID int64  `json:"senderId"`
	Status   string `json:"status"` // see ics.Person
}

func (o ownAddresses) answer(d ics.Details) *MyAnswer {
	if d.Organizer == nil || !canBeAnswered(d.Organizer.Addr) || o.has(d.Organizer.Addr) {
		return nil
	}
	if p, id, ok := o.among(d.Attendees); ok {
		return &MyAnswer{p.Addr, id, p.Status}
	}
	return nil
}

// canBeAnswered reports whether mail can be sent to the address.
func canBeAnswered(addr string) bool {
	list, err := mime.ParseAddresses(addr)
	return err == nil && len(list) == 1 && strings.EqualFold(list[0].Addr, addr)
}

func (o ownAddresses) declined(x ics.Occurrence) bool {
	return x.Event.AnswerOf(o.has) == string(Decline)
}
