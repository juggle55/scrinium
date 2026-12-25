package auth

import (
	"crypto/rand"
	"sync"
	"time"

	"github.com/juggle55/scrinium/internal/webauthn"
)

const (
	challengeTime = 5 * time.Minute
	maxChallenges = 10_000 // about 2 MB
	// Everyone behind the same address shares these.
	maxChallengesEach = 100
)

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
	owner   string // an address or a user
	expires time.Time
	number  uint64 // the order in which they were given out
}

// challenges remembers in memory what passkeys were asked to sign. Each one works
// once.
type challenges struct {
	mu   sync.Mutex
	open map[string]challenge
	last uint64
	now  func() time.Time
}

func newChallenges() *challenges { return &challenges{open: map[string]challenge{}, now: time.Now} }

// give makes a challenge. If there are too many, the oldest of the same owner
// goes, so that nobody can push out those of others from a single address.
func (c *challenges) give(p purpose, userID int64, party webauthn.Party, owner string) []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	own, oldest, oldestOwn := 0, "", ""
	for key, x := range c.open {
		if !now.Before(x.expires) {
			delete(c.open, key)
			continue
		}
		if oldest == "" || x.number < c.open[oldest].number {
			oldest = key
		}
		if x.owner == owner {
			own++
			if oldestOwn == "" || x.number < c.open[oldestOwn].number {
				oldestOwn = key
			}
		}
	}
	if own >= maxChallengesEach {
		delete(c.open, oldestOwn)
	} else if len(c.open) >= maxChallenges {
		delete(c.open, oldest)
	}
	raw := make([]byte, 32)
	rand.Read(raw) //nolint:errcheck // never fails, see crypto/rand
	c.last++
	c.open[string(raw)] = challenge{p, userID, party, owner, now.Add(challengeTime), c.last}
	return raw
}

// take returns the party that an answer has to be for, once. It is not found if
// the challenge was for something or someone else.
func (c *challenges) take(p purpose, userID int64, raw []byte) (webauthn.Party, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	x, ok := c.open[string(raw)]
	if !ok || x.purpose != p || x.userID != userID {
		return webauthn.Party{}, false
	}
	delete(c.open, string(raw))
	return x.party, c.now().Before(x.expires)
}

// forget drops the challenges for a user.
func (c *challenges) forget(userID int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, x := range c.open {
		if x.userID == userID {
			delete(c.open, key)
		}
	}
}
