package mailsync

import (
	"container/list"
	"context"
	"errors"
	"io"
	"slices"
	"sync"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/mail/mime"
)

const (
	// MaxMessageSize is the largest message that can be opened, in bytes.
	MaxMessageSize = 50 << 20

	openCacheSize = 50 << 20        // bytes of parsed messages kept in memory
	openTimeout   = 2 * time.Minute // for one message, including logging in
	openIdle      = 3 * time.Minute // until an unused connection is closed
)

var (
	// ErrGone means that a message is no longer on the server.
	ErrGone = errors.New("the message is no longer on the server")
	// ErrTooLarge means that a message exceeds MaxMessageSize.
	ErrTooLarge = errors.New("the message is too large")
)

// Open returns a message, from memory or from the server. Nothing changes on
// the server.
func (m *Manager) Open(ctx context.Context, l cache.Location) (*mime.Message, error) {
	if l.Size > MaxMessageSize {
		return nil, ErrTooLarge
	}
	msg, err := m.opener.open(ctx, l)
	if err != nil {
		return nil, err
	}
	if !l.HasSnippet { // also if loading it alone has failed
		err = m.cache.SetSnippet(ctx, l, msg.Snippet())
	}
	return msg, err
}

// opener fetches single messages for the user. It has its own connection per
// account, because those of the worker are busy waiting or loading.
type opener struct {
	accounts *accounts.Store

	mu    sync.Mutex
	conns map[int64]*openConn
	// The most recently used messages come first.
	recent *list.List // of *opened
	byKey  map[openKey]*list.Element
	size   int
}

// openKey identifies a message by its place on the server. If it is moved, it
// is loaded again.
type openKey struct {
	accountID   int64
	mailbox     string
	uidValidity uint32
	uid         uint32
}

type opened struct {
	key openKey
	msg *mime.Message
}

func newOpener(accounts *accounts.Store) *opener {
	return &opener{accounts: accounts, conns: map[int64]*openConn{}, recent: list.New(), byKey: map[openKey]*list.Element{}}
}

func (o *opener) open(ctx context.Context, l cache.Location) (*mime.Message, error) {
	key := openKey{l.AccountID, l.Mailbox, l.UIDValidity, l.UID}
	if msg := o.lookup(key); msg != nil {
		return msg, nil
	}
	// Go on if the browser gives up: the user probably comes back to it.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), openTimeout)
	defer cancel()
	for try := 1; ; try++ {
		conn := o.account(l.AccountID)
		msg, err := o.fetch(ctx, conn, key, l)
		if !conn.dropped(ctx, err, try) {
			return msg, err
		}
	}
}

func (o *opener) fetch(ctx context.Context, conn *openConn, key openKey, l cache.Location) (msg *mime.Message, err error) {
	err = conn.do(ctx, l, func(c *imapclient.Client) error {
		if msg = o.lookup(key); msg != nil {
			return nil // someone else fetched it while we waited
		}
		raw, err := fetchMessage(c, imap.UID(l.UID))
		if err != nil {
			return err
		}
		msg = mime.Parse(raw)
		o.remember(key, msg, conn)
		return nil
	})
	return msg, err
}

func (o *opener) lookup(key openKey) *mime.Message {
	o.mu.Lock()
	defer o.mu.Unlock()
	e := o.byKey[key]
	if e == nil {
		return nil
	}
	o.recent.MoveToFront(e)
	return e.Value.(*opened).msg
}

func (o *opener) remember(key openKey, msg *mime.Message, from *openConn) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.conns[key.accountID] != from || o.byKey[key] != nil || msg.Size() > openCacheSize {
		return // the account changed meanwhile, or there is nothing to do
	}
	o.byKey[key] = o.recent.PushFront(&opened{key, msg})
	o.size += msg.Size()
	for o.size > openCacheSize {
		o.drop(o.recent.Back())
	}
}

func (o *opener) drop(e *list.Element) {
	entry := o.recent.Remove(e).(*opened)
	delete(o.byKey, entry.key)
	o.size -= entry.msg.Size()
}

func (o *opener) account(id int64) *openConn {
	o.mu.Lock()
	defer o.mu.Unlock()
	c := o.conns[id]
	if c == nil {
		ctx, cancel := context.WithCancel(context.Background())
		c = &openConn{accounts: o.accounts, accountID: id, ctx: ctx, cancel: cancel}
		o.conns[id] = c
	}
	return c
}

// forget drops the connection and the messages of an account.
func (o *opener) forget(accountID int64) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if c := o.conns[accountID]; c != nil {
		c.cancel()
		delete(o.conns, accountID)
	}
	for e := o.recent.Front(); e != nil; {
		next := e.Next()
		if e.Value.(*opened).key.accountID == accountID {
			o.drop(e)
		}
		e = next
	}
}

func (o *opener) close() {
	o.mu.Lock()
	defer o.mu.Unlock()
	for id, c := range o.conns {
		c.cancel()
		delete(o.conns, id)
	}
}

// openConn is a connection that is made when needed and used by one request
// at a time.
type openConn struct {
	accounts  *accounts.Store
	accountID int64
	ctx       context.Context // ends when the account changes
	cancel    context.CancelFunc

	mu       sync.Mutex
	client   *imapclient.Client
	examine  bool // the account is read-only, so its folders are opened like that
	selected string
	validity uint32
	keeps    []imap.Flag // what can be stored in the selected folder
	idle     *time.Timer
}

// toChange is for everything that changes something on the server. It returns
// accounts.ErrReadOnly for a read-only account. The connection comes first: if the
// account changes after that, it does not work any more, see Change.
func (o *opener) toChange(ctx context.Context, id int64) (*openConn, error) {
	c := o.account(id)
	return c, writable(ctx, o.accounts, id)
}

// writable returns accounts.ErrReadOnly if nothing may change on the server of an
// account.
func writable(ctx context.Context, store *accounts.Store, id int64) error {
	// Without a password there is an error, too, but the settings are there.
	account, err := store.ForSync(ctx, id)
	if account.ReadOnly {
		return accounts.ErrReadOnly
	}
	return err
}

// finalError keeps do from trying again, because the server may have done
// what it was asked to before the connection broke.
type finalError struct{ error }

func (e finalError) Unwrap() error { return e.error }

// do runs f with the folder of l open. If a connection from earlier turns out
// to be dead, it tries again with a new one.
func (c *openConn) do(ctx context.Context, l cache.Location, f func(*imapclient.Client) error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.idle != nil {
		c.idle.Stop()
	}
	for {
		if c.ctx.Err() != nil {
			return ErrGone // the account was changed or deleted
		}
		reused := c.client != nil
		err := c.try(ctx, l, f)
		var refused *imap.Error
		if err == nil || errors.Is(err, ErrGone) || errors.As(err, &refused) {
			c.idle = time.AfterFunc(openIdle, c.closeIdle)
			return err
		}
		c.disconnect()
		if final := (finalError{}); !reused || ctx.Err() != nil || errors.As(err, &final) {
			return err
		}
	}
}

func (c *openConn) try(ctx context.Context, l cache.Location, f func(*imapclient.Client) error) error {
	if c.client == nil {
		account, err := c.accounts.ForSync(ctx, c.accountID)
		if err != nil {
			return err
		}
		dialCtx, cancel := context.WithTimeout(ctx, connectTimeout)
		defer cancel()
		stop := context.AfterFunc(c.ctx, cancel)
		defer stop()
		client, err := connect.IMAP(dialCtx, account.IMAP, nil)
		if err != nil {
			return err
		}
		context.AfterFunc(c.ctx, func() { client.Close() })
		c.client, c.examine, c.selected = client, account.ReadOnly, ""
	}
	// go-imap's commands do not take a context.
	client := c.client
	stop := context.AfterFunc(ctx, func() { client.Close() })
	defer stop()

	if l.Mailbox == "" { // f needs no folder
		return f(client)
	}
	if c.selected != l.Mailbox || c.validity != l.UIDValidity {
		c.selected = ""
		sel, err := client.Select(l.Mailbox, &imap.SelectOptions{ReadOnly: c.examine}).Wait()
		if err != nil {
			return err
		}
		c.selected, c.validity, c.keeps = l.Mailbox, sel.UIDValidity, sel.PermanentFlags
	}
	if c.validity != l.UIDValidity {
		return ErrGone // the next sync notices, too
	}
	err := f(client)
	if errors.Is(err, ErrGone) {
		// Servers may hide what arrived since the folder was opened.
		if err := client.Noop().Wait(); err != nil {
			return err
		}
		err = f(client)
	}
	return err
}

// dropped tells whether to do again with a new connection what failed because the account changed
// meanwhile, such as when it got a folder. Only for what does no harm twice. A change drops the
// connection before and after it, so the third one works.
func (c *openConn) dropped(ctx context.Context, err error, try int) bool {
	return err != nil && try < 3 && c.ctx.Err() != nil && ctx.Err() == nil
}

func (c *openConn) disconnect() {
	if c.client != nil {
		c.client.Close()
		c.client = nil
	}
}

func (c *openConn) closeIdle() {
	if c.mu.TryLock() { // otherwise it is in use again
		defer c.mu.Unlock()
		c.disconnect()
	}
}

func fetchMessage(c *imapclient.Client, uid imap.UID) ([]byte, error) {
	cmd := c.Fetch(imap.UIDSetNum(uid), &imap.FetchOptions{UID: true, BodySection: []*imap.FetchItemBodySection{{Peek: true}}})
	var raw []byte
	var readErr error
	for m := cmd.Next(); m != nil; m = cmd.Next() {
		for item := m.Next(); item != nil; item = m.Next() {
			body, ok := item.(imapclient.FetchItemDataBodySection)
			if !ok || body.Literal == nil || readErr != nil {
				continue
			}
			if raw, readErr = io.ReadAll(io.LimitReader(body.Literal, MaxMessageSize+1)); len(raw) > MaxMessageSize {
				readErr = ErrTooLarge
				c.Close() // do not wait for the rest
			}
		}
	}
	if err := cmd.Close(); readErr != nil {
		return nil, readErr
	} else if err != nil {
		return nil, err
	}
	if raw == nil {
		return nil, ErrGone
	}
	return raw, nil
}

// Source loads the original of a message. It is not kept.
func (m *Manager) Source(ctx context.Context, l cache.Location) (raw []byte, err error) {
	if l.Size > MaxMessageSize {
		return nil, ErrTooLarge
	}
	ctx, cancel := context.WithTimeout(ctx, openTimeout)
	defer cancel()
	err = m.opener.account(l.AccountID).do(ctx, l, func(c *imapclient.Client) error {
		raw, err = fetchMessage(c, imap.UID(l.UID))
		return err
	})
	return raw, err
}

// LoadInvitation loads the part of a message that has a calendar object, and
// nothing else. It is not kept.
func (m *Manager) LoadInvitation(ctx context.Context, userID, messageID int64, part []int) (data, method string, err error) {
	l, err := m.cache.Locate(ctx, userID, messageID)
	if err != nil {
		return "", "", err
	}
	// Its own header says how it is written.
	head := &imap.FetchItemBodySection{Specifier: imap.PartSpecifierMIME, Part: part, Peek: true}
	body := &imap.FetchItemBodySection{Part: part, Peek: true}
	if len(part) == 0 { // the whole message
		head = &imap.FetchItemBodySection{Specifier: imap.PartSpecifierHeader, HeaderFields: []string{"Content-Type", "Content-Transfer-Encoding"}, Peek: true}
		body = &imap.FetchItemBodySection{Specifier: imap.PartSpecifierText, Peek: true}
	}
	var raw []byte
	err = m.opener.account(l.AccountID).do(ctx, l, func(c *imapclient.Client) error {
		list, err := c.Fetch(imap.UIDSetNum(imap.UID(l.UID)), &imap.FetchOptions{UID: true, BodySection: []*imap.FetchItemBodySection{head, body}}).Collect()
		if err != nil {
			return err
		}
		for _, f := range list {
			if f.UID == imap.UID(l.UID) {
				raw = slices.Concat(f.FindBodySection(head), f.FindBodySection(body))
				return nil
			}
		}
		return ErrGone
	})
	if err != nil {
		return "", "", err
	}
	data, method, _ = mime.Parse(raw).Invitation()
	return data, method, nil
}
