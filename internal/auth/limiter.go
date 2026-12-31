package auth

import (
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	freeFailures = 5           // failures before the first delay
	userMaxDelay = time.Minute // short, so nobody can lock a user out for long
	ipMaxDelay   = 15 * time.Minute
	forgetAfter  = time.Hour // without attempts, a key starts fresh
	maxKeys      = 10_000    // bounds memory if someone tries endless names

	// Whoever tries codes knows the password. There are only a million, so waiting is worth more than at the
	// password: with these, somebody has 1 in 3,000 after a day.
	codeMaxDelay    = 15 * time.Minute
	codeForgetAfter = 24 * time.Hour
)

// limiter slows down password guessing, per user name and per client address.
// It lives in memory: a restart resets it.
type limiter struct {
	mu      sync.Mutex
	entries map[string]*limitEntry
	now     func() time.Time
}

type limitEntry struct {
	failures     int
	last         time.Time
	blockedUntil time.Time
	forgetAfter  time.Duration
}

func newLimiter() *limiter {
	return &limiter{entries: map[string]*limitEntry{}, now: time.Now}
}

// begin registers a login attempt. It returns how long the client must wait,
// or 0 if the attempt may go ahead. The attempt counts as failed until
// succeeded is called, so parallel requests cannot slip past the limit.
func (l *limiter) begin(name string, ip netip.Addr) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()

	// Refused attempts leave no trace. Otherwise a blocked client could fill the
	// list with made-up names until its own entry is dropped.
	if wait := l.wait(now, userKey(name), ipKey(ip)); wait > 0 {
		return wait
	}
	l.makeRoom(2, now)
	l.get(userKey(name), now).fail(now, userMaxDelay)
	l.get(ipKey(ip), now).fail(now, ipMaxDelay)
	return 0
}

// beginCode is begin for a code after the password. last means that the next one has to wait if this one is wrong,
// for the first time.
func (l *limiter) beginCode(userID int64, ip netip.Addr) (wait time.Duration, last bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if wait := l.wait(now, codeKey(userID), ipKey(ip)); wait > 0 {
		return wait, false
	}
	l.makeRoom(2, now)
	e := l.get(codeKey(userID), now)
	e.forgetAfter = codeForgetAfter
	e.fail(now, codeMaxDelay)
	l.get(ipKey(ip), now).fail(now, ipMaxDelay)
	return 0, e.failures == freeFailures
}

// succeededCode clears the wrong codes of a user.
func (l *limiter) succeededCode(userID int64, ip netip.Addr) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, codeKey(userID))
	l.takeBack(ip)
}

func (l *limiter) wait(now time.Time, keys ...string) (wait time.Duration) {
	for _, key := range keys {
		if e := l.entries[key]; e != nil && !e.stale(now) {
			wait = max(wait, e.blockedUntil.Sub(now))
		}
	}
	return wait
}

// beginAddress is begin for a login without a name.
func (l *limiter) beginAddress(ip netip.Addr) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if wait := l.wait(now, ipKey(ip)); wait > 0 {
		return wait
	}
	l.makeRoom(1, now)
	l.get(ipKey(ip), now).fail(now, ipMaxDelay)
	return 0
}

// succeededAddress takes back an attempt without a name.
func (l *limiter) succeededAddress(ip netip.Addr) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.takeBack(ip)
}

// succeeded clears the user's failures. For the address it only takes back
// this attempt: logging in to one account must not reset guessing at others.
func (l *limiter) succeeded(name string, ip netip.Addr) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.entries, userKey(name))
	l.takeBack(ip)
}

func (l *limiter) takeBack(ip netip.Addr) {
	if e := l.entries[ipKey(ip)]; e != nil {
		e.failures = max(0, e.failures-1)
		e.blockedUntil = time.Time{}
	}
}

// prune drops entries that no longer matter.
func (l *limiter) prune() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.pruneLocked(l.now())
}

func (l *limiter) pruneLocked(now time.Time) {
	for key, e := range l.entries {
		if e.stale(now) {
			delete(l.entries, key)
		}
	}
}

func (l *limiter) get(key string, now time.Time) *limitEntry {
	e := l.entries[key]
	if e == nil || e.stale(now) {
		e = &limitEntry{last: now, forgetAfter: forgetAfter}
		l.entries[key] = e
	}
	return e
}

// makeRoom drops the entries with the fewest failures until n more fit, and
// the oldest of those first. Blocked ones therefore go last.
func (l *limiter) makeRoom(n int, now time.Time) {
	if len(l.entries)+n <= maxKeys {
		return
	}
	l.pruneLocked(now)
	for len(l.entries)+n > maxKeys {
		var key string
		var least *limitEntry
		for k, e := range l.entries {
			if least == nil || e.failures < least.failures || e.failures == least.failures && e.last.Before(least.last) {
				key, least = k, e
			}
		}
		delete(l.entries, key)
	}
}

func (e *limitEntry) stale(now time.Time) bool {
	return now.Sub(e.last) >= e.forgetAfter
}

func (e *limitEntry) fail(now time.Time, maxDelay time.Duration) {
	e.failures++
	e.last = now
	if over := e.failures - freeFailures; over >= 0 {
		// 1s, 2s, 4s, ... The shift is capped to avoid overflow.
		e.blockedUntil = now.Add(min(time.Second<<min(over, 20), maxDelay))
	}
}

func userKey(name string) string { return "user:" + strings.ToLower(name) }

func codeKey(userID int64) string { return "code:" + strconv.FormatInt(userID, 10) }

// ipKey groups IPv6 addresses by /64, the smallest network a client usually
// controls.
func ipKey(ip netip.Addr) string {
	ip = ip.Unmap().WithZone("")
	if ip.Is6() {
		if p, err := ip.Prefix(64); err == nil {
			return "ip:" + p.String()
		}
	}
	return "ip:" + ip.String()
}
