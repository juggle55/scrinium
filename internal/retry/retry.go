// Package retry decides when to try again after something failed.
package retry

import (
	"math/rand/v2"
	"time"
)

const (
	longest     = 15 * time.Minute
	maxRefusals = 3
)

// Delay doubles shortest with every earlier failure, up to longest.
func Delay(shortest, longest time.Duration, failures int) time.Duration {
	if failures >= 20 { // otherwise it would overflow
		return longest
	}
	return min(shortest<<failures, longest)
}

// Backoff is for connections that are always needed, such as those of a sync.
type Backoff struct {
	Shortest time.Duration // before the first retry, doubles up to 15 minutes

	failures int
	refusals int
	worked   bool
}

// Worked starts over after a success.
func (b *Backoff) Worked() { b.failures, b.refusals, b.worked = 0, 0, true }

// Next returns how long to wait after a failure. Half of it is random, so that
// not everyone tries again at the same moment.
func (b *Backoff) Next() time.Duration {
	wait := Delay(b.Shortest, longest, b.failures)
	b.failures++
	return wait/2 + rand.N(wait/2+1)
}

// Refused is called when the server refuses the login, and tells whether to give
// up. Servers sometimes refuse a good password for a moment, for example with
// too many connections. Without an earlier success, assume that it is wrong.
func (b *Backoff) Refused() (giveUp bool) {
	b.refusals++
	return !b.worked || b.refusals >= maxRefusals
}
