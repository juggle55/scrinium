package davstore

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"sync"
	"time"

	"github.com/juggle55/scrinium/internal/accounts"
	"github.com/juggle55/scrinium/internal/contain"
	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/davstore/queries"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/retry"
)

// State is what the sync of an account is doing.
type State string

const (
	Syncing  State = "syncing"  // the first time, or after a new login
	Idle     State = "idle"     // up to date
	Retrying State = "retrying" // failed, will try again
	Stopped  State = "stopped"  // failed, waits for a new login
	Paused   State = "paused"   // the user does not want it for now
)

// Status is shown to the user.
type Status struct {
	State       State  `json:"state"`
	LastSuccess string `json:"lastSuccess"` // RFC 3339, empty if never
	// LastError is missing while everything works.
	LastError phrase.Text `json:"lastError,omitempty"`
}

// Options tune the timing. Zero values mean the defaults.
type Options struct {
	Poll       time.Duration // between two syncs of an account, instead of what its user has chosen; for tests
	Full       time.Duration // between two comparisons of everything
	MinBackoff time.Duration // before the first retry, see package retry
}

// Syncer keeps the copy in step with the servers. Each kind of each account is on its own: trouble with
// contacts does not hold up the calendar, and trouble with one server does not hold up another one.
// Only one sync at a time works on the same kind of an account.
type Syncer struct {
	store *Store
	hub   *events.Hub
	opts  Options
	poke  map[*Kind]chan struct{}
	stop  context.CancelFunc
	done  sync.WaitGroup

	mu       sync.Mutex
	accounts map[int64]*accountSync
	paused   map[paused]int // how often, see pause
}

type paused struct {
	accountID int64
	kind      *Kind
}

type accountSync struct {
	userID int64
	mark   accounts.Mark // of the login that all of this is about
	kinds  map[*Kind]*kindSync
}

// kindSync is the sync of one kind for one account.
type kindSync struct {
	status   Status
	next     time.Time
	backoff  retry.Backoff
	homes    []string // nil: look for them
	lastFull time.Time
	// edits counts the changes made through Scrinium. A sync that began before
	// one may have old answers, and must not store them.
	edits   int
	running bool
	// broken are the objects that the server has failed with. The first time, that may be over in a
	// moment. Only the sync uses it, which runs once at a time.
	broken map[string]bool
}

// waits reports whether nothing happens until the user does something.
func (u *kindSync) waits() bool { return u.status.State == Stopped || u.status.State == Paused }

// errOvertaken means that the user changed something during the sync.
var errOvertaken = errors.New("overtaken by a change")

// NewSyncer returns a Syncer that does nothing before Start.
func NewSyncer(store *Store, hub *events.Hub, opts Options) *Syncer {
	if opts.Full == 0 {
		opts.Full = 24 * time.Hour
	}
	if opts.MinBackoff == 0 {
		opts.MinBackoff = 10 * time.Second
	}
	y := &Syncer{store: store, hub: hub, opts: opts, poke: map[*Kind]chan struct{}{}, accounts: map[int64]*accountSync{}, paused: map[paused]int{}}
	for _, kind := range store.kinds {
		y.poke[kind] = make(chan struct{}, 1)
	}
	return y
}

// Start begins syncing all accounts with calendars and contacts.
func (y *Syncer) Start() error {
	ctx, cancel := context.WithCancel(context.Background())
	y.stop = cancel
	ids, err := y.store.accounts.WithDAV(ctx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		y.AccountChanged(ctx, id)
	}
	for _, kind := range y.store.kinds {
		y.done.Go(func() { y.run(ctx, kind) })
		y.done.Go(func() {
			if err := y.store.index(ctx, kind); err != nil && ctx.Err() == nil {
				slog.Error("cannot index everything for searching, will go on after a restart", "kind", kind.Name, "err", err)
			}
		})
	}
	return nil
}

// Close stops the sync and waits for it.
func (y *Syncer) Close() {
	if y.stop != nil {
		y.stop()
		y.done.Wait()
	}
}

// AccountChanged looks at an account after it was added, changed or deleted. With a new server or login,
// its sync starts over.
func (y *Syncer) AccountChanged(ctx context.Context, id int64) {
	l, err := y.store.login(ctx, id)
	if err != nil && l.userID == 0 {
		if !errors.Is(err, ErrNoLogin) {
			slog.Error("cannot read an account", "account", id, "err", err)
			return
		}
		y.AccountRemoved(id)
		return
	}
	if errors.Is(err, ErrNoLogin) {
		y.AccountRemoved(id) // it has only mail
		return
	}
	state := Syncing
	if !l.enabled {
		state = Paused
	}
	y.mu.Lock()
	old := y.accounts[id]
	if old != nil && err == nil && reflect.DeepEqual(old.mark, l.server.Mark()) && old.isPaused() == (state == Paused) {
		y.mu.Unlock()
		return // only its name, for example
	}
	a := &accountSync{userID: l.userID, mark: l.server.Mark(), kinds: map[*Kind]*kindSync{}}
	for _, kind := range y.store.kinds {
		a.kinds[kind] = &kindSync{status: Status{State: state}, backoff: retry.Backoff{Shortest: y.opts.MinBackoff}, broken: map[string]bool{}}
		if old != nil {
			a.kinds[kind].status.LastSuccess = old.kinds[kind].status.LastSuccess
		}
	}
	y.accounts[id] = a
	y.mu.Unlock()
	y.wake(l.userID)
}

func (a *accountSync) isPaused() bool {
	for _, u := range a.kinds {
		return u.status.State == Paused
	}
	return false
}

// AccountRemoved forgets an account.
func (y *Syncer) AccountRemoved(id int64) {
	y.mu.Lock()
	a := y.accounts[id]
	delete(y.accounts, id)
	y.mu.Unlock()
	if a != nil {
		y.wake(a.userID)
	}
}

// Forget does this with all accounts of a user who is gone.
func (y *Syncer) Forget(userID int64) {
	y.mu.Lock()
	maps.DeleteFunc(y.accounts, func(_ int64, a *accountSync) bool { return a.userID == userID })
	y.mu.Unlock()
}

// find returns the state of a kind, or nil for an account that has none. The caller holds the lock.
func (y *Syncer) find(accountID int64, kind *Kind) *kindSync {
	if a := y.accounts[accountID]; a != nil {
		return a.kinds[kind]
	}
	return nil
}

// pause keeps the sync of one kind away while many objects are stored, because
// each of them would make it start again. resume starts it at once.
func (y *Syncer) pause(accountID int64, kind *Kind) (resume func()) {
	key := paused{accountID, kind}
	y.mu.Lock()
	y.paused[key]++
	y.mu.Unlock()
	return sync.OnceFunc(func() {
		y.mu.Lock()
		if y.paused[key]--; y.paused[key] <= 0 {
			delete(y.paused, key)
		}
		y.mu.Unlock()
		y.now(accountID, kind)
	})
}

// Now syncs all accounts of a user at once, except where the server has refused the login.
func (y *Syncer) Now(userID int64, kind *Kind) {
	y.mu.Lock()
	for _, a := range y.accounts {
		if a.userID == userID {
			a.kinds[kind].hurry()
		}
	}
	y.mu.Unlock()
	y.look(kind)
}

// now does this with one account.
func (y *Syncer) now(accountID int64, kind *Kind) {
	y.mu.Lock()
	y.find(accountID, kind).hurry()
	y.mu.Unlock()
	y.look(kind)
}

func (u *kindSync) hurry() {
	if u != nil && !u.waits() {
		u.next = time.Time{}
	}
}

// edited makes a running sync start again. It belongs after the request that
// changes something on the server, and before looking at the result.
func (y *Syncer) edited(accountID int64, kind *Kind) {
	y.mu.Lock()
	defer y.mu.Unlock()
	if u := y.find(accountID, kind); u != nil {
		u.edits++
	}
}

// overtaken reports whether something was edited since edits was read.
func (y *Syncer) overtaken(accountID int64, kind *Kind, edits int) bool {
	y.mu.Lock()
	defer y.mu.Unlock()
	u := y.find(accountID, kind)
	return u != nil && u.edits != edits
}

// changed tells the browsers of a user to load everything again.
func (y *Syncer) changed(userID int64, kind *Kind) {
	y.hub.Publish(userID, events.Event{Type: kind.Changed})
}

// wake shows a new or removed login everywhere.
func (y *Syncer) wake(userID int64) {
	for _, kind := range y.store.kinds {
		y.hub.Publish(userID, events.Event{Type: kind.StatusChanged})
		y.changed(userID, kind)
		y.look(kind)
	}
}

// look makes run check who is due.
func (y *Syncer) look(kind *Kind) {
	select {
	case y.poke[kind] <- struct{}{}:
	default:
	}
}

// Status returns the state, or nil for an account without calendars and contacts.
func (y *Syncer) Status(accountID int64, kind *Kind) *Status {
	y.mu.Lock()
	defer y.mu.Unlock()
	if u := y.find(accountID, kind); u != nil {
		status := u.status
		return &status
	}
	return nil
}

// AccountStatus is the state of one of several accounts.
type AccountStatus struct {
	AccountID int64 `json:"accountId"`
	Status
}

// Statuses returns those of all accounts of a user, in the order they were added.
func (y *Syncer) Statuses(userID int64, kind *Kind) []AccountStatus {
	y.mu.Lock()
	defer y.mu.Unlock()
	list := []AccountStatus{} // not nil: it becomes [] in JSON
	for id, a := range y.accounts {
		if a.userID == userID {
			list = append(list, AccountStatus{id, a.kinds[kind].status})
		}
	}
	slices.SortFunc(list, func(a, b AccountStatus) int { return cmp.Compare(a.AccountID, b.AccountID) })
	return list
}

// Resting reports whether no sync of an account is running or due soon, and the last one has
// worked. Tests use it to make sure that none hides a mistake.
func (y *Syncer) Resting(accountID int64, kind *Kind) bool {
	y.mu.Lock()
	defer y.mu.Unlock()
	u := y.find(accountID, kind)
	return u != nil && !u.running && u.status.State == Idle && time.Until(u.next) > time.Minute && len(y.poke[kind]) == 0
}

func (y *Syncer) run(ctx context.Context, kind *Kind) {
	for ctx.Err() == nil {
		id, u, wait := y.take(kind)
		if u == nil {
			select {
			case <-ctx.Done():
			case <-y.poke[kind]:
			case <-time.After(wait):
			}
			continue
		}
		y.done.Go(func() {
			y.syncAccount(ctx, id, kind, u)
			y.look(kind)
		})
	}
}

// take returns an account that is due and marks it as running, or says how long none is.
func (y *Syncer) take(kind *Kind) (accountID int64, u *kindSync, wait time.Duration) {
	y.mu.Lock()
	defer y.mu.Unlock()
	var first *kindSync
	for id, a := range y.accounts {
		if u := a.kinds[kind]; !u.running && !u.waits() && y.paused[paused{id, kind}] == 0 && (first == nil || u.next.Before(first.next)) {
			accountID, first = id, u
		}
	}
	if first == nil {
		return 0, nil, time.Hour
	}
	if wait := time.Until(first.next); wait > 0 {
		return 0, nil, wait
	}
	// syncAccount says when, because that has to be read from the database.
	first.next, first.running = time.Now().Add(time.Hour), true
	return accountID, first, 0
}

// schedule sets when an account is due again after a sync that begins now, so that Now during the sync
// starts another one. What the user has chosen is read without the lock: someone who writes to the
// database may be waiting for it.
func (y *Syncer) schedule(ctx context.Context, accountID int64, u *kindSync) {
	next := time.Now()
	if y.opts.Poll != 0 {
		next = next.Add(y.opts.Poll)
	} else {
		next = next.Add(y.store.accounts.RoundsOf(ctx, accountID).DAV)
	}
	y.mu.Lock()
	defer y.mu.Unlock()
	if !u.next.IsZero() {
		u.next = next
	}
}

// PaceChanged looks at the accounts of a user now, and from then on as often as they have chosen since.
// Those that wait after an error go on waiting.
func (y *Syncer) PaceChanged(userID int64) {
	y.mu.Lock()
	for _, a := range y.accounts {
		for _, u := range a.kinds {
			if a.userID == userID && (u.running || u.status.State != Retrying) {
				u.hurry()
			}
		}
	}
	y.mu.Unlock()
	for _, kind := range y.store.kinds {
		y.look(kind)
	}
}

func (y *Syncer) syncAccount(ctx context.Context, accountID int64, kind *Kind, u *kindSync) {
	y.schedule(ctx, accountID, u)
	y.mu.Lock()
	job := *u
	y.mu.Unlock()
	defer func() {
		y.mu.Lock()
		u.running = false
		y.mu.Unlock()
	}()

	full := time.Since(job.lastFull) > y.opts.Full
	if full {
		job.homes = nil
	}
	var homes []string
	err := contain.Panics(func() (err error) {
		homes, err = y.sync(ctx, accountID, kind, job, full)
		return err
	})
	if ctx.Err() != nil {
		return
	}

	y.mu.Lock()
	a := y.accounts[accountID]
	if a == nil || a.kinds[kind] != u || u.waits() {
		y.mu.Unlock()
		return // another login, or this one does not work any more
	}
	if errors.Is(err, ErrNoLogin) {
		delete(y.accounts, accountID) // removed without telling, such as with the user
		y.mu.Unlock()
		return
	}
	if err != nil && u.edits != job.edits {
		// Also for other errors: a collection may be gone because of the change.
		u.next = time.Time{}
		y.mu.Unlock()
		return
	}
	changed := []*Kind{kind}
	if err == nil {
		u.succeeded(homes, full)
	} else if u.failed(err, kind, slog.With("account", accountID, "user", a.userID, "kind", kind.Name)) {
		// The login is the same for everything.
		for other, v := range a.kinds {
			if other != kind {
				v.status.State, v.status.LastError = Stopped, u.status.LastError
				changed = append(changed, other)
			}
		}
	}
	y.mu.Unlock()
	for _, kind := range changed {
		y.hub.Publish(a.userID, events.Event{Type: kind.StatusChanged})
	}
}

func (u *kindSync) succeeded(homes []string, full bool) {
	u.homes = homes
	u.backoff.Worked()
	if full {
		u.lastFull = time.Now()
	}
	u.status = Status{State: Idle, LastSuccess: time.Now().UTC().Format(time.RFC3339)}
}

// failed decides whether to try again. If not, it returns true.
func (u *kindSync) failed(err error, kind *Kind, log *slog.Logger) (giveUp bool) {
	u.homes = nil // they may have moved
	message, why := kind.NotLoaded, "the calendar and contacts server refuses the login"
	var failed *dav.Error
	switch {
	case errors.Is(err, ErrPasswordNeeded):
		giveUp, message, why = true, phrase.CalendarPasswordUnreadable.Say(), "there is no password that can be read"
	case errors.Is(err, accounts.ErrNoBuiltin):
		giveUp, message, why = true, phrase.CalendarNotSetUp.Say(), "SCRINIUM_DAV_URL is not set"
	case errors.As(err, &failed):
		message = failed.Message
		giveUp = failed.Kind == dav.Login && u.backoff.Refused()
	}
	u.status.LastError = message
	if giveUp {
		u.status.State = Stopped
		log.Warn("sync stopped", "why", why)
		return true
	}
	u.status.State = Retrying
	wait := u.backoff.Next()
	u.next = time.Now().Add(wait)
	log.Warn("sync with the calendar and contacts server failed, will retry", "err", describe(err), "wait", wait.Round(time.Second))
	return false
}

// describe adds the cause for the log. It contains addresses, never contents.
func describe(err error) string {
	var failed *dav.Error
	if errors.As(err, &failed) && failed.Err != nil {
		return failed.Message.String() + " " + failed.Err.Error()
	}
	return err.Error()
}

// sync brings one kind of the copy of one account up to date. job is the state
// from when it began.
func (y *Syncer) sync(ctx context.Context, accountID int64, kind *Kind, job kindSync, full bool) (homes []string, err error) {
	l, err := y.store.login(ctx, accountID)
	if err != nil {
		return nil, err
	}
	client := l.server.Client(kind.Content).Patient()
	write := func(change func(tx *sql.Tx) error) error {
		return y.store.write(ctx, l, func(tx *sql.Tx) error {
			if y.overtaken(accountID, kind, job.edits) {
				return errOvertaken
			}
			return change(tx)
		})
	}
	if homes = job.homes; homes == nil {
		if homes, err = client.Homes(ctx, kind.Content); err != nil {
			return nil, err
		}
	}
	list, err := client.States(ctx, kind.Content, homes)
	if crashes(err) {
		list, err = client.Collections(ctx, kind.Content, homes) // then each one is asked for changes
	}
	if err != nil {
		return nil, err
	}
	changed := false
	if err := write(func(tx *sql.Tx) (err error) {
		changed, err = replaceCollections(ctx, tx, l, kind, list)
		return err
	}); err != nil {
		return nil, err
	}
	publish := func() { y.changed(l.userID, kind) }
	if changed {
		publish()
	}

	stored, err := y.store.collections(ctx, accountID, kind)
	if err != nil {
		return nil, err
	}
	current := map[string]string{}
	for _, c := range list {
		current[c.Path] = c.SyncToken
	}
	var firstErr error
	for _, c := range stored {
		seen := current[c.Path]
		if !full && seen != "" && seen == c.seenToken {
			continue
		}
		job := collectionSync{y.store, client, kind, write, c, seen, publish, job.broken}
		if err := job.run(ctx, full); err != nil {
			var failed *dav.Error
			if errors.As(err, &failed) && failed.Kind == dav.Status && ctx.Err() == nil {
				// Something about this collection. The others may still work.
				slog.Warn("cannot sync a calendar or address book", "account", accountID, "collection", c.ID, "err", describe(err))
				firstErr = cmp.Or(firstErr, err)
				continue
			}
			return nil, err
		}
	}
	return homes, firstErr
}

// collectionSync is one pass over one collection.
type collectionSync struct {
	store   *Store
	client  *dav.Client
	kind    *Kind
	write   func(change func(tx *sql.Tx) error) error
	c       Collection
	seen    string // the token in the list of collections
	publish func()
	broken  map[string]bool // see kindSync
}

// run loads what changed. Everything is stored in batches, and the token only
// with the last one: after an interruption, the next pass finds the same
// changes again and skips the objects it already has.
func (j collectionSync) run(ctx context.Context, full bool) error {
	token := j.c.syncToken
	if full {
		token = ""
	}
	items, next, err := j.client.Changes(ctx, j.c.Path, token)
	if token != "" && refusesRequest(err) {
		token = "" // too old, or the collection was created anew
		items, next, err = j.client.Changes(ctx, j.c.Path, token)
	}
	if refusesRequest(err) {
		// A server without sync tokens, or one that fails with them.
		items, err = j.client.List(ctx, j.c.Path)
	}
	if err != nil {
		return err
	}

	stored, err := j.store.objects(ctx, j.c.ID)
	if err != nil {
		return err
	}
	var load, gone []string
	etags := map[string]string{}
	listed := map[string]bool{}
	for _, item := range items {
		key := dav.PathKey(item.Path)
		old, exists := stored[key]
		switch {
		case item.Gone:
			if exists && !listed[key] {
				gone = append(gone, old.path)
			}
		case !listed[key] && (!exists || item.ETag == "" || item.ETag != old.etag):
			load = append(load, item.Path)
			etags[key] = item.ETag
		}
		listed[key] = true
	}
	if token == "" { // items are all there is
		for key, old := range stored {
			if !listed[key] {
				gone = append(gone, old.path)
			}
		}
	}

	var failed error
	for len(load) > 0 {
		batch := load[:min(j.kind.BatchSize, len(load))]
		load = load[len(batch):]
		found, broken, err := j.load(ctx, batch, etags)
		if err != nil {
			return err
		}
		for _, item := range found {
			delete(j.broken, dav.PathKey(item.Path))
		}
		for path, err := range broken {
			key := dav.PathKey(path)
			if !j.broken[key] {
				failed = err // perhaps only for a moment
			} else if _, exists := stored[key]; !exists {
				found = append(found, dav.Item{Path: path}) // unreadable, without an ETag: everything is compared once a day, and then it is tried again
			}
			j.broken[key] = true
		}
		if err := j.write(func(tx *sql.Tx) error {
			for _, item := range found {
				if item.Gone {
					if err := deleteObject(ctx, tx, j.c.ID, item.Path); err != nil {
						return err
					}
				} else if err := putObject(ctx, tx, j.kind, j.c.ID, item); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
		j.publish()
	}
	if failed != nil {
		return failed // without the token, so that the next pass finds them again
	}
	if err := j.write(func(tx *sql.Tx) error {
		for _, path := range gone {
			if err := deleteObject(ctx, tx, j.c.ID, path); err != nil {
				return err
			}
		}
		return queries.New(tx).SetTokens(ctx, queries.SetTokensParams{SyncToken: next, SeenToken: j.seen, ID: j.c.ID})
	}); err != nil {
		return err
	}
	if len(gone) > 0 {
		j.publish()
	}
	return nil
}

// refusesRequest reports whether the server does not accept a request, although
// it works otherwise.
func refusesRequest(err error) bool {
	var failed *dav.Error
	return errors.As(err, &failed) && failed.Kind == dav.Status && failed.Status >= 400 &&
		(failed.Status < 500 || failed.Status == http.StatusNotImplemented || crashes(err))
}

// crashes reports whether the server has a mistake of its own with a request. Another question may
// still work: mailbox.org answers one of them like this. Other errors from 502 on are about the whole server.
func crashes(err error) bool { return dav.HasStatus(err, http.StatusInternalServerError) }

// mostBroken is how many objects in a row may fail before it must be the server and not them.
const mostBroken = 10

// load returns one item for each path, spelled as in paths. What the server does
// not send becomes an unreadable object, so that it is counted and not asked for
// again and again. broken has those that the server fails with, even when it is asked for them alone.
func (j collectionSync) load(ctx context.Context, paths []string, etags map[string]string) (items []dav.Item, broken map[string]error, err error) {
	broken = map[string]error{}
	inRow := 0
	var load func(paths []string) error
	load = func(paths []string) error {
		found, err := j.client.Multiget(ctx, j.kind.Content, j.c.Path, paths)
		var failed *dav.Error
		tooLarge := errors.As(err, &failed) && failed.Kind == dav.TooLarge
		switch {
		case (tooLarge || crashes(err)) && len(paths) > 1:
			half := len(paths) / 2
			if err := load(paths[:half]); err != nil {
				return err
			}
			return load(paths[half:])
		case crashes(err):
			data, etag, alone := j.client.Get(ctx, paths[0])
			if crashes(alone) {
				broken[paths[0]] = err
				if inRow++; inRow >= mostBroken {
					return err
				}
				return nil
			}
			if alone != nil && !dav.IsGone(alone) {
				return alone
			}
			found = []dav.Item{{Path: paths[0], ETag: etag, Data: string(data), Gone: alone != nil}}
		case err != nil && !tooLarge:
			return err
		}
		inRow = 0
		items = append(items, complete(paths, found, etags)...)
		return nil
	}
	err = load(paths)
	return items, broken, err
}

// complete returns one item for each path.
func complete(paths []string, found []dav.Item, etags map[string]string) []dav.Item {
	byKey := map[string]dav.Item{}
	for _, item := range found {
		byKey[dav.PathKey(item.Path)] = item
	}
	out := make([]dav.Item, 0, len(paths))
	for _, path := range paths {
		key := dav.PathKey(path)
		item := byKey[key]
		item.Path = path
		if item.ETag == "" {
			item.ETag = etags[key]
		}
		out = append(out, item)
	}
	return out
}
