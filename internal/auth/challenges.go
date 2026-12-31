package auth

import (
	"time"

	"github.com/juggle55/scrinium/internal/webauthn"
)

const challengeTime = 5 * time.Minute

type purpose int

const (
	forLogin purpose = iota
	forAdding
	forConfirming
)

type challenge struct {
	purpose purpose
	userID  int64 // 0 for a login
	party   webauthn.Party
}

// challenges are what passkeys were asked to sign. Each one works once.
type challenges struct{ *tickets[challenge] }

func newChallenges() challenges { return challenges{newTickets[challenge](challengeTime)} }

func (c challenges) give(p purpose, userID int64, party webauthn.Party, owner string) []byte {
	return c.tickets.give(owner, challenge{p, userID, party})
}

// take returns the party that an answer has to be for, once. It is not found if
// the challenge was for something or someone else.
func (c challenges) take(p purpose, userID int64, raw []byte) (webauthn.Party, bool) {
	x, ok := c.tickets.take(raw, func(x challenge) bool { return x.purpose == p && x.userID == userID })
	return x.party, ok
}
