package oauth

import (
	"crypto/rand"
	"crypto/sha256"
	"sync"
	"time"

	"github.com/juggle55/scrinium/internal/phrase"
)

const pendingTime = 10 * time.Minute

// Pending is a sign-in that was started and has not come back yet.
type Pending struct {
	Provider *Provider
	UserID   int64
	Verifier string // for PKCE

	AccountID int64 // 0 for a new account
	Email     string
	Name      string
	Color     string
	Icon      string
	Picture   []byte // PNG, or nil
	ReadOnly  bool
}

// Result is how a sign-in ended.
type Result struct {
	AccountID int64       `json:"accountId,omitempty"`
	Error     phrase.Text `json:"error,omitempty"` // why it failed
}

// SignIns remembers sign-ins in memory. Each belongs to the session that
// started it.
type SignIns struct {
	mu      sync.Mutex
	pending map[string]entry[Pending]           // by state
	results map[[sha256.Size]byte]entry[Result] // by session
	now     func() time.Time
}

type entry[T any] struct {
	value   T
	session [sha256.Size]byte
	expires time.Time
}

func NewSignIns() *SignIns {
	return &SignIns{pending: map[string]entry[Pending]{}, results: map[[sha256.Size]byte]entry[Result]{}, now: time.Now}
}

// Start remembers a sign-in and returns its state and PKCE verifier.
func (s *SignIns) Start(session string, p Pending) (state, verifier string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for k, e := range s.pending {
		if !now.Before(e.expires) {
			delete(s.pending, k)
		}
	}
	for k, e := range s.results {
		if !now.Before(e.expires) {
			delete(s.results, k)
		}
	}
	state, p.Verifier = rand.Text(), rand.Text()+rand.Text() // at least 43 characters
	s.pending[state] = entry[Pending]{p, sha256.Sum256([]byte(session)), now.Add(pendingTime)}
	return state, p.Verifier
}

// Take returns the sign-in with this state, once. It is not found if another
// session started it.
func (s *SignIns) Take(session, state string) (Pending, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.pending[state]
	if !ok || e.session != sha256.Sum256([]byte(session)) {
		return Pending{}, false
	}
	delete(s.pending, state)
	return e.value, s.now().Before(e.expires)
}

// Finish keeps the result for the page that asks for it.
func (s *SignIns) Finish(session string, r Result) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := sha256.Sum256([]byte(session))
	s.results[key] = entry[Result]{r, key, s.now().Add(pendingTime)}
}

// Result returns the result of the last sign-in, once.
func (s *SignIns) Result(session string) (Result, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := sha256.Sum256([]byte(session))
	e, ok := s.results[key]
	delete(s.results, key)
	return e.value, ok && s.now().Before(e.expires)
}
