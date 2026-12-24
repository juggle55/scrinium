package davstore

import (
	"context"
	"database/sql"
	"errors"

	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/db"
)

// Collection is a stored calendar or address book.
type Collection struct {
	ID                   int64
	Path                 string
	Name                 string
	ReadOnly             bool
	syncToken, seenToken string
}

func (s *Store) collections(ctx context.Context, userID int64, kind *Kind) ([]Collection, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, path, name, read_only, sync_token, seen_token FROM dav_collections
		WHERE user_id = ? AND kind = ? ORDER BY id`, userID, kind.Name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Collection
	for rows.Next() {
		var c Collection
		if err := rows.Scan(&c.ID, &c.Path, &c.Name, &c.ReadOnly, &c.syncToken, &c.seenToken); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// replaceCollections makes the stored collections equal to list. Those that stay
// keep their id and their objects.
func replaceCollections(ctx context.Context, tx *sql.Tx, userID int64, kind *Kind, list []dav.Collection) (changed bool, err error) {
	rows, err := tx.QueryContext(ctx, `SELECT path, name, color, read_only FROM dav_collections WHERE user_id = ? AND kind = ?`, userID, kind.Name)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	stored := map[string]dav.Collection{}
	for rows.Next() {
		var c dav.Collection
		if err := rows.Scan(&c.Path, &c.Name, &c.Color, &c.ReadOnly); err != nil {
			return false, err
		}
		stored[c.Path] = c
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	for _, c := range list {
		c.SyncToken = "" // belongs to the objects, see Syncer
		old, exists := stored[c.Path]
		delete(stored, c.Path)
		if exists && old == c {
			continue
		}
		changed = true
		if _, err := tx.ExecContext(ctx, `INSERT INTO dav_collections (user_id, kind, path, name, color, read_only) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT (user_id, path) DO UPDATE SET name = excluded.name, color = excluded.color, read_only = excluded.read_only`,
			userID, kind.Name, c.Path, c.Name, c.Color, c.ReadOnly); err != nil {
			return false, err
		}
	}
	for path := range stored {
		changed = true
		if _, err := tx.ExecContext(ctx, `DELETE FROM dav_collections WHERE user_id = ? AND path = ?`, userID, path); err != nil {
			return false, err
		}
	}
	return changed, nil
}

// SetHidden stores whether the user wants to see a collection. Only Scrinium
// knows this, not the server.
func (s *Store) SetHidden(ctx context.Context, userID int64, kind *Kind, id int64, hidden bool) error {
	found, err := db.Changed(s.db.ExecContext(ctx,
		`UPDATE dav_collections SET hidden = ? WHERE id = ? AND user_id = ? AND kind = ?`, hidden, id, userID, kind.Name))
	if err == nil && !found {
		return ErrNoCollection
	}
	return err
}

// Object is a stored object with everything that a change needs.
type Object struct {
	ID, CollectionID int64
	Path, ETag, Data string
	ReadOnly         bool
}

// Object returns one that lists show.
func (s *Store) Object(ctx context.Context, userID int64, kind *Kind, id int64) (o Object, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT o.id, o.collection_id, o.path, o.etag, o.data, c.read_only FROM `+kind.Table+` i JOIN dav_objects o ON o.id = i.object_id
		JOIN dav_collections c ON c.id = o.collection_id WHERE o.id = ? AND c.user_id = ?`, id, userID).
		Scan(&o.ID, &o.CollectionID, &o.Path, &o.ETag, &o.Data, &o.ReadOnly)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return o, err
}

// ObjectsByUID returns the ones with this UID that lists show, wherever they
// are. Those that can be changed come first.
func (s *Store) ObjectsByUID(ctx context.Context, userID int64, kind *Kind, uid string) (out []Object, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT o.id, o.collection_id, o.path, o.etag, o.data, c.read_only FROM dav_objects o
		JOIN `+kind.Table+` i ON i.object_id = o.id JOIN dav_collections c ON c.id = o.collection_id
		WHERE o.uid = ? AND c.user_id = ? AND c.kind = ? ORDER BY c.read_only, o.id`, uid, userID, kind.Name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var o Object
		if err := rows.Scan(&o.ID, &o.CollectionID, &o.Path, &o.ETag, &o.Data, &o.ReadOnly); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

type storedObject struct{ path, etag string }

// objects returns the paths and ETags in a collection by dav.PathKey.
func (s *Store) objects(ctx context.Context, collectionID int64) (map[string]storedObject, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT path, etag FROM dav_objects WHERE collection_id = ?`, collectionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]storedObject{}
	for rows.Next() {
		var o storedObject
		if err := rows.Scan(&o.path, &o.etag); err != nil {
			return nil, err
		}
		out[dav.PathKey(o.path)] = o
	}
	return out, rows.Err()
}

// putObject stores what the server sent, readable or not. An unreadable object
// is not loaded again until its ETag changes.
func putObject(ctx context.Context, tx *sql.Tx, kind *Kind, collectionID int64, item dav.Item) error {
	uid, index, unreadable := kind.Read(item.Data)
	var id int64
	err := tx.QueryRowContext(ctx, `INSERT INTO dav_objects (collection_id, path, etag, uid, data, unreadable) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (collection_id, path) DO UPDATE SET etag = excluded.etag, uid = excluded.uid, data = excluded.data, unreadable = excluded.unreadable
		RETURNING id`, collectionID, item.Path, item.ETag, uid, item.Data, unreadable != nil).Scan(&id)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM `+kind.Table+` WHERE object_id = ?`, id); err != nil {
		return err
	}
	if unreadable != nil || index == nil {
		return nil
	}
	return index(ctx, tx, collectionID, id)
}

func deleteObject(ctx context.Context, tx *sql.Tx, collectionID int64, path string) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM dav_objects WHERE collection_id = ? AND path = ?`, collectionID, path)
	return err
}
