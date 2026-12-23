// Package mailsync keeps the cache in step with the IMAP servers: one worker
// per enabled account, each with two connections.
package mailsync

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/secrets"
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
	LastError   string `json:"lastError"`   // empty while everything works
}

// Options tune the timing. Zero values mean the defaults.
type Options struct {
	Poll        time.Duration // between checks of folders without IDLE
	MinBackoff  time.Duration // before the first retry, doubles up to maxBackoff
	TextTimeout time.Duration // for searching the texts of one folder
}

const maxBackoff = 15 * time.Minute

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
	opener  *opener

	textMu     sync.Mutex
	texts      map[int64]*TextSearch // running ones by user
	textClosed bool

	statusMu sync.Mutex
	statuses map[int64]Status
}

type handle struct {
	cancel context.CancelFunc
	done   chan struct{}
	poke   chan struct{} // look at all folders now
}

func NewManager(accounts *accounts.Store, cache *cache.Store, hub *events.Hub, opts Options) *Manager {
	if opts.Poll == 0 {
		opts.Poll = 5 * time.Minute
	}
	if opts.MinBackoff == 0 {
		opts.MinBackoff = 10 * time.Second
	}
	if opts.TextTimeout == 0 {
		opts.TextTimeout = time.Minute
	}
	return &Manager{accounts: accounts, cache: cache, hub: hub, opts: opts, opener: newOpener(accounts),
		workers: map[int64]*handle{}, texts: map[int64]*TextSearch{}, statuses: map[int64]Status{}}
}

// Start starts a worker for every enabled account.
func (m *Manager) Start() error {
	m.mu.Lock()
	m.ctx, m.cancel = context.WithCancel(context.Background())
	m.mu.Unlock()
	ids, err := m.accounts.IDs(m.ctx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		m.Refresh(id)
	}
	return nil
}

// Close stops all workers and waits for them.
func (m *Manager) Close() {
	m.StopSearches()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.opener.close()
	if m.cancel == nil {
		return
	}
	m.cancel()
	for _, h := range m.workers {
		<-h.done
	}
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
	if h := m.workers[accountID]; h != nil {
		h.cancel()
		<-h.done
		delete(m.workers, accountID)
	}
	// Before, so that nobody waits for a connection that is no longer wanted,
	// and after, in case someone just opened one with the old settings.
	m.opener.forget(accountID)
	m.forgetTexts(accountID)
	err := change()
	m.opener.forget(accountID)
	m.forgetTexts(accountID)
	if m.ctx != nil && m.ctx.Err() == nil {
		m.start(accountID)
	}
	return err
}

func (m *Manager) start(accountID int64) {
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
		message := passwordError(err)
		if message == "" {
			message = "The account could not be read."
			slog.Error("cannot start sync", "account", accountID, "err", err)
		}
		m.setStatus(account.UserID, Status{AccountID: accountID, State: Stopped, LastSuccess: last, LastError: message})
		return
	}

	ctx, cancel := context.WithCancel(m.ctx)
	h := &handle{cancel: cancel, done: make(chan struct{}), poke: make(chan struct{}, 1)}
	m.workers[accountID] = h
	w := &worker{
		id: accountID, userID: account.UserID, server: account.IMAP,
		cache: m.cache, opts: m.opts, log: slog.With("account", accountID),
		status:  Status{AccountID: accountID, State: Syncing, LastSuccess: last},
		publish: m.hub.Publish, report: m.setStatus, poke: h.poke,
	}
	go func() {
		defer close(h.done)
		defer cancel()
		w.run(ctx)
	}()
}

// passwordError explains why a stored password cannot be read. It is empty for
// other errors.
func passwordError(err error) string {
	switch {
	case errors.Is(err, accounts.ErrPasswordNeeded):
		return "The stored password cannot be read. Edit the account and enter it again."
	case errors.Is(err, secrets.ErrNoKey):
		return "Scrinium has no secret key, so it cannot read the password."
	}
	return ""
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
	changed := m.statuses[s.AccountID] != s
	m.statuses[s.AccountID] = s
	m.statusMu.Unlock()
	if changed {
		m.hub.Publish(userID, events.Event{Type: events.TypeAccountStatus, Data: s})
	}
}
