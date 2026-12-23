package oauth

import (
	"testing"
	"time"

	"github.com/juggle55/scrinium/internal/phrase"
)

func TestSignInsBelongToOneSessionAndWorkOnce(t *testing.T) {
	s := NewSignIns()
	now := time.Now()
	s.now = func() time.Time { return now }
	state, verifier := s.Start("alice", Pending{UserID: 1})
	if len(verifier) < 43 || len(verifier) > 128 { // RFC 7636
		t.Errorf("verifier has %d characters", len(verifier))
	}
	for _, c := range [][2]string{{"alice", ""}, {"alice", "unknown"}, {"bob", state}, {"", state}} {
		if _, ok := s.Take(c[0], c[1]); ok {
			t.Errorf("session %q took state %q", c[0], c[1])
		}
	}
	if p, ok := s.Take("alice", state); !ok || p.UserID != 1 || p.Verifier != verifier {
		t.Errorf("got %+v, %v", p, ok)
	}
	if _, ok := s.Take("alice", state); ok {
		t.Error("state worked twice")
	}

	state, _ = s.Start("alice", Pending{})
	now = now.Add(pendingTime)
	if _, ok := s.Take("alice", state); ok {
		t.Error("expired state worked")
	}
	s.Start("alice", Pending{})
	now = now.Add(pendingTime)
	s.Start("alice", Pending{})
	if len(s.pending) != 1 {
		t.Errorf("%d sign-ins are remembered, want 1", len(s.pending))
	}
}

func TestResultIsToldOnce(t *testing.T) {
	s := NewSignIns()
	s.Finish("alice", Result{Error: phrase.Untranslated("x")})
	if _, ok := s.Result("bob"); ok {
		t.Error("another session sees the result")
	}
	if r, ok := s.Result("alice"); !ok || r.Error.String() != "x" {
		t.Errorf("got %+v, %v", r, ok)
	}
	if _, ok := s.Result("alice"); ok {
		t.Error("result told twice")
	}
}
