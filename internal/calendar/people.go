package calendar

import (
	"context"
	"strings"

	"github.com/juggle55/scrinium/internal/calendar/ics"
	"github.com/juggle55/scrinium/internal/calendar/queries"
	"github.com/juggle55/scrinium/internal/mail/mime"
)

// ownAddress is one that the user can send from.
type ownAddress struct {
	senderID      int64
	address, name string
}

type ownAddresses []ownAddress

// own returns the addresses of the user, those of accountID first.
func (s *Store) own(ctx context.Context, userID, accountID int64) (out ownAddresses, err error) {
	rows, err := s.q.OwnAddresses(ctx, queries.OwnAddressesParams{UserID: userID, FirstAccountID: accountID})
	for _, a := range rows {
		out = append(out, ownAddress{senderID: a.ID, address: a.Address, name: a.Name})
	}
	return out, err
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
