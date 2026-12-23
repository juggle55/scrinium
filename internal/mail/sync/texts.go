package mailsync

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/mail/search"
)

const (
	// MaxTextHits is how many messages a text search finds at most.
	MaxTextHits = 1000

	maxFoundUIDs = 5_000_000 // a server that finds more is broken
)

var (
	// ErrReplaced ends a text search when the user starts another one.
	ErrReplaced = errors.New("replaced by another search")
	// ErrLimit ends a text search that found MaxTextHits messages.
	ErrLimit = errors.New("too many hits")

	errClosing = errors.New("shutting down")
	errChanged = errors.New("the account was changed")
	errTooSlow = errors.New("the server did not answer in time")
)

// TextEvent reports on a text search in one account.
type TextEvent struct {
	AccountID int64
	IDs       []int64 // messages found
	Done      bool    // the last event of this account, the rest belongs to it
	Error     string  // for the user
	// Incomplete means that the server found messages that are not cached.
	Incomplete bool
}

// TextSearch is a running search of message texts on the mail servers.
type TextSearch struct {
	Accounts []int64        // that are searched
	Events   chan TextEvent // closed at the end

	ctx    context.Context
	cancel context.CancelCauseFunc
	done   chan struct{}

	mu       sync.Mutex
	left     int // hits until the limit
	accounts map[int64]context.CancelCauseFunc
}

// Err tells why a search ended early: ErrReplaced, ErrLimit or another reason.
// It is nil as long as the search is running, and if it ran to its end.
func (t *TextSearch) Err() error { return context.Cause(t.ctx) }

// Cancel ends the search and closes its connections.
func (t *TextSearch) Cancel() { t.cancel(nil) }

// SearchTexts lets the mail servers search the texts of a user's messages. A
// search of the same user that is still running ends. The caller must cancel
// the search or ctx in the end.
func (m *Manager) SearchTexts(ctx context.Context, userID int64, q search.Query, mailboxID int64) (*TextSearch, error) {
	folders, err := m.cache.TextFolders(ctx, userID, q, mailboxID)
	if err != nil {
		return nil, err
	}
	if !q.NeedsTexts() {
		folders = nil
	}
	t := &TextSearch{Accounts: []int64{}, Events: make(chan TextEvent), done: make(chan struct{}),
		left: MaxTextHits, accounts: map[int64]context.CancelCauseFunc{}}
	t.ctx, t.cancel = context.WithCancelCause(ctx)
	byAccount := map[int64][]cache.Target{}
	for _, f := range folders {
		if byAccount[f.AccountID] == nil {
			t.Accounts = append(t.Accounts, f.AccountID)
		}
		byAccount[f.AccountID] = append(byAccount[f.AccountID], f)
	}
	slices.Sort(t.Accounts)

	// Wait for the other search to end, because its connections count, too.
	for {
		m.textMu.Lock()
		if m.textClosed {
			m.textMu.Unlock()
			t.cancel(errClosing)
			return nil, errClosing
		}
		old := m.texts[userID]
		if old == nil {
			m.texts[userID] = t
			m.textMu.Unlock()
			break
		}
		m.textMu.Unlock()
		old.cancel(ErrReplaced)
		select {
		case <-old.done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	// All of them before the first one starts, for forgetTexts.
	run := make([]context.Context, len(t.Accounts))
	t.mu.Lock()
	for i, id := range t.Accounts {
		run[i], t.accounts[id] = context.WithCancelCause(t.ctx)
	}
	t.mu.Unlock()
	var wg sync.WaitGroup
	for i, id := range t.Accounts {
		wg.Go(func() {
			event := TextEvent{AccountID: id, Done: true}
			var err error
			event.Incomplete, err = m.searchAccount(run[i], t, id, byAccount[id], q)
			if err != nil {
				event.Error = textError(run[i], id, err)
			}
			t.send(event)
		})
	}
	go func() {
		wg.Wait()
		m.textMu.Lock()
		delete(m.texts, userID)
		m.textMu.Unlock()
		close(t.done)
		close(t.Events)
	}()
	return t, nil
}

func (t *TextSearch) send(e TextEvent) {
	select {
	case t.Events <- e:
	case <-t.ctx.Done():
	}
}

// found passes hits on until there are too many.
func (t *TextSearch) found(accountID int64, ids []int64) {
	t.mu.Lock()
	limited := len(ids) > t.left
	ids = ids[:min(len(ids), t.left)]
	t.left -= len(ids)
	t.mu.Unlock()
	if len(ids) > 0 {
		t.send(TextEvent{AccountID: accountID, IDs: ids})
	}
	if limited {
		t.cancel(ErrLimit)
	}
}

// StopSearches ends all text searches and allows no new ones.
func (m *Manager) StopSearches() {
	m.textMu.Lock()
	m.textClosed = true
	running := make([]*TextSearch, 0, len(m.texts))
	for _, t := range m.texts {
		running = append(running, t)
	}
	m.textMu.Unlock()
	for _, t := range running {
		t.cancel(errClosing)
		<-t.done
	}
}

// forgetTexts ends searches in an account that is about to change.
func (m *Manager) forgetTexts(accountID int64) {
	m.textMu.Lock()
	defer m.textMu.Unlock()
	for _, t := range m.texts {
		t.mu.Lock()
		if cancel := t.accounts[accountID]; cancel != nil {
			cancel(errChanged)
		}
		t.mu.Unlock()
	}
}

// searchAccount searches folder by folder, with a connection of its own: a
// search can take long, and must not hold up opening messages or syncing.
func (m *Manager) searchAccount(ctx context.Context, t *TextSearch, accountID int64, folders []cache.Target, q search.Query) (incomplete bool, err error) {
	account, err := m.accounts.ForSync(ctx, accountID)
	if err != nil {
		return false, err
	}
	dialCtx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	c, err := connect.IMAP(dialCtx, account.IMAP, nil)
	if err != nil {
		return false, err
	}
	defer c.Close()
	for _, f := range folders {
		missing, err := m.searchFolder(ctx, t, c, account.IMAP, f, q)
		if err != nil {
			return incomplete, err
		}
		incomplete = incomplete || missing
	}
	return incomplete, nil
}

func (m *Manager) searchFolder(ctx context.Context, t *TextSearch, c *imapclient.Client, server connect.Server, f cache.Target, q search.Query) (incomplete bool, err error) {
	// go-imap's commands do not take a context.
	ctx, cancel := context.WithTimeoutCause(ctx, m.opts.TextTimeout, errTooSlow)
	defer cancel()
	defer func() {
		if err != nil && context.Cause(ctx) == errTooSlow {
			err = errTooSlow // instead of a closed connection
		}
	}()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()

	selected, err := c.Select(f.Name, &imap.SelectOptions{ReadOnly: true}).Wait()
	var refused *imap.Error
	if errors.As(err, &refused) {
		return true, nil // probably deleted, the next sync notices
	} else if err != nil {
		return false, err
	}
	if selected.NumMessages == 0 {
		return false, nil
	}
	// One command for each word. In a single one, a word that is only in the
	// subject would have to match by the rules of the server.
	found := map[int][]uint32{}
	for i, word := range q {
		if word.Kind != search.Any {
			continue
		}
		criteria := days(q)
		criteria.Body = []string{word.Text}
		data, err := c.UIDSearch(criteria, nil).Wait()
		if errors.As(err, &refused) {
			if refused.Code == imap.ResponseCodeInUse {
				err = errTooSlow // Dovecot gave up waiting for its index
			} else {
				err = &connect.Error{Kind: connect.Other, Message: "The server refused the search." + server.Quote(refused.Text), Err: err}
			}
		}
		if err != nil {
			return false, err
		}
		if found[i], err = uids(data); err != nil {
			return false, err
		}
	}
	ids, incomplete, err := m.cache.MatchTexts(ctx, f, selected.UIDValidity, q, found, MaxTextHits+1)
	if err == nil {
		t.found(f.AccountID, ids)
	}
	return incomplete, err
}

// days narrows a search on the server. The exact limits are checked in the
// cache: IMAP only knows days, in the time zone of the server.
func days(q search.Query) *imap.SearchCriteria {
	c := &imap.SearchCriteria{}
	for _, cond := range q {
		switch {
		case cond.Not:
		case cond.Kind == search.After:
			if since := cond.Time.UTC().AddDate(0, 0, -1); since.After(c.Since) {
				c.Since = since
			}
		case cond.Kind == search.Before:
			if before := cond.Time.UTC().AddDate(0, 0, 2); c.Before.IsZero() || before.Before(c.Before) {
				c.Before = before
			}
		}
	}
	return c
}

// uids reads the result of a search. go-imap's AllUIDs panics if a server
// sends nonsense.
func uids(data *imap.SearchData) ([]uint32, error) {
	set, _ := data.All.(imap.UIDSet)
	total := uint64(0)
	for _, r := range set {
		if r.Start == 0 || r.Stop < r.Start {
			return nil, errors.New("the server sent an invalid search result")
		}
		total += uint64(r.Stop-r.Start) + 1
	}
	if total > maxFoundUIDs {
		return nil, errors.New("the server sent an invalid search result")
	}
	out := make([]uint32, 0, total)
	for _, r := range set {
		for uid := uint64(r.Start); uid <= uint64(r.Stop); uid++ {
			out = append(out, uint32(uid))
		}
	}
	return out, nil
}

// textError explains to the user why an account could not be searched.
func textError(ctx context.Context, accountID int64, err error) string {
	var refused *connect.Error
	switch cause := context.Cause(ctx); {
	case errors.Is(cause, errChanged):
		return "The account was changed. Search again."
	case cause != nil:
		return "" // nobody will see it
	case errors.Is(err, accounts.ErrNotFound):
		return "The account was deleted."
	case errors.As(err, &refused):
		return refused.Message
	case errors.Is(err, errTooSlow), errors.Is(err, context.DeadlineExceeded):
		return "The server did not answer in time. It may still be preparing its search, so try again later."
	}
	if message := accounts.Explain(err); message != "" {
		return message
	}
	// Errors of the connection never quote what was searched for.
	slog.Warn("text search failed", "account", accountID, "err", err)
	return "The connection to the server was lost."
}
