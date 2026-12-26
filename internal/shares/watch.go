package shares

import (
	"context"
	"log/slog"
	"maps"
	"sync"
	"time"

	"github.com/juggle55/scrinium/internal/contain"
	"github.com/juggle55/scrinium/internal/events"
	mailsync "github.com/juggle55/scrinium/internal/mail/sync"
)

// Watcher tells owners and grantees when a share starts, changes or ends, whatever the reason: the
// owner, a folder that is gone from the mail server, or a connection that becomes read-only.
// It compares what everybody sees after something has changed anywhere.
//
// It also passes on to grantees what happens in the folders that they have: the workers only
// know the owner.
type Watcher struct {
	store *Store
	hub   *events.Hub
	poke  chan struct{}
	stop  context.CancelFunc
	done  sync.WaitGroup

	mu      sync.Mutex
	news    map[news]bool  // to be passed on
	broken  map[int64]bool // accounts whose owner has to do something
	altered map[int64]bool // accounts for which that has changed
}

// news is an event about a folder. Several about the same one are one.
type news struct {
	owner int64
	kind  events.Type
	where events.MailboxChanged
}

const (
	// watchPause is at least between two looks. A first sync reports many changes.
	watchPause = 300 * time.Millisecond
	// watchAnyway is for what the command line does, which is another process.
	watchAnyway = time.Minute
)

// Watch starts a Watcher. Close ends it. It has to start before the sync, whose news it
// passes on.
func Watch(store *Store, hub *events.Hub) *Watcher {
	ctx, cancel := context.WithCancel(context.Background())
	w := &Watcher{store: store, hub: hub, poke: make(chan struct{}, 1), stop: cancel, news: map[news]bool{}, broken: map[int64]bool{}, altered: map[int64]bool{}}
	known, err := w.look(ctx) // before anything can change
	if err != nil {
		slog.Error("cannot read the shares", "err", err)
	}
	hub.Listen(func(userID int64, e events.Event) {
		if e.Type == events.TypeSharesChanged || e.PassedOn {
			return // that is what comes from here
		}
		w.hear(userID, e)
		select {
		case w.poke <- struct{}{}:
		default: // it will look anyway
		}
	})
	w.done.Go(func() { w.run(ctx, known) })
	return w
}

// collections are the events about calendars and address books, with what they are about. They
// do not say which one.
var collections = map[events.Type]Kind{
	events.TypeCalendarChanged: Calendar, events.TypeCalendarStatus: Calendar,
	events.TypeContactsChanged: AddressBook, events.TypeContactsStatus: AddressBook,
}

// hear remembers what may have to be passed on. The hub waits for it.
func (w *Watcher) hear(userID int64, e events.Event) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if collections[e.Type] != "" {
		w.news[news{owner: userID, kind: e.Type}] = true
	}
	switch data := e.Data.(type) {
	case events.MailboxChanged:
		w.news[news{userID, e.Type, data}] = true
	case mailsync.Status:
		if broken := data.State == mailsync.Stopped; broken != w.broken[data.AccountID] {
			w.broken[data.AccountID] = broken
			w.altered[data.AccountID] = true
		}
	}
}

// keep puts back what could not be passed on, for the next look.
func (w *Watcher) keep(heard map[news]bool, altered map[int64]bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	maps.Copy(w.news, heard)
	maps.Copy(w.altered, altered)
}

func (w *Watcher) Close() {
	w.stop()
	w.done.Wait()
}

type seen struct {
	owner, grantee   int64
	looks            string
	account, mailbox int64 // 0 if it is something else, or all folders
	kind             Kind
}

// covers reports whether a grantee gets to see what an event is about.
func (s seen) covers(n news) bool {
	if kind := collections[n.kind]; kind != "" {
		return s.owner == n.owner && s.kind == kind
	}
	return s.owner == n.owner && s.account == n.where.AccountID && (s.mailbox == 0 || s.mailbox == n.where.MailboxID)
}

func (w *Watcher) look(ctx context.Context) (map[int64]seen, error) {
	rows, err := w.store.q.AsReceived(ctx)
	if err != nil {
		return nil, err
	}
	now := map[int64]seen{}
	for _, r := range rows {
		now[r.ID] = seen{r.OwnerID, r.GranteeID, r.Looks, r.AccountID, r.MailboxID, Kind(r.Kind)}
	}
	return now, nil
}

func (w *Watcher) run(ctx context.Context, known map[int64]seen) {
	ticker := time.NewTicker(watchAnyway)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-w.poke:
		case <-ticker.C:
		}
		err := contain.Panics(func() error {
			w.mu.Lock()
			heard, altered := w.news, w.altered
			w.news, w.altered = map[news]bool{}, map[int64]bool{}
			w.mu.Unlock()
			now, err := w.look(ctx)
			if err != nil {
				w.keep(heard, altered)
				return err
			}
			who := changed(known, now)
			for _, s := range now {
				if altered[s.account] {
					who[s.grantee] = true
				}
			}
			for user := range who {
				w.hub.Publish(user, events.Event{Type: events.TypeSharesChanged})
			}
			known = now
			w.passOn(heard, now)
			return nil
		})
		if err != nil && ctx.Err() == nil {
			slog.Error("cannot read the shares", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(watchPause):
		}
	}
}

func (w *Watcher) passOn(heard map[news]bool, shares map[int64]seen) {
	type letter struct {
		to int64
		news
	}
	sent := map[letter]bool{} // a folder can be shared alone and with its account
	for n := range heard {
		for _, s := range shares {
			if l := (letter{s.grantee, n}); s.covers(n) && !sent[l] {
				sent[l] = true
				e := events.Event{Type: n.kind, PassedOn: true}
				if collections[n.kind] == "" {
					e.Data = n.where
				}
				w.hub.Publish(s.grantee, e)
			}
		}
	}
}

// changed returns everyone for whom something is different.
func changed(before, now map[int64]seen) map[int64]bool {
	who := map[int64]bool{}
	for id, s := range before {
		if now[id] != s {
			who[s.owner], who[s.grantee] = true, true
		}
	}
	for id, s := range now {
		if before[id] != s {
			who[s.owner], who[s.grantee] = true, true
		}
	}
	return who
}
