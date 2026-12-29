// Package mailsync keeps the cache in step with the IMAP servers: one worker
// per enabled account, each with two connections.
package mailsync

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"slices"
	"sync"
	"time"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/retry"
)

// State is what a worker is doing.
type State string

const (
	Syncing  State = "syncing"  // connecting, or loading older messages
	Idle     State = "idle"     // up to date, waiting for changes
	Retrying State = "retrying" // failed, will try again
	Stopped  State = "stopped"  // failed, waits for the user to edit the account
	Paused   State = "paused"   // switched off by the user
)

// Status is shown to the user.
type Status struct {
	AccountID   int64  `json:"accountId"`
	State       State  `json:"state"`
	LastSuccess string `json:"lastSuccess"` // RFC 3339, empty if never
	// LastError is missing while everything works.
	LastError phrase.Text `json:"lastError,omitempty"`
}

// Options tune the timing. Zero values mean the defaults.
type Options struct {
	Poll        time.Duration // between two rounds, instead of what the user has chosen; for tests
	MinBackoff  time.Duration // before the first retry, see package retry
	TextTimeout time.Duration // for searching the texts of one folder
	// PreviewTimeout is for one batch of them, see previews.go.
	PreviewTimeout time.Duration
	// Arrived is told about new mail in the inbox, but not about what a first
	// sync finds. It must not block.
	Arrived func(userID, accountID int64, messages []Arrival)
}

// Arrival is a new message.
type Arrival struct {
	ID int64
	// Invitation is the part to load with LoadInvitation, or nil.
	Invitation []int
}

// Manager starts and stops the workers.
type Manager struct {
	accounts *accounts.Store
	cache    *cache.Store
	hub      *events.Hub
	opts     Options

	mu      sync.Mutex // guards the fields below; held while a worker stops
	ctx     context.Context
	cancel  context.CancelFunc
	workers map[int64]*handle
	held    map[int64]chan struct{} // accounts whose worker has to wait, see hold
	// Accounts that get a folder with a role right now, see targetOr.
	creating map[int64]chan struct{}
	opener   *opener

	watching sync.WaitGroup // see watch

	textMu     sync.Mutex
	texts      map[int64]*TextSearch // running ones by user
	textClosed bool

	statusMu sync.Mutex
	statuses map[int64]Status
	previews map[int64]*previewQueue // of running workers, by account
}

// watchDeleted is how often to look for accounts that do not exist any more.
const watchDeleted = time.Minute

type handle struct {
	userID int64
	cancel context.CancelFunc
	done   chan struct{}
	poke   chan struct{} // look at all folders now
	look   chan struct{} // look at the inbox now
}

func NewManager(accounts *accounts.Store, cache *cache.Store, hub *events.Hub, opts Options) *Manager {
	if opts.MinBackoff == 0 {
		opts.MinBackoff = 10 * time.Second
	}
	if opts.TextTimeout == 0 {
		opts.TextTimeout = time.Minute
	}
	if opts.PreviewTimeout == 0 {
		opts.PreviewTimeout = time.Minute
	}
	return &Manager{accounts: accounts, cache: cache, hub: hub, opts: opts, opener: newOpener(accounts),
		workers: map[int64]*handle{}, held: map[int64]chan struct{}{}, creating: map[int64]chan struct{}{}, texts: map[int64]*TextSearch{}, statuses: map[int64]Status{}, previews: map[int64]*previewQueue{}}
}

// Start starts a worker for every enabled account.
func (m *Manager) Start() error {
	m.mu.Lock()
	m.ctx, m.cancel = context.WithCancel(context.Background())
	m.mu.Unlock()
	ids, err := m.accounts.WithMail(m.ctx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		m.Refresh(id)
	}
	m.watching.Go(func() { m.watch(m.ctx) })
	return nil
}

// Close stops all workers and waits for them.
func (m *Manager) Close() {
	m.StopSearches()
	m.mu.Lock()
	m.opener.close()
	if m.cancel != nil {
		m.cancel()
	}
	for _, h := range m.workers {
		<-h.done
	}
	m.mu.Unlock()
	m.watching.Wait() // without the lock, which it may be waiting for
}

// watch stops the workers of accounts that are gone. The command line deletes users
// in another process, which cannot tell this one.
func (m *Manager) watch(ctx context.Context) {
	ticker := time.NewTicker(watchDeleted)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if err := m.dropDeleted(ctx); err != nil && ctx.Err() == nil {
			slog.Error("cannot look for deleted accounts", "err", err)
		}
	}
}

func (m *Manager) dropDeleted(ctx context.Context) error {
	ids, err := m.accounts.WithMail(ctx)
	if err != nil {
		return err
	}
	var gone []int64
	m.statusMu.Lock()
	for id := range m.statuses { // every worker has one
		if !slices.Contains(ids, id) {
			gone = append(gone, id)
		}
	}
	m.statusMu.Unlock()
	for _, id := range gone {
		m.Refresh(id)
	}
	return nil
}

// Poke makes the worker of an account look at all folders now.
func (m *Manager) Poke(accountID int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if h := m.workers[accountID]; h != nil {
		select {
		case h.poke <- struct{}{}:
		default:
		}
	}
}

// PaceChanged makes the workers of a user look now, and from then on as often as the user has chosen
// since. Those that wait after an error go on waiting.
func (m *Manager) PaceChanged(userID int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, h := range m.workers {
		if h.userID == userID {
			h.hurry()
		}
	}
}

// hurry does not wait: one that has not begun yet is about to look anyway.
func (h *handle) hurry() {
	for _, c := range []chan struct{}{h.look, h.poke} {
		select {
		case c <- struct{}{}:
		default:
		}
	}
}

// SyncNow makes the workers of all accounts of a user look for changes now, in the
// inbox, too. Until they have, their state is Syncing. One that waits after an error
// tries again. One that was refused by the server stays stopped: more attempts with
// the same password could lock the account.
func (m *Manager) SyncNow(userID int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, h := range m.workers {
		if h.userID != userID {
			continue
		}
		switch s := m.Status(id); s.State {
		case Retrying:
			m.halt(id)
			m.resume(id)
		case Idle:
			s.State = Syncing // before the worker can finish
			m.setStatus(userID, s)
			fallthrough
		default:
			h.hurry()
		}
	}
}

// Refresh restarts the worker of an account.
func (m *Manager) Refresh(accountID int64) {
	m.Change(accountID, func() error { return nil }) //nolint:errcheck // always nil
}

// Change stops the worker of an account, runs change, and starts the worker
// again if the account still exists and is enabled. While change runs, nothing
// else writes to the account's cache.
func (m *Manager) Change(accountID int64, change func() error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.awaitHeld(accountID)
	m.halt(accountID)
	err := change()
	m.resume(accountID)
	return err
}

// hold is Change for what waits for a mail server: meanwhile, everything goes on for the
// other accounts.
func (m *Manager) hold(accountID int64, change func() error) error {
	m.mu.Lock()
	m.awaitHeld(accountID)
	over := make(chan struct{})
	m.held[accountID] = over
	m.halt(accountID)
	m.mu.Unlock()

	defer func() { // also after a panic
		m.mu.Lock()
		defer m.mu.Unlock()
		delete(m.held, accountID)
		close(over)
		m.resume(accountID)
	}()
	return change()
}

// settled waits until nobody holds an account.
func (m *Manager) settled(accountID int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.awaitHeld(accountID)
}

// awaitHeld waits until nobody holds an account. The caller has the lock, which is free
// meanwhile.
func (m *Manager) awaitHeld(accountID int64) {
	for m.held[accountID] != nil {
		over := m.held[accountID]
		m.mu.Unlock()
		<-over
		m.mu.Lock()
	}
}

// RemoveUser stops the workers of all accounts of a user and runs remove, which
// deletes the user and returns the accounts that they had. If it fails, the workers
// start again.
func (m *Manager) RemoveUser(userID int64, remove func() (accounts []int64, err error)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	halted := map[int64]bool{}
	for id, h := range m.workers {
		if h.userID == userID {
			m.halt(id)
			halted[id] = true
		}
	}
	accounts, err := remove()
	for _, id := range accounts { // also those that are paused
		halted[id] = true
	}
	for id := range halted {
		m.resume(id)
	}
	return err
}

// halt ends everything that uses an account. The caller holds the lock.
func (m *Manager) halt(accountID int64) {
	if h := m.workers[accountID]; h != nil {
		h.cancel()
		<-h.done
		delete(m.workers, accountID)
		m.statusMu.Lock()
		delete(m.previews, accountID)
		m.statusMu.Unlock()
	}
	// Before the change, so that nobody waits for a connection that is no longer
	// wanted. After it, resume does the same.
	m.opener.forget(accountID)
	m.forgetTexts(accountID)
}

// resume starts the worker of an account after halt, unless it is gone or not
// enabled any more. The caller holds the lock.
func (m *Manager) resume(accountID int64) {
	// Someone may have just opened one with the old settings.
	m.opener.forget(accountID)
	m.forgetTexts(accountID)
	if m.ctx != nil && m.ctx.Err() == nil {
		m.start(accountID)
	}
}

func (m *Manager) start(accountID int64) {
	if m.held[accountID] != nil {
		return // whoever holds it does that afterwards
	}
	account, err := m.accounts.ForSync(m.ctx, accountID)
	last := m.Status(accountID).LastSuccess
	if last == "" { // first time since the program started
		var err error
		if last, err = m.cache.LastSynced(m.ctx, accountID); err != nil {
			slog.Error("cannot read the last sync time", "account", accountID, "err", err)
		}
	}
	switch {
	case errors.Is(err, accounts.ErrNotFound):
		m.statusMu.Lock()
		delete(m.statuses, accountID)
		m.statusMu.Unlock()
		return
	case !account.Enabled && account.UserID != 0:
		m.setStatus(account.UserID, Status{AccountID: accountID, State: Paused, LastSuccess: last})
		return
	case err != nil:
		message := accounts.Explain(err)
		if message == nil {
			message = phrase.AccountUnreadable.Say()
			slog.Error("cannot start sync", "account", accountID, "err", err)
		}
		m.setStatus(account.UserID, Status{AccountID: accountID, State: Stopped, LastSuccess: last, LastError: message})
		return
	}

	ctx, cancel := context.WithCancel(m.ctx)
	h := &handle{userID: account.UserID, cancel: cancel, done: make(chan struct{}), poke: make(chan struct{}, 1), look: make(chan struct{}, 1)}
	m.workers[accountID] = h
	w := &worker{
		id: accountID, userID: account.UserID, server: account.IMAP,
		cache: m.cache, opts: m.opts, log: slog.With("account", accountID),
		status:  Status{AccountID: accountID, State: Syncing, LastSuccess: last},
		publish: m.hub.Publish, report: m.setStatus, poke: h.poke, look: h.look,
		rounds: func() accounts.Rounds { return m.accounts.RoundsOf(ctx, accountID) },
		wanted: previewQueue{wake: make(chan struct{}, 1)}, previewBackoff: retry.Backoff{Shortest: m.opts.MinBackoff}, failedPreviews: map[int64]bool{},
	}
	m.statusMu.Lock()
	m.previews[accountID] = &w.wanted
	m.statusMu.Unlock()
	go func() {
		defer close(h.done)
		defer cancel()
		w.run(ctx)
	}()
}

// Status returns the state of an account.
func (m *Manager) Status(accountID int64) Status {
	m.statusMu.Lock()
	defer m.statusMu.Unlock()
	if s, ok := m.statuses[accountID]; ok {
		return s
	}
	return Status{AccountID: accountID, State: Syncing}
}

func (m *Manager) setStatus(userID int64, s Status) {
	m.statusMu.Lock()
	changed := !reflect.DeepEqual(m.statuses[s.AccountID], s)
	m.statuses[s.AccountID] = s
	m.statusMu.Unlock()
	if changed {
		m.hub.Publish(userID, events.Event{Type: events.TypeAccountStatus, Data: s})
	}
}
