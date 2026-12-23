package retry

import (
	"testing"
	"time"
)

func TestDelay(t *testing.T) {
	for failures, want := range map[int]time.Duration{0: time.Second, 1: 2 * time.Second, 3: 8 * time.Second, 4: 10 * time.Second, 19: 10 * time.Second, 500: 10 * time.Second} {
		if got := Delay(time.Second, 10*time.Second, failures); got != want {
			t.Errorf("after %d failures: %v, want %v", failures, got, want)
		}
	}
}

func TestBackoff(t *testing.T) {
	b := Backoff{Shortest: time.Minute}
	for i, want := range []time.Duration{1, 2, 4, 8, 15, 15} {
		want *= time.Minute
		if got := b.Next(); got < want/2 || got > want {
			t.Errorf("wait %d: %v, want between %v and %v", i, got, want/2, want)
		}
	}
	b.Worked()
	if got := b.Next(); got > time.Minute {
		t.Errorf("after a success: %v", got)
	}
}

func TestRefused(t *testing.T) {
	var b Backoff
	if !b.Refused() {
		t.Error("a login that never worked is tried again")
	}
	b.Worked()
	if b.Refused() || b.Refused() || !b.Refused() {
		t.Error("a login that worked should be given up after three refusals")
	}
}
