package auth

import (
	"fmt"
	"net/netip"
	"testing"
	"time"
)

func newTestLimiter() (*limiter, *clock) {
	c := &clock{t: time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)}
	l := newLimiter()
	l.now = c.now
	return l, c
}

func addr(i int) netip.Addr { return netip.AddrFrom4([4]byte{198, 51, byte(i >> 8), byte(i)}) }

// delays makes n attempts, waiting out each delay, and returns the delays.
func delays(l *limiter, c *clock, n int, attempt func(i int) (string, netip.Addr)) []time.Duration {
	var out []time.Duration
	for i := range n {
		name, ip := attempt(i)
		wait := l.begin(name, ip)
		out = append(out, wait)
		if wait > 0 {
			c.advance(wait)
			l.begin(name, ip)
		}
	}
	return out
}

func TestLimiterDelaysGrowPerUser(t *testing.T) {
	l, c := newTestLimiter()
	got := delays(l, c, 20, func(i int) (string, netip.Addr) { return "alice", addr(i) }) // a new address each time
	for i, want := range []time.Duration{0, 0, 0, 0, 0, 1 * time.Second, 2 * time.Second, 4 * time.Second} {
		if got[i] != want {
			t.Errorf("attempt %d: delay %v, want %v", i+1, got[i], want)
		}
	}
	if last := got[len(got)-1]; last != userMaxDelay {
		t.Errorf("delay grows to %v, want the cap %v", last, userMaxDelay)
	}
	if wait := l.begin("bob", testIP); wait != 0 {
		t.Errorf("another user has to wait %v", wait)
	}
}

func TestLimiterDelaysGrowPerAddress(t *testing.T) {
	l, c := newTestLimiter()
	got := delays(l, c, 20, func(i int) (string, netip.Addr) { return fmt.Sprint("user", i), testIP })
	if got[4] != 0 || got[5] != time.Second || got[19] != ipMaxDelay {
		t.Errorf("delays = %v", got)
	}
}

func TestLimiterCountsParallelAttempts(t *testing.T) {
	l, _ := newTestLimiter()
	allowed := 0
	for range 100 { // none of them has finished yet
		if l.begin("alice", testIP) == 0 {
			allowed++
		}
	}
	if allowed != freeFailures {
		t.Errorf("%d attempts allowed at once, want %d", allowed, freeFailures)
	}
}

func TestLimiterSuccess(t *testing.T) {
	l, _ := newTestLimiter()
	for range freeFailures - 1 {
		l.begin("alice", testIP)
	}
	l.begin("bob", testIP) // bob logs in from the same address
	l.succeeded("bob", testIP)
	if wait := l.begin("alice", addr(1)); wait != 0 {
		t.Errorf("fifth attempt for alice delayed by %v", wait)
	}
	if wait := l.begin("alice", addr(2)); wait == 0 {
		t.Error("bob's login reset the failures for alice")
	}
	l.begin("carol", testIP)
	if wait := l.begin("dave", testIP); wait == 0 {
		t.Error("bob's login reset the failures of the address")
	}
}

func TestLimiterForgetsAndStaysBounded(t *testing.T) {
	l, c := newTestLimiter()
	for range freeFailures {
		l.begin("alice", testIP)
	}
	c.advance(forgetAfter)
	if wait := l.begin("alice", testIP); wait != 0 {
		t.Errorf("still delayed by %v after %v", wait, forgetAfter)
	}
	for i := range maxKeys + 500 {
		l.begin(fmt.Sprint("user", i), addr(i))
	}
	if len(l.entries) > maxKeys {
		t.Errorf("%d entries, want at most %d", len(l.entries), maxKeys)
	}
	c.advance(forgetAfter)
	if l.prune(); len(l.entries) != 0 {
		t.Errorf("%d entries left after prune", len(l.entries))
	}
}

// A blocked client must not be able to push its own block out of the list.
func TestBlockedClientsCannotFillTheLimiter(t *testing.T) {
	l, _ := newTestLimiter()
	for range freeFailures {
		l.begin("alice", testIP)
	}
	before := len(l.entries)
	for i := range maxKeys + 500 {
		if l.begin(fmt.Sprint("user", i), testIP) == 0 {
			t.Fatalf("attempt %d was allowed", i)
		}
	}
	if len(l.entries) != before {
		t.Errorf("%d entries, want %d", len(l.entries), before)
	}
}

func TestLimiterKeepsBlocksWhenFull(t *testing.T) {
	l, c := newTestLimiter()
	for range freeFailures + 3 { // the last ones wait
		c.advance(l.begin("alice", testIP))
		l.begin("alice", testIP)
	}
	for i := range maxKeys { // from many addresses
		l.begin(fmt.Sprint("user", i), addr(i))
	}
	if l.begin("alice", addr(maxKeys)) == 0 || l.begin("bob", testIP) == 0 {
		t.Error("the blocks were dropped")
	}
	if len(l.entries) > maxKeys {
		t.Errorf("%d entries", len(l.entries))
	}
}

func TestIPKeyGroupsIPv6Networks(t *testing.T) {
	key := func(s string) string { return ipKey(netip.MustParseAddr(s)) }
	if key("2001:db8::1") != key("2001:db8::ffff:1") {
		t.Error("addresses in one /64 have different keys")
	}
	if key("2001:db8::1") == key("2001:db8:0:1::1") {
		t.Error("different /64 networks share a key")
	}
	if key("::ffff:192.0.2.1") != key("192.0.2.1") {
		t.Error("IPv4-mapped address differs from IPv4")
	}
}
