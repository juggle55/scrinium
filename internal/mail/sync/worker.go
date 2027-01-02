package mailsync

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/contain"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/connect"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/quote"
	"github.com/juggle55/scrinium/internal/retry"
)

const (
	batchSize      = 200 // messages per fetch, also the size of a folder's first sync
	refreshFlags   = 500 // newest messages whose flags are compared without CONDSTORE
	connectTimeout = time.Minute
	attemptTimeout = 20 * time.Minute       // for storing a sent message
	maxNewsAge     = time.Hour              // older mail is not announced any more
	idlePoll       = 5 * time.Minute        // inbox checks in spite of IDLE, whatever the user has chosen
	settle         = 100 * time.Millisecond // collects changes that arrive together
)

var (
	errClosed = errors.New("connection closed")
	// errHungUp is no trouble: the next round begins with a new connection.
	errHungUp = errors.New("the server has hung up while nothing was asked")
)

// worker syncs one account. It uses two connections: "watch" stays in the
// inbox and waits for changes, "rest" takes care of all other folders and of
// loading older messages, and of previews. New mail therefore shows up during a long
// first sync.
type worker struct {
	id      int64
	userID  int64
	server  connect.Server
	cache   *cache.Store
	opts    Options
	log     *slog.Logger
	publish func(userID int64, e events.Event)
	report  func(userID int64, s Status)
	poke    chan struct{}   // look at all folders now
	look    <-chan struct{} // the same for the inbox, which has its own connection
	rounds  func() accounts.Rounds

	statusMu sync.Mutex
	status   Status

	// inboxMu keeps the two connections from working on the inbox at once.
	// Otherwise older flags could overwrite newer ones.
	inboxMu         sync.Mutex
	inboxIncomplete atomic.Bool // older messages are missing

	wanted previewQueue
	// The rest is only for the connection that loads previews, see previews.go.
	previewBackoff retry.Backoff
	previewsFrom   time.Time      // not before, after a failure
	failedPreviews map[int64]bool // by the id of the message, after one failure
}

func (w *worker) run(ctx context.Context) {
	w.setStatus(func(*Status) {})
	backoff := retry.Backoff{Shortest: w.opts.MinBackoff}
	for {
		started := w.lastSuccess()
		err := contain.Panics(func() error { return w.session(ctx) })
		if ctx.Err() != nil {
			return
		}
		if w.lastSuccess() != started {
			backoff.Worked()
		}
		if errors.Is(err, errHungUp) {
			continue
		}

		message := phrase.Interrupted.Say()
		var connErr *connect.Error
		var imapErr *imap.Error
		var panicked *contain.PanicError
		if errors.As(err, &panicked) || errors.Is(err, errInvalidUIDs) {
			message = phrase.StrangeAnswer.Say()
		} else if errors.As(err, &connErr) {
			message = connErr.Message
			if connErr.Kind == connect.Login || connErr.Kind == connect.SignIn {
				if backoff.Refused() || connErr.Kind == connect.SignIn {
					w.log.Warn("sync stopped, the server refuses the login")
					w.setStatus(func(s *Status) { s.State, s.LastError = Stopped, message })
					return
				}
			}
		} else if errors.As(err, &imapErr) && connect.NotConnected(imapErr) {
			message = phrase.MailboxNotOpened.Say()
		} else if errors.As(err, &imapErr) {
			message = phrase.ServerError.Say(quote.Line(imapErr.Text))
		}
		wait := backoff.Next()
		w.log.Warn("sync failed, will retry", "err", err, "wait", wait.Round(time.Second))
		w.setStatus(func(s *Status) { s.State, s.LastError = Retrying, message })
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// session syncs until something fails or ctx ends.
func (w *worker) session(ctx context.Context) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	watch, err := w.connect(ctx)
	if err != nil {
		return err
	}
	defer watch.Close()
	inbox, _, err := w.syncFolders(ctx, watch)
	if err != nil {
		return err
	}
	// The newest inbox messages come before anything else.
	if err := w.syncInbox(ctx, watch, inbox); err != nil {
		return err
	}

	var wg sync.WaitGroup
	defer wg.Wait()
	defer cancel(nil) // runs before Wait
	wg.Go(func() {
		for {
			err := contain.Panics(func() error {
				rest, err := w.connect(ctx)
				if err != nil {
					return err
				}
				defer rest.Close()
				return w.syncRest(ctx, rest)
			})
			if err != nil {
				cancel(err)
				return
			}
		}
	})
	err = w.watchInbox(ctx, watch, inbox)
	if cause := context.Cause(ctx); cause != nil {
		return cause // the other connection failed first
	}
	return err
}

// conn is a connection with what the sync needs to know about it.
type conn struct {
	*imapclient.Client
	condStore bool
	changed   chan struct{} // the server reported something in the open folder
}

// connect logs in. The connection is closed when ctx ends.
func (w *worker) connect(ctx context.Context) (*conn, error) {
	changed := make(chan struct{}, 1)
	signal := func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	}
	dialCtx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	client, err := connect.IMAP(dialCtx, w.server, &imapclient.UnilateralDataHandler{
		Expunge: func(uint32) { signal() },
		Mailbox: func(*imapclient.UnilateralDataMailbox) { signal() },
		Fetch: func(m *imapclient.FetchMessageData) {
			m.Collect() //nolint:errcheck // only its arrival matters
			signal()
		},
	})
	if err != nil {
		return nil, err
	}
	context.AfterFunc(ctx, func() { client.Close() })
	return &conn{Client: client, condStore: client.Caps().Has(imap.CapCondStore), changed: changed}, nil
}

// watchInbox keeps the inbox current, using IDLE if the server has it.
func (w *worker) watchInbox(ctx context.Context, c *conn, inbox cache.SyncBox) error {
	idle := c.Caps().Has(imap.CapIdle)
	for {
		// Flags may change without notice, so check anyway. It also shows whether the connection still
		// works: one that is dead can be silent for hours, and so would new mail be.
		interval := cmp.Or(w.opts.Poll, idlePoll)
		if !idle && w.opts.Poll == 0 {
			interval = w.rounds().Inbox
		}
		if err := waitForChange(ctx, c, w.look, idle, interval); err != nil {
			return err
		}
		before := w.inboxIncomplete.Load()
		if err := w.syncInbox(ctx, c, inbox); err != nil {
			return err
		}
		if !before && w.inboxIncomplete.Load() {
			// Some servers forget a message that arrives while the folder is opened, but have given its
			// UID away already. Then it looks like an old one that nobody has loaded yet, for which the
			// other connection would have a lot of time.
			select {
			case w.poke <- struct{}{}:
			default:
			}
		}
	}
}

func waitForChange(ctx context.Context, c *conn, look <-chan struct{}, idle bool, interval time.Duration) error {
	timer := time.NewTimer(interval)
	defer timer.Stop()
	var cmd *imapclient.IdleCommand
	if idle {
		var err error
		if cmd, err = c.Idle(); err != nil {
			return err
		}
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-c.Closed():
		if idle {
			return errClosed
		}
		// Nothing keeps this connection busy, so servers may hang up, many after half an hour. If it is
		// the network, the next round notices.
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		case <-look:
		}
		return errHungUp
	case <-timer.C:
	case <-look:
	case <-c.changed:
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(settle):
		}
	}
	if cmd == nil {
		return nil
	}
	if err := cmd.Close(); err != nil {
		return err
	}
	return cmd.Wait()
}

func (w *worker) syncInbox(ctx context.Context, c *conn, inbox cache.SyncBox) error {
	w.inboxMu.Lock()
	defer w.inboxMu.Unlock()
	select { // whatever was reported so far is covered by this sync
	case <-c.changed:
	default:
	}
	missing, err := w.syncBox(ctx, c, inbox)
	if err != nil {
		return err
	}
	w.inboxIncomplete.Store(len(missing) > 0)
	w.setStatus(func(s *Status) {
		s.LastSuccess, s.LastError = now(), nil
		if s.State == Retrying { // connected again, the other folders follow
			s.State = Syncing
		}
	})
	return nil
}

// syncRest polls the other folders, and loads older messages and previews in between.
// It returns nil when it is time to go on with a new connection.
func (w *worker) syncRest(ctx context.Context, c *conn) (err error) {
	loading := false // what the inbox lacks. inboxIncomplete says whether there is more since then.
	defer func() {
		if loading {
			w.inboxIncomplete.Store(true) // the next connection goes on with it
		}
		if errors.Is(err, errPreviews) {
			err = nil // that is no reason to begin again with everything
		}
	}()
	for {
		nextPoll := time.Now().Add(w.betweenRounds())
		due := func() bool { return !time.Now().Before(nextPoll) }
		inbox, boxes, err := w.syncFolders(ctx, c)
		if err != nil {
			return err
		}
		var incomplete []cache.SyncBox
		for _, box := range boxes {
			if box.Bookmark == (cache.Bookmark{}) {
				// The first sync of many folders takes long, and the user looks at the
				// inbox meanwhile.
				if err := w.loadPreviews(ctx, c, []cache.SyncBox{inbox}, due); err != nil {
					return err
				}
			}
			missing, err := w.syncOther(ctx, c, box)
			if err != nil {
				return err
			}
			if missing {
				incomplete = append(incomplete, box)
			}
		}
		if loading = w.inboxIncomplete.Swap(false) || loading; loading {
			incomplete = slices.Insert(incomplete, 0, inbox)
		}
		done := true
		for _, box := range incomplete {
			var mu sync.Locker = noLock{}
			if box.ID == inbox.ID {
				mu = &w.inboxMu
			}
			for done = false; !done; {
				if err := w.loadPreviews(ctx, c, []cache.SyncBox{inbox}, due); err != nil {
					return err
				}
				if done, err = w.backfill(ctx, c, box, mu, nextPoll); err != nil {
					return err
				}
				if due() {
					break
				}
			}
			if !done {
				break // time to look for changes again
			}
		}
		if !done {
			continue
		}
		loading = false
		w.setStatus(func(s *Status) { s.State, s.LastSuccess, s.LastError = Idle, now(), nil })
		if again, err := w.wait(ctx, c, append([]cache.SyncBox{inbox}, boxes...), nextPoll); !again {
			return err
		}
	}
}

func (w *worker) betweenRounds() time.Duration {
	if w.opts.Poll != 0 {
		return w.opts.Poll
	}
	return w.rounds().Folders
}

// wait loads previews and waits until it is time to look at the folders again. If not
// again, the connection cannot be used any more.
func (w *worker) wait(ctx context.Context, c *conn, boxes []cache.SyncBox, nextPoll time.Time) (again bool, err error) {
	timer := time.NewTimer(time.Until(nextPoll))
	defer timer.Stop()
	interrupted := func() bool { return len(w.poke) > 0 || !time.Now().Before(nextPoll) }
	for {
		if err := w.loadPreviews(ctx, c, boxes, interrupted); err != nil {
			return false, err
		}
		var resume <-chan time.Time
		if wait := time.Until(w.previewsFrom); wait > 0 {
			resume = time.After(wait)
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-c.Closed():
			// Some servers hang up after a short silence, which is no error.
			// If the network is down, the inbox connection notices.
			select {
			case <-ctx.Done():
				return false, ctx.Err()
			case <-w.poke:
			case <-w.wanted.wake:
			case <-resume:
			case <-timer.C:
			}
			return false, nil
		case <-w.poke:
			return true, nil
		case <-timer.C:
			return true, nil
		case <-w.wanted.wake:
		case <-resume:
		}
	}
}

// syncOther syncs one folder that is not the inbox, unless a cheap STATUS
// shows that nothing changed.
func (w *worker) syncOther(ctx context.Context, c *conn, box cache.SyncBox) (missing bool, err error) {
	// Without CONDSTORE, STATUS says nothing about changed flags. For the folder
	// that is still open it may leave out what was deleted since (Dovecot does).
	open := c.Mailbox()
	if c.condStore && box.HighestModSeq != 0 && (open == nil || open.Name != box.Name) {
		st, err := c.Status(box.Name, &imap.StatusOptions{
			NumMessages: true, UIDNext: true, UIDValidity: true, HighestModSeq: true,
		}).Wait()
		if skip, err := skippable(err); skip || err != nil {
			return false, err
		}
		n, err := w.cache.Count(ctx, box.ID)
		if err != nil {
			return false, err
		}
		if st.NumMessages != nil && int(*st.NumMessages) == n && st.HighestModSeq == box.HighestModSeq &&
			st.UIDValidity == box.UIDValidity && uint32(st.UIDNext) == box.UIDNext {
			return false, nil
		}
	}
	uids, err := w.syncBox(ctx, c, box)
	if skip, err := skippable(err); skip || err != nil {
		return false, err
	}
	return len(uids) > 0, nil
}

// skippable reports whether an error only concerns one folder: it was removed
// a moment ago, or may not be opened. Such a folder is skipped.
func skippable(err error) (skip bool, rest error) {
	var imapErr *imap.Error
	if errors.As(err, &imapErr) && imapErr.Type == imap.StatusResponseTypeNo {
		return true, nil
	}
	return false, err
}

// syncBox brings one folder up to date, except for older messages that were
// never loaded: their UIDs are returned.
func (w *worker) syncBox(ctx context.Context, c *conn, box cache.SyncBox) (missing []imap.UID, err error) {
	sel, err := c.Select(box.Name, &imap.SelectOptions{ReadOnly: true, CondStore: c.condStore}).Wait()
	if err != nil {
		return nil, err
	}
	mark, err := w.cache.Bookmark(ctx, box.ID)
	if err != nil {
		return nil, err
	}
	changed := false
	anew, same, err := w.beginsAnew(ctx, c, box, mark, sel)
	if err != nil {
		return nil, err
	}
	if anew {
		if same {
			// Messages may have arrived before they were searched for. What is loaded next must not be older than
			// that, or else the folder looks complete without them, and what was read of them is forgotten.
			asked := sel.UIDValidity
			if sel, err = c.Select(box.Name, &imap.SelectOptions{ReadOnly: true, CondStore: c.condStore}).Wait(); err != nil {
				return nil, err
			}
			if sel.UIDValidity != asked {
				return nil, fmt.Errorf("%q was replaced while it was looked at", box.Name)
			}
		}
		// Before anything of it is loaded, so that nobody sees it who may not.
		if err := w.cache.BeginAgain(ctx, box.ID, sel.UIDValidity, same); err != nil {
			return nil, err
		}
		mark, changed = cache.Bookmark{UIDValidity: sel.UIDValidity}, true
	}
	if mark.UIDValidity == 0 {
		if err := w.cache.StartValidity(ctx, box.ID, sel.UIDValidity); err != nil {
			return nil, err
		}
	}

	// 1. New messages, or the newest ones if this is the first time.
	next := uint32(sel.UIDNext)
	first := mark.UIDNext == 0
	var set imap.NumSet
	if first && sel.NumMessages > 0 {
		set = imap.SeqSet{{Start: max(sel.NumMessages, batchSize) - batchSize + 1, Stop: sel.NumMessages}}
	} else if !first && (next == 0 || next > mark.UIDNext) {
		set = imap.UIDSet{{Start: imap.UID(mark.UIDNext), Stop: 0}}
	}
	if set != nil {
		saved, after, err := w.loadNew(ctx, c, box, set, !first)
		if err != nil {
			return nil, err
		}
		changed = changed || saved
		if sel.UIDNext == 0 { // rare: the server does not tell
			next = max(mark.UIDNext, after)
		}
	}

	// 2. Changed flags.
	if !first && sel.NumMessages > 0 && !(sel.HighestModSeq != 0 && sel.HighestModSeq == mark.HighestModSeq) {
		updates, err := c.fetchFlags(sel, mark)
		if err != nil {
			return nil, err
		}
		updated, err := w.cache.UpdateFlags(ctx, box.ID, updates)
		if err != nil {
			return nil, err
		}
		changed = changed || updated
	}

	// 3. The new messages are here now. If the counts still differ, some were
	// deleted, or older ones are missing. go-imap has no QRESYNC, which would
	// name the deleted ones, so compare all UIDs. This works everywhere.
	count, err := w.cache.Count(ctx, box.ID)
	if err != nil {
		return nil, err
	}
	if count != int(sel.NumMessages) {
		var gone []uint32
		if missing, gone, err = w.compareUIDs(ctx, c, box.ID); err != nil {
			return nil, err
		}
		if len(gone) > 0 {
			if err := w.cache.Delete(ctx, box.ID, gone); err != nil {
				return nil, err
			}
			changed = true
		}
		// Some may have arrived since the folder was opened. They are new, not
		// older ones that nobody has loaded yet.
		var late []imap.UID
		late, missing = splitUIDs(missing, next)
		for batch := range slices.Chunk(late, batchSize) {
			saved, after, err := w.loadNew(ctx, c, box, imap.UIDSetNum(batch...), !first)
			if err != nil {
				return nil, err
			}
			changed, next = changed || saved, max(next, after)
		}
	}

	err = w.cache.SetBookmark(ctx, box.ID, cache.Bookmark{
		UIDValidity: sel.UIDValidity, UIDNext: next, HighestModSeq: sel.HighestModSeq,
	})
	if err == nil && len(missing) == 0 {
		err = w.cache.Loaded(ctx, box.ID)
	}
	if changed {
		w.mailboxChanged(box.ID)
	}
	return missing, err
}

// splitUIDs separates new messages from older ones. next is where the new ones
// begin. Both stay in order.
func splitUIDs(uids []imap.UID, next uint32) (late, older []imap.UID) {
	for _, uid := range uids {
		if next != 0 && uint32(uid) >= next {
			late = append(late, uid)
		} else {
			older = append(older, uid)
		}
	}
	return late, older
}

// loadNew stores messages. Unless this is the first sync, it announces those in the
// inbox and asks for previews. after is the UID behind the last one, or 0.
func (w *worker) loadNew(ctx context.Context, c *conn, box cache.SyncBox, set imap.NumSet, announce bool) (changed bool, after uint32, err error) {
	envelopes, err := c.fetchEnvelopes(set)
	if err != nil {
		return false, 0, err
	}
	var arrived []cache.Envelope
	if announce && box.Role == cache.Inbox {
		if arrived, err = w.newMail(ctx, c, box, envelopes); err != nil {
			return false, 0, err
		}
	}
	if changed, err = w.cache.Save(ctx, box.ID, envelopes); err != nil {
		return false, 0, err
	}
	for _, e := range envelopes {
		after = max(after, e.UID+1)
	}
	if err := w.announce(ctx, box, arrived); err != nil {
		return false, 0, err
	}
	if announce { // otherwise there are too many, and loadPreviews takes the newest
		err = w.wantPreviews(ctx, box.ID, envelopes)
	}
	return changed, after, err
}

// newMail returns what the user may want to be notified of. After a long pause,
// that is not everything.
func (w *worker) newMail(ctx context.Context, c *conn, box cache.SyncBox, envelopes []cache.Envelope) ([]cache.Envelope, error) {
	if w.opts.Arrived == nil {
		return nil, nil
	}
	recent := slices.DeleteFunc(slices.Clone(envelopes), func(e cache.Envelope) bool {
		return e.Flags.Seen() || time.Since(e.ReceivedAt) > maxNewsAge
	})
	return w.cache.Unknown(ctx, w.id, box.ID, recent, c.Caps().Has("X-GM-EXT-1"))
}

func (w *worker) announce(ctx context.Context, box cache.SyncBox, arrived []cache.Envelope) error {
	ids, err := w.cache.IDs(ctx, box.ID, arrived)
	if err != nil {
		return err
	}
	var list []Arrival
	for _, e := range arrived {
		if id := ids[e.UID]; id != 0 { // otherwise it was moved on already
			list = append(list, Arrival{id, e.Invitation})
		}
	}
	if len(list) > 0 {
		w.opts.Arrived(w.userID, w.id, list)
	}
	return nil
}

// compareUIDs returns the messages of the open folder that are not cached,
// newest first, and the cached ones that are gone.
func (w *worker) compareUIDs(ctx context.Context, c *conn, mailboxID int64) (missing []imap.UID, gone []uint32, err error) {
	// The cached ones first: the user can move a message here at any time, and then it is on the server before it is cached. The
	// other way round, it would look as if it was gone.
	cached, err := w.cache.UIDs(ctx, mailboxID)
	if err != nil {
		return nil, nil, err
	}
	// And a folder that is open may show an older state until it is asked for news (Dovecot does).
	if err := c.Noop().Wait(); err != nil {
		return nil, nil, err
	}
	found, err := searchUIDs(c.Client, &imap.SearchCriteria{})
	if err != nil {
		return nil, nil, err
	}
	for _, uid := range found {
		if _, ok := cached[uint32(uid)]; ok {
			delete(cached, uint32(uid))
		} else {
			missing = append(missing, uid)
		}
	}
	for uid := range cached {
		gone = append(gone, uid)
	}
	slices.Sort(missing)
	slices.Reverse(missing)
	return missing, gone, nil
}

// backfill loads the missing messages of a folder, newest first. It returns
// false if it stopped at the deadline, or because someone waits for previews.
func (w *worker) backfill(ctx context.Context, c *conn, box cache.SyncBox, mu sync.Locker, deadline time.Time) (done bool, err error) {
	sel, err := c.Select(box.Name, &imap.SelectOptions{ReadOnly: true, CondStore: c.condStore}).Wait()
	if skip, err := skippable(err); skip || err != nil {
		return true, err
	}
	mark, err := w.cache.Bookmark(ctx, box.ID)
	if err != nil {
		return false, err
	}
	if mark.UIDValidity != sel.UIDValidity || sel.UIDNext != 0 && uint32(sel.UIDNext) < mark.UIDNext {
		return true, nil // the next sync finds out whether it still is the same folder
	}
	missing, _, err := w.compareUIDs(ctx, c, box.ID)
	if err != nil {
		return false, err
	}
	// What has arrived since the last sync is left to the next one, which also
	// announces it.
	_, missing = splitUIDs(missing, mark.UIDNext)
	first := true // it goes on by one batch at least, however long the rest of the sync takes
	for batch := range slices.Chunk(missing, batchSize) {
		if !first && time.Now().After(deadline) || w.previewsWanted() {
			return false, nil
		}
		first = false
		if err := w.loadBatch(ctx, c, box.ID, batch, mu); err != nil {
			return false, err
		}
	}
	return true, w.cache.Loaded(ctx, box.ID)
}

func (w *worker) loadBatch(ctx context.Context, c *conn, mailboxID int64, uids []imap.UID, mu sync.Locker) error {
	mu.Lock()
	defer mu.Unlock()
	// Servers may show a connection an older state of the folder until it asks
	// for news. Without this, flags could be older than what is cached.
	if err := c.Noop().Wait(); err != nil {
		return err
	}
	envelopes, err := c.fetchEnvelopes(imap.UIDSetNum(uids...))
	if err != nil {
		return err
	}
	changed, err := w.cache.Save(ctx, mailboxID, envelopes)
	if changed {
		w.mailboxChanged(mailboxID)
	}
	return err
}

// syncFolders updates the folder list and returns the inbox and the others.
func (w *worker) syncFolders(ctx context.Context, c *conn) (inbox cache.SyncBox, others []cache.SyncBox, err error) {
	folders, err := c.listFolders()
	if err != nil {
		return inbox, nil, err
	}
	renamed, err := recognizeFolders(ctx, w.cache, w.id, c, folders)
	if err != nil {
		return inbox, nil, err
	}
	boxes, changed, err := w.cache.SyncFolders(ctx, w.id, folders)
	if err != nil {
		return inbox, nil, err
	}
	for _, id := range append(renamed, changed...) {
		w.mailboxChanged(id)
	}
	for _, b := range boxes {
		if b.Role == cache.Inbox {
			inbox = b
		} else {
			others = append(others, b)
		}
	}
	return inbox, others, nil
}

func (w *worker) mailboxChanged(id int64) {
	w.publish(w.userID, events.Event{Type: events.TypeMailboxChanged, Data: events.MailboxChanged{AccountID: w.id, MailboxID: id}})
}

func (w *worker) setStatus(edit func(*Status)) {
	w.statusMu.Lock()
	defer w.statusMu.Unlock()
	edit(&w.status)
	w.report(w.userID, w.status)
}

func (w *worker) lastSuccess() string {
	w.statusMu.Lock()
	defer w.statusMu.Unlock()
	return w.status.LastSuccess
}

func now() string { return time.Now().UTC().Format(time.RFC3339Nano) }

type noLock struct{}

func (noLock) Lock()   {}
func (noLock) Unlock() {}
