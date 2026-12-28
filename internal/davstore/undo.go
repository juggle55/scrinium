package davstore

import (
	"cmp"
	"context"
	"crypto/rand"
	"maps"
	"net/http"
	"sync"
	"time"

	"github.com/juggle55/scrinium/internal/dav"
)

const (
	undoTime = 2 * time.Minute
	undoMax  = 5 // for each user, whosever it was
)

// deletedObject is what Undo needs. It is only kept in memory.
type deletedObject struct {
	userID int64 // who has deleted it
	owner  int64
	object Object // as it was before
	// left is the ETag of what is left, empty if there must be nothing.
	left string
	at   time.Time
}

// Keep remembers what was deleted for a short time. The result is for Undo.
func (d *Editor) Keep(owner int64, o Object, left string) string {
	return d.trash.add(deletedObject{userID: cmp.Or(d.by, owner), owner: owner, object: o, left: left})
}

// Deleted says whose something is that a user can bring back with Undo, and in which collection
// it was.
func (d *Editor) Deleted(userID int64, key string) (owner, collectionID int64, ok bool) {
	x, ok := d.trash.get(userID, key)
	return x.owner, x.object.CollectionID, ok
}

// Undo stores what was deleted again.
func (d *Editor) Undo(ctx context.Context, owner int64, key string) (id int64, err error) {
	back, ok := d.trash.get(cmp.Or(d.by, owner), key)
	if !ok || back.owner != owner {
		return 0, ErrUndoTooLate
	}
	s, err := d.Session(ctx, back.object.AccountID)
	if err != nil {
		return 0, err
	}
	o := back.object
	if err := s.put(o.CollectionID, o.Path, o.Data, back.left); dav.HasStatus(err, http.StatusPreconditionFailed) {
		return 0, ErrUndoTooLate // something else is there by now
	} else if err != nil {
		return 0, err
	}
	d.trash.remove(key)
	return s.saved(o.CollectionID, o.Path, o.Data)
}

// Forget drops what a user has deleted. Afterwards they cannot undo it.
func (d *Editor) Forget(userID int64) { d.trash.forget(userID) }

type trash struct {
	mu      sync.Mutex
	deleted map[string]deletedObject
}

func (t *trash) add(d deletedObject) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	d.at = time.Now()
	oldest, n := "", 0
	for key, other := range t.deleted {
		if time.Since(other.at) > undoTime {
			delete(t.deleted, key)
		} else if other.userID == d.userID {
			if n++; oldest == "" || other.at.Before(t.deleted[oldest].at) {
				oldest = key
			}
		}
	}
	if n >= undoMax {
		delete(t.deleted, oldest)
	}
	key := rand.Text()
	t.deleted[key] = d
	return key
}

func (t *trash) get(userID int64, key string) (deletedObject, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	d, ok := t.deleted[key]
	return d, ok && d.userID == userID && time.Since(d.at) <= undoTime
}

func (t *trash) remove(key string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.deleted, key)
}

func (t *trash) forget(userID int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	maps.DeleteFunc(t.deleted, func(_ string, d deletedObject) bool { return d.userID == userID || d.owner == userID })
}
