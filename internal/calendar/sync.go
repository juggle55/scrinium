package calendar

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"sync"
	"time"

	"github.com/juggle55/scrinium/internal/contain"
	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/events"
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
	LastError   string `json:"lastError"`   // empty while everything works
}

// Options tune the timing. Zero values mean the defaults.
type Options struct {
	Poll       time.Duration // between two syncs of a user
	Full       time.Duration // between two comparisons of everything
	MinBackoff time.Duration // before the first retry, doubles up to maxBackoff
}

const (
	maxBackoff  = 15 * time.Minute
	maxRefusals = 3 // of a login that worked before
	batchSize   = 100
)

// Syncer keeps the copy of all calendars in step with the server. One goroutine
// works for all users, one after the other.
type Syncer struct {
	store *Store
	hub   *events.Hub
	opts  Options
	poke  chan struct{}
	stop  context.CancelFunc
	done  chan struct{}

	mu    sync.Mutex
	users map[int64]*userSync
}

type userSync struct {
	status   Status
	next     time.Time
	backoff  time.Duration
	refusals int
	worked   bool
	homes    []string // empty: look for them
	lastFull time.Time
}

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
	return &Syncer{store: store, hub: hub, opts: opts, poke: make(chan struct{}, 1), users: map[int64]*userSync{}}
}

// Start begins syncing for everyone with a login.
func (y *Syncer) Start() error {
	ctx, cancel := context.WithCancel(context.Background())
	y.stop, y.done = cancel, make(chan struct{})
	if y.store.url == nil {
		close(y.done)
		return nil
	}
	rows, err := y.store.db.QueryContext(ctx, `SELECT user_id FROM dav_accounts`)
	if err != nil {
		close(y.done)
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			close(y.done)
			return err
		}
		y.LoginChanged(id)
	}
	go y.run(ctx)
	return rows.Err()
}

// Close stops the sync and waits for it.
func (y *Syncer) Close() {
	if y.stop != nil {
		y.stop()
		<-y.done
	}
}

// LoginChanged starts over with a new login.
func (y *Syncer) LoginChanged(userID int64) {
	y.mu.Lock()
	y.users[userID] = &userSync{status: Status{State: Syncing}, backoff: y.opts.MinBackoff}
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

// Now syncs a user at once, unless the server has refused the login.
func (y *Syncer) Now(userID int64) {
	y.mu.Lock()
	if u := y.users[userID]; u != nil && u.status.State != Stopped {
		u.next = time.Time{}
	}
	y.mu.Unlock()
	select {
	case y.poke <- struct{}{}:
	default:
	}
}

func (y *Syncer) wake(userID int64) {
	y.hub.Publish(userID, events.Event{Type: events.TypeCalendarStatus})
	y.hub.Publish(userID, events.Event{Type: events.TypeCalendarChanged})
	select {
	case y.poke <- struct{}{}:
	default:
	}
}

// Status returns the state, or nil for a user without a login.
func (y *Syncer) Status(userID int64) *Status {
	y.mu.Lock()
	defer y.mu.Unlock()
	if u := y.users[userID]; u != nil {
		status := u.status
		return &status
	}
	return nil
}

func (y *Syncer) run(ctx context.Context) {
	defer close(y.done)
	for ctx.Err() == nil {
		id, wait := y.due()
		if wait > 0 {
			select {
			case <-ctx.Done():
			case <-y.poke:
			case <-time.After(wait):
			}
			continue
		}
		y.syncUser(ctx, id)
	}
}

// due returns the user who waits the longest, or how long nobody needs a sync.
func (y *Syncer) due() (userID int64, wait time.Duration) {
	y.mu.Lock()
	defer y.mu.Unlock()
	var first *userSync
	for id, u := range y.users {
		if u.status.State != Stopped && (first == nil || u.next.Before(first.next)) {
			userID, first = id, u
		}
	}
	if first == nil {
		return 0, time.Hour
	}
	return userID, time.Until(first.next)
}

func (y *Syncer) syncUser(ctx context.Context, userID int64) {
	y.mu.Lock()
	u := y.users[userID]
	if u == nil {
		y.mu.Unlock()
		return
	}
	job := *u
	// Counts from the start, so that Now during the sync starts another one.
	u.next = time.Now().Add(y.opts.Poll)
	y.mu.Unlock()

	full := time.Since(job.lastFull) > y.opts.Full
	if full {
		job.homes = nil
	}
	var homes []string
	err := contain.Panics(func() (err error) {
		homes, err = y.sync(ctx, userID, job.homes, full)
		return err
	})
	if ctx.Err() != nil {
		return
	}

	y.mu.Lock()
	if y.users[userID] != u {
		y.mu.Unlock()
		return // another login
	}
	if errors.Is(err, ErrNoLogin) {
		delete(y.users, userID) // removed without telling, such as with the user
		y.mu.Unlock()
		return
	}
	log := slog.With("user", userID)
	if err == nil {
		u.homes, u.worked, u.refusals, u.backoff = homes, true, 0, y.opts.MinBackoff
		if full {
			u.lastFull = time.Now()
		}
		u.status = Status{State: Idle, LastSuccess: time.Now().UTC().Format(time.RFC3339)}
	} else {
		u.homes = nil // they may have moved
		message := "The calendars could not be loaded. The log of Scrinium has the details."
		var failed *dav.Error
		refused := errors.Is(err, ErrPasswordNeeded)
		if refused {
			message = "The stored password can't be read with the current key."
		} else if errors.As(err, &failed) {
			message = failed.Message
			if failed.Kind == dav.Login {
				u.refusals++
				refused = !u.worked || u.refusals >= maxRefusals
			}
		}
		u.status.LastError = message
		if refused {
			u.status.State = Stopped
			log.Warn("calendar sync stopped, the server refuses the login")
		} else {
			u.status.State = Retrying
			wait := u.backoff/2 + rand.N(u.backoff/2+1)
			u.next, u.backoff = time.Now().Add(wait), min(u.backoff*2, maxBackoff)
			log.Warn("calendar sync failed, will retry", "err", describe(err), "wait", wait.Round(time.Second))
		}
	}
	y.mu.Unlock()
	y.hub.Publish(userID, events.Event{Type: events.TypeCalendarStatus})
}

// describe adds the cause for the log. It contains addresses, never contents.
func describe(err error) string {
	var failed *dav.Error
	if errors.As(err, &failed) && failed.Err != nil {
		return failed.Message + " " + failed.Err.Error()
	}
	return err.Error()
}

// sync brings the copy of one user up to date.
func (y *Syncer) sync(ctx context.Context, userID int64, homes []string, full bool) (_ []string, err error) {
	client, sealed, err := y.store.client(ctx, userID)
	if err != nil {
		return nil, err
	}
	if len(homes) == 0 {
		if homes, err = client.Homes(ctx); err != nil {
			return nil, err
		}
	}
	list, err := client.Calendars(ctx, homes)
	if err != nil {
		return nil, err
	}
	changed := false
	if err := y.store.write(ctx, userID, sealed, func(tx *sql.Tx) (err error) {
		changed, err = replaceCalendars(ctx, tx, userID, list)
		return err
	}); err != nil {
		return nil, err
	}
	publish := func() { y.hub.Publish(userID, events.Event{Type: events.TypeCalendarChanged}) }
	if changed {
		publish()
	}

	stored, err := y.store.collections(ctx, userID)
	if err != nil {
		return nil, err
	}
	current := map[string]string{}
	for _, c := range list {
		current[c.Path] = c.SyncToken
	}
	var firstErr error
	for _, c := range stored {
		seen := current[c.path]
		if !full && seen != "" && seen == c.seenToken {
			continue
		}
		job := calendarSync{y.store, client, userID, sealed, c, seen, publish}
		if err := job.run(ctx, full); err != nil {
			var failed *dav.Error
			if errors.As(err, &failed) && failed.Kind == dav.Status && ctx.Err() == nil {
				// Something about this calendar. The others may still work.
				firstErr = cmp.Or(firstErr, err)
				continue
			}
			return nil, err
		}
	}
	return homes, firstErr
}

// calendarSync is one pass over one calendar.
type calendarSync struct {
	store   *Store
	client  *dav.Client
	userID  int64
	sealed  []byte
	c       collection
	seen    string // the token in the list of calendars
	publish func()
}

// run loads what changed. Everything is stored in batches, and the token only
// with the last one: after an interruption, the next pass finds the same
// changes again and skips the objects it already has.
func (j calendarSync) run(ctx context.Context, full bool) error {
	token := j.c.syncToken
	if full {
		token = ""
	}
	items, next, err := j.client.Changes(ctx, j.c.path, token)
	if token != "" && refusesRequest(err) {
		token = "" // too old, or the calendar was created anew
		items, next, err = j.client.Changes(ctx, j.c.path, token)
	}
	if refusesRequest(err) {
		// A server without sync tokens.
		items, err = j.client.List(ctx, j.c.path)
	}
	if err != nil {
		return err
	}

	stored, err := j.store.objects(ctx, j.c.id)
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
		batch := load[:min(batchSize, len(load))]
		load = load[len(batch):]
		found, err := j.load(ctx, batch, etags)
		if err != nil {
			return err
		}
		if err := j.store.write(ctx, j.userID, j.sealed, func(tx *sql.Tx) error {
			for _, item := range found {
				if item.Gone {
					if err := deleteObject(ctx, tx, j.c.id, item.Path); err != nil {
						return err
					}
				} else if err := putObject(ctx, tx, j.c.id, item); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
		j.publish()
	}
	if err := j.store.write(ctx, j.userID, j.sealed, func(tx *sql.Tx) error {
		for _, path := range gone {
			if err := deleteObject(ctx, tx, j.c.id, path); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `UPDATE dav_collections SET sync_token = ?, seen_token = ? WHERE id = ?`, next, j.seen, j.c.id)
		return err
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
func (j calendarSync) load(ctx context.Context, paths []string, etags map[string]string) ([]dav.Item, error) {
	found, err := j.client.Multiget(ctx, j.c.path, paths)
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

func deleteObject(ctx context.Context, tx *sql.Tx, collectionID int64, path string) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM dav_objects WHERE collection_id = ? AND path = ?`, collectionID, path)
	return err
}
