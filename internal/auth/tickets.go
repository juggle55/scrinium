package auth

import (
	"crypto/rand"
	"sync"
	"time"
)

const (
	maxTickets = 10_000 // a few MB
	// Everyone behind the same address shares these.
	maxTicketsEach = 100
)

type ticket[T any] struct {
	value   T
	owner   string // an address or a user
	expires time.Time
	number  uint64 // the order in which they were given out
}

// tickets remembers in memory, for a short time, what somebody has begun. Whoever has a
// ticket can go on with it.
type tickets[T any] struct {
	mu       sync.Mutex
	open     map[string]ticket[T]
	last     uint64
	lifetime time.Duration
	now      func() time.Time
}

func newTickets[T any](lifetime time.Duration) *tickets[T] {
	return &tickets[T]{open: map[string]ticket[T]{}, lifetime: lifetime, now: time.Now}
}

// give makes a ticket. If there are too many, the oldest of the same owner goes, so that
// nobody can push out those of others from a single address.
func (c *tickets[T]) give(owner string, value T) []byte {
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
	if own >= maxTicketsEach {
		delete(c.open, oldestOwn)
	} else if len(c.open) >= maxTickets {
		delete(c.open, oldest)
	}
	raw := make([]byte, 32)
	rand.Read(raw) //nolint:errcheck // never fails, see crypto/rand
	c.last++
	c.open[string(raw)] = ticket[T]{value, owner, now.Add(c.lifetime), c.last}
	return raw
}

// look returns what a ticket is for, and keeps it.
func (c *tickets[T]) look(raw []byte) (value T, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	x, ok := c.open[string(raw)]
	if !ok || !c.now().Before(x.expires) {
		return value, false
	}
	return x.value, true
}

// take returns what a ticket is for, once. One that does not fit stays.
func (c *tickets[T]) take(raw []byte, fits func(T) bool) (value T, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	x, ok := c.open[string(raw)]
	if !ok || !fits(x.value) {
		return value, false
	}
	delete(c.open, string(raw))
	if !c.now().Before(x.expires) {
		return value, false
	}
	return x.value, true
}

func (c *tickets[T]) forget(which func(T) bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key, x := range c.open {
		if which(x.value) {
			delete(c.open, key)
		}
	}
}
