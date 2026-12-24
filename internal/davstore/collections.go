package davstore

import (
	"context"
	"database/sql"
	"errors"

	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/davstore/queries"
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
	rows, err := s.q.Collections(ctx, queries.CollectionsParams{UserID: userID, Kind: kind.Name})
	var out []Collection
	for _, c := range rows {
		out = append(out, Collection{ID: c.ID, Path: c.Path, Name: c.Name, ReadOnly: c.ReadOnly, syncToken: c.SyncToken, seenToken: c.SeenToken})
	}
	return out, err
}

// replaceCollections makes the stored collections equal to list. Those that stay
// keep their id and their objects.
func replaceCollections(ctx context.Context, tx *sql.Tx, userID int64, kind *Kind, list []dav.Collection) (changed bool, err error) {
	q := queries.New(tx)
	rows, err := q.CollectionsAsListed(ctx, queries.CollectionsAsListedParams{UserID: userID, Kind: kind.Name})
	if err != nil {
		return false, err
	}
	stored := map[string]dav.Collection{}
	for _, c := range rows {
		stored[c.Path] = dav.Collection{Path: c.Path, Name: c.Name, Color: c.Color, ReadOnly: c.ReadOnly}
	}
	for _, c := range list {
		c.SyncToken = "" // belongs to the objects, see Syncer
		old, exists := stored[c.Path]
		delete(stored, c.Path)
		if exists && old == c {
			continue
		}
		changed = true
		if err := q.PutCollection(ctx, queries.PutCollectionParams{
			UserID: userID, Kind: kind.Name, Path: c.Path, Name: c.Name, Color: c.Color, ReadOnly: c.ReadOnly,
		}); err != nil {
			return false, err
		}
	}
	for path := range stored {
		changed = true
		if err := q.DeleteCollection(ctx, queries.DeleteCollectionParams{UserID: userID, Path: path}); err != nil {
			return false, err
		}
	}
	return changed, nil
}

// SetHidden stores whether the user wants to see a collection. Only Scrinium
// knows this, not the server.
func (s *Store) SetHidden(ctx context.Context, userID int64, kind *Kind, id int64, hidden bool) error {
	found, err := s.q.SetHidden(ctx, queries.SetHiddenParams{Hidden: hidden, ID: id, UserID: userID, Kind: kind.Name})
	if err == nil && found == 0 {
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
	// Not in a .sql file, see notIndexed.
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
	// Not in a .sql file, see notIndexed.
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
	rows, err := s.q.ObjectVersions(ctx, collectionID)
	if err != nil {
		return nil, err
	}
	out := map[string]storedObject{}
	for _, o := range rows {
		out[dav.PathKey(o.Path)] = storedObject{path: o.Path, etag: o.Etag}
	}
	return out, nil
}

// putObject stores what the server sent, readable or not. An unreadable object
// is not loaded again until its ETag changes.
func putObject(ctx context.Context, tx *sql.Tx, kind *Kind, collectionID int64, item dav.Item) error {
	uid, index, unreadable := kind.Read(item.Data)
	id, err := queries.New(tx).PutObject(ctx, queries.PutObjectParams{
		CollectionID: collectionID, Path: item.Path, Etag: item.ETag, UID: uid, Data: item.Data, Unreadable: unreadable != nil,
	})
	if err != nil {
		return err
	}
	if err := unlist(ctx, tx, kind, id); err != nil {
		return err
	}
	if unreadable != nil || index == nil {
		return nil
	}
	return index(ctx, tx, collectionID, id)
}

// unlist deletes what lists and searches know about an object.
func unlist(ctx context.Context, tx *sql.Tx, kind *Kind, id int64) error {
	// Not in a .sql file, see notIndexed.
	_, err := tx.ExecContext(ctx, `DELETE FROM `+kind.Table+` WHERE object_id = ?`, id)
	return err
}

func deleteObject(ctx context.Context, tx *sql.Tx, collectionID int64, path string) error {
	return queries.New(tx).DeleteObject(ctx, queries.DeleteObjectParams{CollectionID: collectionID, Path: path})
}
