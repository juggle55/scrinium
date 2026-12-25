package shares

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/juggle55/scrinium/internal/contain"
	"github.com/juggle55/scrinium/internal/events"
)

// Watcher tells owners and grantees when a share starts, changes or ends, whatever the reason: the
// owner, a folder that is gone from the mail server, or a connection that becomes read-only.
// It compares what everybody sees after something has changed anywhere.
type Watcher struct {
	store *Store
	hub   *events.Hub
	poke  chan struct{}
	stop  context.CancelFunc
	done  sync.WaitGroup
}

const (
	// watchPause is at least between two looks. A first sync reports many changes.
	watchPause = 300 * time.Millisecond
	// watchAnyway is for what the command line does, which is another process.
	watchAnyway = time.Minute
)

// Watch starts a Watcher. Close ends it.
func Watch(store *Store, hub *events.Hub) *Watcher {
	ctx, cancel := context.WithCancel(context.Background())
	w := &Watcher{store: store, hub: hub, poke: make(chan struct{}, 1), stop: cancel}
	known, err := w.look(ctx) // before anything can change
	if err != nil {
		slog.Error("cannot read the shares", "err", err)
	}
	hub.Listen(func(_ int64, e events.Event) {
		if e.Type == events.TypeSharesChanged {
			return // that is what comes from here
		}
		select {
		case w.poke <- struct{}{}:
		default: // it will look anyway
		}
	})
	w.done.Go(func() { w.run(ctx, known) })
	return w
}

func (w *Watcher) Close() {
	w.stop()
	w.done.Wait()
}

type seen struct {
	owner, grantee int64
	looks          string
}

func (w *Watcher) look(ctx context.Context) (map[int64]seen, error) {
	rows, err := w.store.q.AsReceived(ctx)
	if err != nil {
		return nil, err
	}
	now := map[int64]seen{}
	for _, r := range rows {
		now[r.ID] = seen{r.OwnerID, r.GranteeID, r.Looks}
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
			now, err := w.look(ctx)
			if err != nil {
				return err
			}
			for user := range changed(known, now) {
				w.hub.Publish(user, events.Event{Type: events.TypeSharesChanged})
			}
			known = now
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
