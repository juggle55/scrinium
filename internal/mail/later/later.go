// Package later puts messages away until a time, and reminds of messages that nobody has answered.
//
// What is put away is in a folder on the mail server, where every program can find it. Here is only
// when it comes back. Before anything is believed to be gone or done, the server is asked.
package later

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/juggle55/scrinium/internal/contain"
	"github.com/juggle55/scrinium/internal/db"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/invalid"
	"github.com/juggle55/scrinium/internal/mail/cache"
	"github.com/juggle55/scrinium/internal/mail/later/queries"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/retry"
)

const (
	maxTime = 366 * 24 * time.Hour
	// tolerance is how far the clock of a mail server may be behind ours.
	tolerance = time.Minute
	// longestSleep: while a computer sleeps, timers stand still.
	longestSleep = time.Minute
	// atOnce is how many messages one command moves.
	atOnce = 100
	// maxDue is how many are looked at before the state is stored and the rest follows.
	maxDue = 1000
	// maxListed is how many the list has.
	maxListed = 1000
	// folderGone is how long to wait for a folder that nobody finds any more.
	folderGone = 24 * time.Hour
	// keepBack is how long a cache can be told where in the list a message belongs.
	keepBack = 30 * 24 * time.Hour
)

var (
	// ErrNotSent means that only messages of the user can wait for an answer.
	ErrNotSent = errors.New("the user has not sent this message")
	// ErrAnswered means that there is an answer already.
	ErrAnswered = errors.New("someone has answered the message")
	// ErrDraft means that a draft cannot be put away.
	ErrDraft = errors.New("a draft cannot be put away")

	// errNotYet means that the cache has to load something first.
	errNotYet = errors.New("the sync is not that far yet")
)

// Mail does what has to be done on the mail servers, see mailsync.Manager.
type Mail interface {
	Act(ctx context.Context, r mailsync.Request) ([]mailsync.Result, error)
	Has(ctx context.Context, accountID int64, role cache.Role, messageID string) (bool, error)
	HasIn(ctx context.Context, folder cache.Target, messageID string) (bool, error)
	Poke(accountID int64)
}

// Notifier tells the user about messages. It must not block.
type Notifier interface {
	Returned(userID, accountID int64, messages []int64)
	Unanswered(userID, accountID int64, messages []int64)
}

// Options tune the timing. Zero values mean the defaults.
type Options struct {
	MinBackoff time.Duration // before the first retry, doubles up to MaxBackoff
	MaxBackoff time.Duration
	Settle     time.Duration // collects changes that come together
}

// Service brings messages back when they are due.
type Service struct {
	db     *sql.DB
	q      *queries.Queries
	cache  *cache.Store
	mail   Mail
	tell   Notifier
	hub    *events.Hub
	opts   Options
	now    func() time.Time
	wake   chan struct{}
	stop   context.CancelFunc
	worker sync.WaitGroup

	mu     sync.Mutex // never held while something is published
	look   map[int64]bool
	paused map[int64]pause
}

type pause struct {
	until    time.Time
	failures int
}

func NewService(database *sql.DB, store *cache.Store, mail Mail, tell Notifier, hub *events.Hub, opts Options) *Service {
	opts.MinBackoff, opts.MaxBackoff = cmp.Or(opts.MinBackoff, time.Minute), cmp.Or(opts.MaxBackoff, time.Hour)
	opts.Settle = cmp.Or(opts.Settle, 200*time.Millisecond)
	return &Service{db: database, q: queries.New(database), cache: store, mail: mail, tell: tell, hub: hub, opts: opts, now: time.Now,
		wake: make(chan struct{}, 1), look: map[int64]bool{}, paused: map[int64]pause{}}
}

// Start begins to bring messages back, also those that were due while Scrinium was not running.
func (s *Service) Start() error {
	ctx, stop := context.WithCancel(context.Background())
	s.stop = stop
	list, err := s.q.Accounts(ctx)
	if err != nil {
		return err
	}
	for _, a := range list {
		s.look[a.ID] = true
	}
	s.hub.Listen(func(_ int64, e events.Event) {
		if changed, ok := e.Data.(events.MailboxChanged); ok && e.Type == events.TypeMailboxChanged && !e.PassedOn {
			s.lookAt(changed.AccountID) // someone may have answered
		}
	})
	s.worker.Go(func() { s.run(ctx) })
	return nil
}

// Close stops it and waits for what is going on.
func (s *Service) Close() {
	if s.stop != nil {
		s.stop()
		s.worker.Wait()
	}
}

func (s *Service) lookAt(accountID int64) {
	s.mu.Lock()
	s.look[accountID] = true
	s.mu.Unlock()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (s *Service) run(ctx context.Context) {
	for ctx.Err() == nil {
		wait, err := s.round(ctx)
		if err != nil && ctx.Err() == nil {
			slog.Error("cannot look for messages that were put away", "err", err)
			wait = longestSleep
		}
		select {
		case <-ctx.Done():
		case <-s.wake:
			select {
			case <-ctx.Done():
			case <-time.After(s.opts.Settle):
			}
		case <-time.After(wait):
		}
	}
}

// round looks after all accounts at the same time, and returns how long there is nothing more to do.
func (s *Service) round(ctx context.Context) (wait time.Duration, err error) {
	if err := s.q.ForgetOld(ctx, db.Timestamp(s.now().Add(-keepBack))); err != nil {
		return 0, err
	}
	list, err := s.q.Accounts(ctx)
	if err != nil {
		return 0, err
	}
	s.mu.Lock()
	changed := s.look
	s.look = map[int64]bool{}
	s.mu.Unlock()

	wait = longestSleep
	var jobs sync.WaitGroup
	var next sync.Mutex
	for _, a := range list {
		due, err := s.q.NextDue(ctx, a.ID)
		if err != nil {
			return 0, err
		}
		left := s.until(due)
		if left > 0 && !changed[a.ID] {
			wait = min(wait, left)
			continue
		}
		// A server that does not answer is left alone, but what needs no server goes on.
		paused := s.pausedFor(a.ID)
		if paused > 0 && !changed[a.ID] {
			wait = min(wait, paused)
			continue
		}
		jobs.Go(func() {
			err := contain.Panics(func() error { return s.lookAfter(ctx, a.ID, a.UserID) })
			after := paused
			if err != nil {
				if ctx.Err() == nil {
					slog.Error("cannot look for answers", "account", a.ID, "err", err)
				}
				after = longestSleep
			} else if paused <= 0 {
				err := contain.Panics(func() error {
					return join(s.bringBack(ctx, a.ID, a.UserID), s.announce(ctx, a.ID, a.UserID), s.remind(ctx, a.ID, a.UserID))
				})
				after = s.finish(ctx, a.ID, err)
			}
			next.Lock()
			wait = min(wait, after)
			next.Unlock()
		})
	}
	jobs.Wait()
	return wait, nil
}

func (s *Service) until(due string) time.Duration {
	at, err := time.Parse(time.RFC3339, due)
	if err != nil { // nothing is due
		return longestSleep
	}
	return at.Sub(s.now())
}

func (s *Service) pausedFor(accountID int64) time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.paused[accountID].until.Sub(s.now())
}

// finish returns when to look at an account again.
func (s *Service) finish(ctx context.Context, accountID int64, err error) time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case err == nil || ctx.Err() != nil:
		delete(s.paused, accountID)
		return 0 // there may be more, and otherwise the next round says when
	case errors.Is(err, errNotYet):
		s.paused[accountID] = pause{until: s.now().Add(s.opts.MinBackoff)}
		return s.opts.MinBackoff
	}
	p := s.paused[accountID]
	wait := retry.Delay(s.opts.MinBackoff, s.opts.MaxBackoff, p.failures)
	s.paused[accountID] = pause{s.now().Add(wait), p.failures + 1}
	slog.Warn("cannot bring messages back, will retry", "account", accountID, "err", err, "wait", wait)
	return wait
}

// join puts errors together. Waiting for the sync is none if there is a real one.
func join(list ...error) error {
	real := slices.DeleteFunc(slices.Clone(list), func(err error) bool { return err == nil || errors.Is(err, errNotYet) })
	if len(real) == 0 && slices.ContainsFunc(list, func(err error) bool { return err != nil }) {
		return errNotYet
	}
	return errors.Join(real...)
}

// lookAfter does what needs no mail server: it looks for answers, and tells the cache where
// messages belong that it had to load again.
func (s *Service) lookAfter(ctx context.Context, accountID, userID int64) error {
	changed, err := s.findFolder(ctx, accountID)
	if err != nil {
		return err
	}
	if changed {
		s.folderChanged(accountID, userID)
	}
	if err := s.markReturned(ctx, accountID, userID); err != nil {
		return err
	}
	answered, err := s.q.BringBackAnswered(ctx, queries.BringBackAnsweredParams{Now: db.Timestamp(s.now()), AccountID: accountID})
	if err != nil {
		return err
	}
	ended, err := s.endAnswered(ctx, accountID)
	if err != nil {
		return err
	}
	if ended || answered > 0 {
		s.changed(userID)
	}
	return nil
}

// markReturned tells the cache where messages belong that it had to load again.
func (s *Service) markReturned(ctx context.Context, accountID, userID int64) error {
	n, err := s.q.MarkReturned(ctx, accountID)
	if n > 0 {
		s.folderChanged(accountID, userID)
	}
	return err
}

func (s *Service) folderChanged(accountID, userID int64) {
	s.hub.Publish(userID, events.Event{Type: events.TypeMailboxChanged, Data: events.MailboxChanged{AccountID: accountID}})
}

func (s *Service) changed(userID int64) {
	s.hub.Publish(userID, events.Event{Type: events.TypeLaterChanged, Data: struct{}{}})
}

// findFolder finds the folder again after another program has renamed it.
func (s *Service) findFolder(ctx context.Context, accountID int64) (found bool, err error) {
	if has, err := s.q.HasFolder(ctx, accountID); has || err != nil {
		return false, err
	}
	folder, err := s.q.RenamedFolder(ctx, accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := s.cache.SetLater(ctx, accountID, folder.Name); err != nil {
		return false, err
	}
	return true, s.q.SetRole(ctx, folder.ID)
}

func (s *Service) bringBack(ctx context.Context, accountID, userID int64) error {
	due, err := s.q.Due(ctx, queries.DueParams{AccountID: accountID, Now: db.Timestamp(s.now()), Max: maxDue})
	if err != nil || len(due) == 0 {
		return err
	}
	defer s.changed(userID)
	byHome := map[int64][]queries.DueRow{}
	var problems []error
	for _, r := range due {
		if r.Cached == 0 {
			problems = append(problems, s.missing(ctx, accountID, userID, r))
		} else {
			byHome[r.HomeID] = append(byHome[r.HomeID], r)
		}
	}
	unread := newest(due)
	for home, rows := range byHome {
		for part := range slices.Chunk(rows, atOnce) {
			problems = append(problems, s.move(ctx, accountID, userID, home, part, unread))
		}
	}
	return join(problems...)
}

// newest returns the newest message of each conversation: what the user finds unread.
func newest(rows []queries.DueRow) (ids []int64) {
	last := map[int64]queries.DueRow{}
	for _, r := range rows {
		if old, ok := last[r.Conversation]; r.Cached != 0 && (!ok || r.ReceivedAt > old.ReceivedAt || r.ReceivedAt == old.ReceivedAt && r.Cached > old.Cached) {
			last[r.Conversation] = r
		}
	}
	for _, r := range last {
		ids = append(ids, r.Cached)
	}
	return ids
}

func (s *Service) move(ctx context.Context, accountID, userID, home int64, rows []queries.DueRow, unread []int64) error {
	at := s.now()
	ids := make([]int64, len(rows))
	for i, r := range rows {
		ids[i] = r.Cached
		// Written down first: if the answer of the server does not arrive, it has to be asked.
		if err := s.q.SetReturning(ctx, r.ID); err != nil {
			return err
		}
	}
	results, err := s.mail.Act(ctx, mailsync.Request{UserID: userID, IDs: ids, Action: mailsync.Return, MailboxID: home, Unread: unread, ReturnedAt: at})
	if err != nil {
		return err
	}
	store := context.WithoutCancel(ctx) // it has happened
	var problems []error
	for i, r := range results {
		switch {
		case r.Err == nil:
			problems = append(problems, s.q.SetBack(store, queries.SetBackParams{At: db.Timestamp(at), ID: rows[i].ID}))
		case errors.Is(r.Err, mailsync.ErrGone):
			// Another program has moved or deleted it, or the last attempt has worked.
			problems = append(problems, s.missing(ctx, accountID, userID, rows[i]))
		default:
			problems = append(problems, r.Err)
		}
	}
	return join(problems...)
}

// missing decides about a message that is not in the folder, as far as the cache knows. r is the
// row from before this attempt.
func (s *Service) missing(ctx context.Context, accountID, userID int64, r queries.DueRow) error {
	has, err := s.q.HasFolder(ctx, accountID)
	if err != nil {
		return err
	}
	if !has && s.until(r.DueAt) > -folderGone {
		return errNotYet // it may have another name now, which the sync does not know yet
	}
	there, err := s.mail.Has(ctx, accountID, cache.Later, r.MessageID)
	if err != nil {
		return err
	}
	if there {
		s.mail.Poke(accountID)
		return errNotYet
	}
	if r.State == "returning" {
		home, err := s.cache.Target(ctx, userID, r.HomeID)
		if errors.Is(err, cache.ErrNoFolder) {
			home, err = s.cache.RoleTarget(ctx, accountID, cache.Inbox)
		}
		if err != nil {
			return err
		}
		if there, err = s.mail.HasIn(ctx, home, r.MessageID); err != nil {
			return err
		}
		if there { // the last attempt has worked, but nobody has said so
			s.mail.Poke(accountID)
			return s.q.SetBack(ctx, queries.SetBackParams{At: db.Timestamp(s.now()), ID: r.ID})
		}
	}
	return s.q.ForgetRow(ctx, r.ID)
}

// announce tells the user what is back.
func (s *Service) announce(ctx context.Context, accountID, userID int64) error {
	// The sync may have found it since lookAfter.
	if err := s.markReturned(ctx, accountID, userID); err != nil {
		return err
	}
	rows, err := s.q.Returned(ctx, accountID)
	if err != nil || len(rows) == 0 {
		return err
	}
	var ids []int64
	seen := map[int64]bool{}
	for _, r := range rows {
		// Written down first: rather no notification than two.
		if err := s.q.SetTold(ctx, r.ID); err != nil {
			return err
		}
		if !seen[r.Conversation] {
			seen[r.Conversation] = true
			ids = append(ids, r.Cached)
		}
	}
	s.tell.Returned(userID, accountID, ids)
	return nil
}

// endAnswered ends the waiting for answers that are there.
func (s *Service) endAnswered(ctx context.Context, accountID int64) (ended bool, err error) {
	rows, err := s.q.Awaited(ctx, accountID)
	if err != nil {
		return false, err
	}
	for _, r := range rows {
		answered, err := s.q.IsAnswered(ctx, queries.IsAnsweredParams{MessageID: r.MessageID, AccountID: accountID})
		if err != nil {
			return ended, err
		}
		if answered {
			if _, err := s.q.EndAwaited(ctx, queries.EndAwaitedParams{AccountID: accountID, MessageID: r.MessageID}); err != nil {
				return ended, err
			}
			ended = true
		}
	}
	return ended, nil
}

// remind tells the user what nobody has answered.
func (s *Service) remind(ctx context.Context, accountID, userID int64) error {
	rows, err := s.q.Awaited(ctx, accountID)
	if err != nil {
		return err
	}
	var ids []int64
	var problems []error
	changed := false
	for _, r := range rows {
		if r.Reminded || s.until(r.DueAt) > 0 {
			continue
		}
		sent, err := s.q.SentCopy(ctx, queries.SentCopyParams{AccountID: accountID, MessageID: r.MessageID})
		if errors.Is(err, sql.ErrNoRows) {
			there, err := s.mail.Has(ctx, accountID, cache.Sent, r.MessageID)
			if err == nil && there {
				s.mail.Poke(accountID)
				err = errNotYet
			}
			if err != nil {
				problems = append(problems, err)
				continue
			}
			sent.ThrownAway = true
		} else if err != nil {
			return err
		}
		if sent.ThrownAway {
			_, err = s.q.EndAwaited(ctx, queries.EndAwaitedParams{AccountID: accountID, MessageID: r.MessageID})
		} else if err = s.q.SetReminded(ctx, r.ID); err == nil {
			ids = append(ids, sent.ID)
		}
		if err != nil {
			return err
		}
		changed = true
	}
	if changed {
		s.changed(userID)
	}
	if len(ids) > 0 {
		s.tell.Unanswered(userID, accountID, ids)
	}
	return join(problems...)
}

// --- for the user ------------------------------------------------------------------

func checkTime(at time.Time) error {
	// A clock may be a little behind, and dialogs take time.
	if left := time.Until(at); left < -5*time.Minute || left > maxTime {
		return invalid.New(phrase.BadSendTime.Say())
	}
	return nil
}

// PutAway moves messages of a user to the folder for later until a time, or changes the time of those
// that are there. There is a result for every id.
func (s *Service) PutAway(ctx context.Context, userID int64, ids []int64, at time.Time) ([]mailsync.Result, error) {
	if err := checkTime(at); err != nil {
		return nil, err
	}
	list, err := s.cache.LocateAll(ctx, userID, ids)
	if err != nil {
		return nil, err
	}
	if slices.ContainsFunc(list, func(l cache.Location) bool { return l.Role == cache.Drafts }) {
		return nil, ErrDraft
	}
	since, until := db.Timestamp(s.now().Add(-tolerance)), db.Timestamp(at)
	fresh := map[int64]int64{} // rows by the id of the message
	accounts := map[int64]bool{}
	// Before anything moves. If the connection breaks, the time is there.
	if err := db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		for _, l := range list {
			accounts[l.AccountID] = true
			home := sql.NullInt64{Int64: l.MailboxID, Valid: true}
			if l.Role == cache.Later {
				n, err := q.Postpone(ctx, queries.PostponeParams{DueAt: until, CachedID: l.ID, Since: since, AccountID: l.AccountID, MessageID: l.MessageID})
				if n > 0 || err != nil {
					if err != nil {
						return err
					}
					continue
				}
				home = sql.NullInt64{} // nobody knows
			}
			if err := q.Forget(ctx, queries.ForgetParams{AccountID: l.AccountID, CachedID: l.ID, MessageID: l.MessageID}); err != nil {
				return err
			}
			id, err := q.PutAway(ctx, queries.PutAwayParams{AccountID: l.AccountID, CachedID: l.ID, MessageID: l.MessageID, HomeID: home, Since: since, DueAt: until})
			if err != nil {
				return err
			}
			fresh[l.ID] = id
		}
		return nil
	}); err != nil {
		return nil, err
	}

	results, err := s.mail.Act(ctx, mailsync.Request{UserID: userID, IDs: ids, Action: mailsync.PutAway})
	store := context.WithoutCancel(ctx)
	for _, r := range results {
		if r.Err != nil && !mailsync.Unclear(r.Err) && fresh[r.ID] != 0 {
			if err := s.q.ForgetRow(store, fresh[r.ID]); err != nil {
				return nil, err
			}
		}
	}
	if err != nil {
		return nil, err
	}
	for id := range accounts {
		if err := s.q.SetValidity(store, id); err != nil {
			return nil, err
		}
		s.lookAt(id)
	}
	s.changed(userID)
	return results, nil
}

// Away is a message that was put away.
type Away struct {
	cache.Message
	// DueAt is when it comes back (RFC 3339). It is missing if another program has put it there.
	DueAt string `json:"dueAt,omitempty"`
	// HomeID is the folder that it comes back to. Without one, that is the inbox.
	HomeID int64 `json:"homeId,omitempty"`
	// ConversationID is the same for messages that belong together. They are put away together, too.
	ConversationID int64 `json:"conversationId"`
}

// Waiting is a message that the user has sent and that nobody has answered yet.
type Waiting struct {
	cache.Message
	DueAt string `json:"dueAt"`
	// Reminded means that the user was told, and that it goes on until they end it.
	Reminded bool `json:"reminded"`
}

// List is what a user has put off.
type List struct {
	// Away has what comes back first at the top, and at the end what has no time.
	Away    []Away    `json:"away"`
	Waiting []Waiting `json:"waiting"`
}

// List returns everything that a user has put off, as far as the cache has it.
func (s *Service) List(ctx context.Context, userID int64) (out List, err error) {
	out = List{Away: []Away{}, Waiting: []Waiting{}}
	away, err := s.q.Away(ctx, queries.AwayParams{UserID: userID, Max: maxListed})
	if err != nil {
		return out, err
	}
	waiting, err := s.q.AllAwaited(ctx, userID)
	if err != nil {
		return out, err
	}
	var ids []int64
	for _, r := range away {
		ids = append(ids, r.ID)
	}
	sent := map[int64]queries.AllAwaitedRow{}
	var order []int64
	for _, w := range waiting {
		m, err := s.q.SentCopy(ctx, queries.SentCopyParams{AccountID: w.AccountID, MessageID: w.MessageID})
		if errors.Is(err, sql.ErrNoRows) || err == nil && m.ThrownAway {
			continue // not loaded yet, or not for long
		}
		if err != nil {
			return out, err
		}
		sent[m.ID], order, ids = w, append(order, m.ID), append(ids, m.ID)
	}
	if len(ids) == 0 {
		return out, nil
	}
	list, err := s.cache.ByID(ctx, userID, ids)
	byID := map[int64]cache.Message{}
	for _, m := range list {
		byID[m.ID] = m
	}
	for _, r := range away {
		if m, ok := byID[r.ID]; ok {
			out.Away = append(out.Away, Away{m, r.DueAt, r.HomeID, r.Conversation})
		}
	}
	for _, id := range order {
		if m, ok := byID[id]; ok {
			out.Waiting = append(out.Waiting, Waiting{m, sent[id].DueAt, sent[id].Reminded})
		}
	}
	return out, err
}

// Await reminds the user at a time if nobody has answered one of their messages by then.
func (s *Service) Await(ctx context.Context, userID, messageID int64, at time.Time) error {
	if err := checkTime(at); err != nil {
		return err
	}
	l, err := s.cache.Locate(ctx, userID, messageID)
	if err != nil {
		return err
	}
	own, err := s.q.IsOwn(ctx, messageID)
	if err != nil {
		return err
	}
	if l.MessageID == "" || l.Role == cache.Drafts || l.Role != cache.Sent && !own {
		return ErrNotSent
	}
	answered, err := s.q.IsAnswered(ctx, queries.IsAnsweredParams{MessageID: l.MessageID, AccountID: l.AccountID})
	if err != nil {
		return err
	}
	if answered {
		return ErrAnswered
	}
	if err := s.q.PutAwaited(ctx, queries.PutAwaitedParams{AccountID: l.AccountID, MessageID: l.MessageID, DueAt: db.Timestamp(at)}); err != nil {
		return err
	}
	s.changed(userID)
	s.lookAt(l.AccountID)
	return nil
}

// EndAwait stops waiting for an answer. It is no error if nobody does.
func (s *Service) EndAwait(ctx context.Context, userID, messageID int64) error {
	l, err := s.cache.Locate(ctx, userID, messageID)
	if err != nil {
		return err
	}
	if _, err := s.q.EndAwaited(ctx, queries.EndAwaitedParams{AccountID: l.AccountID, MessageID: l.MessageID}); err != nil {
		return err
	}
	s.changed(userID)
	return nil
}
