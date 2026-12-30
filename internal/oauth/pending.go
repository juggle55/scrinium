package oauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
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
	// Waiting means that the user has not entered the code yet, so there is no result.
	Waiting bool `json:"waiting,omitempty"`
}

// SignIns remembers sign-ins in memory. Each belongs to the session that
// started it.
type SignIns struct {
	mu      sync.Mutex
	pending map[string]entry[Pending]           // by state
	results map[[sha256.Size]byte]entry[Result] // by session
	waiting map[[sha256.Size]byte]*Waiting      // for a code, by session
	now     func() time.Time
}

type entry[T any] struct {
	value   T
	session [sha256.Size]byte
	expires time.Time
}

func NewSignIns() *SignIns {
	return &SignIns{pending: map[string]entry[Pending]{}, results: map[[sha256.Size]byte]entry[Result]{}, waiting: map[[sha256.Size]byte]*Waiting{}, now: time.Now}
}

// Start remembers a sign-in and returns its state and PKCE verifier.
func (s *SignIns) Start(session string, p Pending) (state, verifier string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.forgetOld()
	state, p.Verifier = rand.Text(), rand.Text()+rand.Text() // at least 43 characters
	s.pending[state] = entry[Pending]{p, sha256.Sum256([]byte(session)), s.now().Add(pendingTime)}
	return state, p.Verifier
}

// forgetOld deletes what has expired. The caller holds the lock.
func (s *SignIns) forgetOld() {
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
	for k, w := range s.waiting {
		if !now.Before(w.code.Expires) {
			delete(s.waiting, k)
		}
	}
}

// Waiting is a sign-in whose code the user has not entered yet. Nothing runs in the background: the
// page that shows the code asks again and again, and if it is closed, nothing happens any more.
type Waiting struct {
	Pending
	asking sync.Mutex
	code   Code
	next   time.Time
	now    func() time.Time
}

// StartCode remembers a sign-in with a code. It takes the place of one that the session has started before.
func (s *SignIns) StartCode(session string, p Pending, c Code) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.forgetOld()
	key := sha256.Sum256([]byte(session))
	delete(s.results, key)
	s.waiting[key] = &Waiting{Pending: p, code: c, next: s.now().Add(c.pause), now: s.now}
}

// Waiting returns the sign-in with a code that this session has started.
func (s *SignIns) Waiting(session string) (*Waiting, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, ok := s.waiting[sha256.Sum256([]byte(session))]
	return w, ok
}

// Done forgets a sign-in with a code, unless another one has taken its place.
func (s *SignIns) Done(session string, w *Waiting) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if key := sha256.Sum256([]byte(session)); s.waiting[key] == w {
		delete(s.waiting, key)
	}
}

// Begin says that a caller looks after this sign-in now, and is false if another one does.
func (w *Waiting) Begin() bool { return w.asking.TryLock() }

// End lets the next one.
func (w *Waiting) End() { w.asking.Unlock() }

// Ask asks the provider for the tokens, but not more often than it wants. waiting means that the user
// has not entered the code yet. It belongs between Begin and End.
func (w *Waiting) Ask(ctx context.Context) (t Token, waiting bool, err error) {
	now := w.now()
	if !now.Before(w.code.Expires) {
		return t, false, &Error{Message: phrase.SignInExpired.Say()}
	}
	if now.Before(w.next) {
		return t, true, nil
	}
	t, slower, err := w.Provider.redeem(ctx, w.code)
	if slower {
		w.code.pause += usualPause
	}
	w.next = w.now().Add(w.code.pause)
	return t, errors.Is(err, errWaiting), err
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
