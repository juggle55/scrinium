package davstore

import (
	"context"
	"database/sql"
	"net/http"
	"time"

	"github.com/juggle55/scrinium/internal/dav"
)

// Bulk stores and deletes many objects. Meanwhile, the sync of this kind waits.
// The copy only learns about them with Flush.
type Bulk struct {
	s      *Session
	resume func()
}

// Bulk logs in for many changes. Close has to follow.
func (d *Editor) Bulk(ctx context.Context, userID int64) (*Bulk, error) {
	s, err := d.Session(ctx, userID)
	if err != nil {
		return nil, err
	}
	return &Bulk{s, d.sync.pause(userID, d.kind)}, nil
}

// LetSync gives the sync a chance during a long import, and waits until it is
// done, but not forever.
func (b *Bulk) LetSync(ctx context.Context, longest time.Duration) {
	b.resume()
	ctx, cancel := context.WithTimeout(ctx, longest)
	defer cancel()
	for !b.s.sync.Resting(b.s.userID, b.s.kind) && ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case <-time.After(50 * time.Millisecond):
		}
	}
	b.resume = b.s.sync.pause(b.s.userID, b.s.kind)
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
func (b *Bulk) Replace(path, etag, text string) error { return b.s.put(path, text, etag) }

// Remove deletes an object, if the server still has the version with this ETag.
func (b *Bulk) Remove(path, etag string) error { return b.s.remove(path, etag) }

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
		items, err := job.load(s.Ctx, batch, nil)
		if err != nil {
			return etags, err
		}
		if err := s.store.write(s.Ctx, s.userID, s.sealed, func(tx *sql.Tx) error {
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
	return s.store.write(s.Ctx, s.userID, s.sealed, func(tx *sql.Tx) error {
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
	ID, CollectionID int64
	Path, ETag       string
}

// Known returns everything of one kind that a user has, by UID.
func (s *Store) Known(ctx context.Context, userID int64, kind *Kind) (map[string][]Known, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT o.uid, o.id, o.collection_id, o.path, o.etag FROM dav_objects o
		JOIN dav_collections c ON c.id = o.collection_id WHERE c.user_id = ? AND c.kind = ? AND o.uid <> '' ORDER BY o.id`, userID, kind.Name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]Known{}
	for rows.Next() {
		var uid string
		var k Known
		if err := rows.Scan(&uid, &k.ID, &k.CollectionID, &k.Path, &k.ETag); err != nil {
			return nil, err
		}
		out[uid] = append(out[uid], k)
	}
	return out, rows.Err()
}

// Data returns the text of an object of the user, empty if it is gone.
func (s *Store) Data(ctx context.Context, userID, id int64) (data string, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT o.data FROM dav_objects o JOIN dav_collections c ON c.id = o.collection_id
		WHERE o.id = ? AND c.user_id = ?`, id, userID).Scan(&data)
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
		rows, err := s.db.QueryContext(ctx, `SELECT id, name, color FROM dav_collections WHERE user_id = ? AND kind = ? AND (? = 0 OR id = ?)
			ORDER BY name COLLATE NOCASE, id`, userID, kind.Name, id, id)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			n := Named{Kind: kind}
			if err := rows.Scan(&n.ID, &n.Name, &n.Color); err != nil {
				return nil, err
			}
			out = append(out, n)
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Each calls see with every object of a collection, a few at a time: whoever
// waits for the data may be slow, and must not hold up the database.
func (s *Store) Each(ctx context.Context, collectionID int64, see func(id int64, data string) error) error {
	type object struct {
		id   int64
		data string
	}
	for after := int64(0); ; {
		var batch []object
		if err := func() error {
			rows, err := s.db.QueryContext(ctx, `SELECT id, data FROM dav_objects WHERE collection_id = ? AND id > ? ORDER BY id LIMIT 50`, collectionID, after)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var o object
				if err := rows.Scan(&o.id, &o.data); err != nil {
					return err
				}
				batch = append(batch, o)
			}
			return rows.Err()
		}(); err != nil || len(batch) == 0 {
			return err
		}
		for _, o := range batch {
			if err := see(o.id, o.data); err != nil {
				return err
			}
			after = o.id
		}
	}
}
