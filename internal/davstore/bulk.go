package davstore

import (
	"context"
	"database/sql"
	"net/http"
	"time"

	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/davstore/queries"
)

// Bulk stores and deletes many objects. Meanwhile, the sync of this kind waits.
// The copy only learns about them with Flush.
type Bulk struct {
	s      *Session
	resume func()
}

// Bulk logs in for many changes in one account. Close has to follow.
func (d *Editor) Bulk(ctx context.Context, accountID int64) (*Bulk, error) {
	s, err := d.Session(ctx, accountID)
	if err != nil {
		return nil, err
	}
	return &Bulk{s, d.sync.pause(accountID, d.kind)}, nil
}

// LetSync gives the sync a chance during a long import, and waits until it is
// done, but not forever.
func (b *Bulk) LetSync(ctx context.Context, longest time.Duration) {
	b.resume()
	ctx, cancel := context.WithTimeout(ctx, longest)
	defer cancel()
	for !b.s.sync.Resting(b.s.accountID, b.s.kind) && ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case <-time.After(50 * time.Millisecond):
		}
	}
	b.resume = b.s.sync.pause(b.s.accountID, b.s.kind)
}

// Close starts the sync again.
func (b *Bulk) Close() { b.resume() }

// Changed tells the browsers of the user about what was flushed.
func (b *Bulk) Changed() { b.s.sync.changed(b.s.userID, b.s.kind) }

// Add stores a new object and returns its path. IsTaken tells whether an error
// means that there is one already.
func (b *Bulk) Add(to Collection, uid, text string) (path string, err error) {
	return b.s.putNew(to, uid, text)
}

// IsTaken reports whether the server has refused a new object because it has
// the path or the UID already. Radicale answers with 409 for both.
func IsTaken(err error) bool {
	return dav.HasStatus(err, http.StatusConflict) || dav.HasStatus(err, http.StatusPreconditionFailed)
}

// IsOutdated reports whether the server has refused a change because it has
// another version by now, or none.
func IsOutdated(err error) bool {
	return dav.HasStatus(err, http.StatusPreconditionFailed) || dav.IsGone(err)
}

// Replace stores another version of an object, if the server still has the one
// with this ETag.
func (b *Bulk) Replace(in Collection, path, etag, text string) error {
	return b.s.put(in.ID, path, text, etag)
}

// Remove deletes an object, if the server still has the version with this ETag.
func (b *Bulk) Remove(in Collection, path, etag string) error { return b.s.remove(in.ID, path, etag) }

// Get loads an object from the server.
func (b *Bulk) Get(path string) (data, etag string, err error) {
	ctx, cancel := context.WithTimeout(b.s.Ctx, lookTimeout)
	defer cancel()
	raw, etag, err := b.s.Client.Get(ctx, path)
	return string(raw), etag, err
}

// Flush loads objects of one collection into the copy, as the server has them
// now, and returns their ETags by path.
func (b *Bulk) Flush(collection Collection, paths []string) (etags map[string]string, err error) {
	etags = map[string]string{}
	s := b.s
	job := collectionSync{store: s.store, client: s.Client, kind: s.kind, c: collection}
	for len(paths) > 0 {
		batch := paths[:min(s.kind.BatchSize, len(paths))]
		paths = paths[len(batch):]
		items, _, err := job.load(s.Ctx, batch, nil)
		if err != nil {
			return etags, err
		}
		if err := s.store.write(s.Ctx, s.login, func(tx *sql.Tx) error {
			for _, item := range items {
				var err error
				switch {
				case item.Gone:
					err = deleteObject(s.Ctx, tx, collection.ID, item.Path)
				case item.Data != "" && item.ETag != "": // the next sync loads the others
					err = putObject(s.Ctx, tx, s.kind, collection.ID, item)
				}
				if err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return etags, err
		}
		for _, item := range items {
			etags[item.Path] = item.ETag
		}
	}
	return etags, nil
}

// Forget removes objects from the copy that were deleted.
func (b *Bulk) Forget(collectionID int64, paths []string) error {
	s := b.s
	return s.store.write(s.Ctx, s.login, func(tx *sql.Tx) error {
		for _, path := range paths {
			if err := deleteObject(s.Ctx, tx, collectionID, path); err != nil {
				return err
			}
		}
		return nil
	})
}

// RemoveIfEmpty deletes a collection without anything in it.
func (b *Bulk) RemoveIfEmpty(ctx context.Context, c Collection) error {
	list, err := b.s.Client.List(b.s.Ctx, c.Path)
	if err != nil || len(list) > 0 {
		return err
	}
	return b.s.DeleteCollection(ctx, b.s.userID, c.ID, c.Name)
}

// Known is an object in the copy, without its data.
type Known struct {
	ID, CollectionID, AccountID int64
	Path, ETag                  string
}

// Known returns everything of one kind that a user has, by UID.
func (s *Store) Known(ctx context.Context, userID int64, kind *Kind) (map[string][]Known, error) {
	rows, err := s.q.KnownObjects(ctx, queries.KnownObjectsParams{UserID: userID, Kind: kind.Name})
	if err != nil {
		return nil, err
	}
	out := map[string][]Known{}
	for _, o := range rows {
		out[o.UID] = append(out[o.UID], Known{ID: o.ID, CollectionID: o.CollectionID, AccountID: o.AccountID, Path: o.Path, ETag: o.Etag})
	}
	return out, nil
}

// Data returns the text of an object of the user, empty if it is gone.
func (s *Store) Data(ctx context.Context, userID, id int64) (data string, err error) {
	data, err = s.q.ObjectData(ctx, queries.ObjectDataParams{ID: id, UserID: userID})
	if err == sql.ErrNoRows {
		err = nil
	}
	return data, err
}

// Named is a collection as an export shows it.
type Named struct {
	ID          int64
	Kind        *Kind
	Name, Color string
}

// Named returns the collections of a user, or only the one of this kind with
// an id.
func (s *Store) Named(ctx context.Context, userID int64, only *Kind, id int64) (out []Named, err error) {
	for _, kind := range s.kinds {
		if only != nil && kind != only {
			continue
		}
		rows, err := s.q.CollectionNames(ctx, queries.CollectionNamesParams{UserID: userID, Kind: kind.Name, ID: id})
		if err != nil {
			return nil, err
		}
		for _, c := range rows {
			out = append(out, Named{ID: c.ID, Kind: kind, Name: c.Name, Color: c.Color})
		}
	}
	return out, nil
}

// Each calls see with every object of a collection, a few at a time: whoever
// waits for the data may be slow, and must not hold up the database.
func (s *Store) Each(ctx context.Context, collectionID int64, see func(id int64, data string) error) error {
	for after := int64(0); ; {
		batch, err := s.q.ObjectsAfter(ctx, queries.ObjectsAfterParams{CollectionID: collectionID, After: after})
		if err != nil || len(batch) == 0 {
			return err
		}
		for _, o := range batch {
			if err := see(o.ID, o.Data); err != nil {
				return err
			}
			after = o.ID
		}
	}
}
