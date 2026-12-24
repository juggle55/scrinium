package davstore

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/juggle55/scrinium/internal/contain"
	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/davstore/queries"
	"github.com/juggle55/scrinium/internal/events"
	"github.com/juggle55/scrinium/internal/phrase"
	"github.com/juggle55/scrinium/internal/retry"
)

// State is what the sync of a user is doing.
type State string

const (
	Syncing  State = "syncing"  // the first time, or after a new login
	Idle     State = "idle"     // up to date
	Retrying State = "retrying" // failed, will try again
	Stopped  State = "stopped"  // failed, waits for a new login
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
	Poll       time.Duration // between two syncs of a user
	Full       time.Duration // between two comparisons of everything
	MinBackoff time.Duration // before the first retry, see package retry
}

// Syncer keeps the copy in step with the server. For each kind, one goroutine
// works for all users, one after the other: trouble with contacts does not hold
// up the calendar.
type Syncer struct {
	store *Store
	hub   *events.Hub
	opts  Options
	poke  map[*Kind]chan struct{}
	stop  context.CancelFunc
	done  sync.WaitGroup

	mu     sync.Mutex
	users  map[int64]map[*Kind]*userSync
	paused map[paused]int // how often, see pause
}

type paused struct {
	userID int64
	kind   *Kind
}

// userSync is the sync of one kind for one user.
type userSync struct {
	status   Status
	next     time.Time
	backoff  retry.Backoff
	homes    []string // nil: look for them
	lastFull time.Time
	// edits counts the changes made through Scrinium. A sync that began before
	// one may have old answers, and must not store them.
	edits   int
	running bool
}

// errOvertaken means that the user changed something during the sync.
var errOvertaken = errors.New("overtaken by a change")

// NewSyncer returns a Syncer that does nothing before Start.
func NewSyncer(store *Store, hub *events.Hub, opts Options) *Syncer {
	if opts.Poll == 0 {
		opts.Poll = 2 * time.Minute
	}
	if opts.Full == 0 {
		opts.Full = 24 * time.Hour
	}
	if opts.MinBackoff == 0 {
		opts.MinBackoff = 10 * time.Second
	}
	y := &Syncer{store: store, hub: hub, opts: opts, poke: map[*Kind]chan struct{}{}, users: map[int64]map[*Kind]*userSync{}, paused: map[paused]int{}}
	for _, kind := range store.kinds {
		y.poke[kind] = make(chan struct{}, 1)
	}
	return y
}

// Start begins syncing for everyone with a login.
func (y *Syncer) Start() error {
	ctx, cancel := context.WithCancel(context.Background())
	y.stop = cancel
	if y.store.url == nil {
		return nil
	}
	ids, err := y.store.users(ctx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		y.LoginChanged(id)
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

// LoginChanged starts over with a new login.
func (y *Syncer) LoginChanged(userID int64) {
	all := map[*Kind]*userSync{}
	for _, kind := range y.store.kinds {
		all[kind] = &userSync{status: Status{State: Syncing}, backoff: retry.Backoff{Shortest: y.opts.MinBackoff}}
	}
	y.mu.Lock()
	y.users[userID] = all
	y.mu.Unlock()
	y.wake(userID)
}

// LoginRemoved forgets a user.
func (y *Syncer) LoginRemoved(userID int64) {
	y.mu.Lock()
	delete(y.users, userID)
	y.mu.Unlock()
	y.wake(userID)
}

// pause keeps the sync of one kind away while many objects are stored, because
// each of them would make it start again. resume starts it at once.
func (y *Syncer) pause(userID int64, kind *Kind) (resume func()) {
	key := paused{userID, kind}
	y.mu.Lock()
	y.paused[key]++
	y.mu.Unlock()
	return sync.OnceFunc(func() {
		y.mu.Lock()
		if y.paused[key]--; y.paused[key] <= 0 {
			delete(y.paused, key)
		}
		y.mu.Unlock()
		y.Now(userID, kind)
	})
}

// Now syncs a user at once, unless the server has refused the login.
func (y *Syncer) Now(userID int64, kind *Kind) {
	y.mu.Lock()
	if u := y.users[userID][kind]; u != nil && u.status.State != Stopped {
		u.next = time.Time{}
	}
	y.mu.Unlock()
	y.look(kind)
}

// edited makes a running sync start again. It belongs after the request that
// changes something on the server, and before looking at the result.
func (y *Syncer) edited(userID int64, kind *Kind) {
	y.mu.Lock()
	defer y.mu.Unlock()
	if u := y.users[userID][kind]; u != nil {
		u.edits++
	}
}

// overtaken reports whether something was edited since edits was read.
func (y *Syncer) overtaken(userID int64, kind *Kind, edits int) bool {
	y.mu.Lock()
	defer y.mu.Unlock()
	u := y.users[userID][kind]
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

// Status returns the state, or nil for a user without a login.
func (y *Syncer) Status(userID int64, kind *Kind) *Status {
	y.mu.Lock()
	defer y.mu.Unlock()
	if u := y.users[userID][kind]; u != nil {
		status := u.status
		return &status
	}
	return nil
}

// Resting reports whether no sync is running or due soon, and the last one has
// worked. Tests use it to make sure that none hides a mistake.
func (y *Syncer) Resting(userID int64, kind *Kind) bool {
	_, wait := y.due(kind)
	y.mu.Lock()
	defer y.mu.Unlock()
	u := y.users[userID][kind]
	return u != nil && !u.running && u.status.State == Idle && wait > time.Minute && len(y.poke[kind]) == 0
}

func (y *Syncer) run(ctx context.Context, kind *Kind) {
	for ctx.Err() == nil {
		id, wait := y.due(kind)
		if wait > 0 {
			select {
			case <-ctx.Done():
			case <-y.poke[kind]:
			case <-time.After(wait):
			}
			continue
		}
		y.syncUser(ctx, id, kind)
	}
}

// due returns the user who waits the longest, or how long nobody needs a sync.
func (y *Syncer) due(kind *Kind) (userID int64, wait time.Duration) {
	y.mu.Lock()
	defer y.mu.Unlock()
	var first *userSync
	for id, all := range y.users {
		if u := all[kind]; u.status.State != Stopped && y.paused[paused{id, kind}] == 0 && (first == nil || u.next.Before(first.next)) {
			userID, first = id, u
		}
	}
	if first == nil {
		return 0, time.Hour
	}
	return userID, time.Until(first.next)
}

func (y *Syncer) syncUser(ctx context.Context, userID int64, kind *Kind) {
	y.mu.Lock()
	u := y.users[userID][kind]
	if u == nil {
		y.mu.Unlock()
		return
	}
	job := *u
	// Counts from the start, so that Now during the sync starts another one.
	u.next = time.Now().Add(y.opts.Poll)
	u.running = true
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
		homes, err = y.sync(ctx, userID, kind, job, full)
		return err
	})
	if ctx.Err() != nil {
		return
	}

	y.mu.Lock()
	if y.users[userID][kind] != u || u.status.State == Stopped {
		y.mu.Unlock()
		return // another login, or this one does not work any more
	}
	if errors.Is(err, ErrNoLogin) {
		delete(y.users, userID) // removed without telling, such as with the user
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
	} else if u.failed(err, kind, slog.With("user", userID, "kind", kind.Name)) {
		// The login is the same for everything.
		for other, v := range y.users[userID] {
			if other != kind {
				v.status.State, v.status.LastError = Stopped, u.status.LastError
				changed = append(changed, other)
			}
		}
	}
	y.mu.Unlock()
	for _, kind := range changed {
		y.hub.Publish(userID, events.Event{Type: kind.StatusChanged})
	}
}

func (u *userSync) succeeded(homes []string, full bool) {
	u.homes = homes
	u.backoff.Worked()
	if full {
		u.lastFull = time.Now()
	}
	u.status = Status{State: Idle, LastSuccess: time.Now().UTC().Format(time.RFC3339)}
}

// failed decides whether to try again. If not, it returns true.
func (u *userSync) failed(err error, kind *Kind, log *slog.Logger) (giveUp bool) {
	u.homes = nil // they may have moved
	message := kind.NotLoaded
	var failed *dav.Error
	giveUp = errors.Is(err, ErrPasswordNeeded)
	if giveUp {
		message = phrase.CalendarPasswordUnreadable.Say()
	} else if errors.As(err, &failed) {
		message = failed.Message
		giveUp = failed.Kind == dav.Login && u.backoff.Refused()
	}
	u.status.LastError = message
	if giveUp {
		u.status.State = Stopped
		log.Warn("sync stopped, the calendar and contacts server refuses the login")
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

// sync brings one kind of the copy of one user up to date. job is the state
// from when it began.
func (y *Syncer) sync(ctx context.Context, userID int64, kind *Kind, job userSync, full bool) (homes []string, err error) {
	client, sealed, err := y.store.client(ctx, userID)
	if err != nil {
		return nil, err
	}
	write := func(change func(tx *sql.Tx) error) error {
		return y.store.write(ctx, userID, sealed, func(tx *sql.Tx) error {
			if y.overtaken(userID, kind, job.edits) {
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
	list, err := client.Collections(ctx, kind.Content, homes)
	if err != nil {
		return nil, err
	}
	changed := false
	if err := write(func(tx *sql.Tx) (err error) {
		changed, err = replaceCollections(ctx, tx, userID, kind, list)
		return err
	}); err != nil {
		return nil, err
	}
	publish := func() { y.changed(userID, kind) }
	if changed {
		publish()
	}

	stored, err := y.store.collections(ctx, userID, kind)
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
		job := collectionSync{y.store, client, kind, write, c, seen, publish}
		if err := job.run(ctx, full); err != nil {
			var failed *dav.Error
			if errors.As(err, &failed) && failed.Kind == dav.Status && ctx.Err() == nil {
				// Something about this collection. The others may still work.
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
		// A server without sync tokens.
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

	for len(load) > 0 {
		batch := load[:min(j.kind.BatchSize, len(load))]
		load = load[len(batch):]
		found, err := j.load(ctx, batch, etags)
		if err != nil {
			return err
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
		(failed.Status < 500 || failed.Status == http.StatusNotImplemented)
}

// load returns one item for each path, spelled as in paths. What the server does
// not send becomes an unreadable object, so that it is counted and not asked for
// again and again.
func (j collectionSync) load(ctx context.Context, paths []string, etags map[string]string) ([]dav.Item, error) {
	found, err := j.client.Multiget(ctx, j.kind.Content, j.c.Path, paths)
	var failed *dav.Error
	if errors.As(err, &failed) && failed.Kind == dav.TooLarge {
		if len(paths) > 1 {
			half := len(paths) / 2
			first, err := j.load(ctx, paths[:half], etags)
			if err != nil {
				return nil, err
			}
			second, err := j.load(ctx, paths[half:], etags)
			return append(first, second...), err
		}
		err = nil
	}
	if err != nil {
		return nil, err
	}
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
	return out, nil
}
