package davstore

import (
	"context"
	"database/sql"
	"slices"

	"github.com/juggle55/scrinium/internal/dav"
	"github.com/juggle55/scrinium/internal/davstore/queries"
	"github.com/juggle55/scrinium/internal/db"
)

// This file is about collections that do not come from the server, but from an address of
// their own. They are always read-only, and the Syncer does not know them. What loads them
// is package feeds.

// AddSubscribed creates an empty collection. more stores what else belongs to it. The user
// needs no login for it.
func (s *Store) AddSubscribed(ctx context.Context, userID int64, kind *Kind, name, color string, more func(tx *sql.Tx, id int64) error) (id int64, err error) {
	err = db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		if err := q.AddWithoutLogin(ctx, userID); err != nil {
			return err
		}
		if id, err = q.AddSubscribed(ctx, queries.AddSubscribedParams{UserID: userID, Kind: kind.Name, Path: "address:" + NewUID(), Name: name, Color: color}); err != nil {
			return err
		}
		return more(tx, id)
	})
	return id, err
}

// ChangeSubscribed changes how a collection looks, only in Scrinium. Nil stays as it is.
func (s *Store) ChangeSubscribed(ctx context.Context, userID, id int64, name, color *string) error {
	text := func(s *string) sql.NullString {
		if s == nil {
			return sql.NullString{}
		}
		return sql.NullString{String: *s, Valid: true}
	}
	found, err := s.q.ChangeSubscribed(ctx, queries.ChangeSubscribedParams{Name: text(name), Color: text(color), ID: id, UserID: userID})
	if err == nil && found == 0 {
		err = ErrNoCollection
	}
	return err
}

// RemoveSubscribed forgets a collection and everything in it.
func (s *Store) RemoveSubscribed(ctx context.Context, userID, id int64) error {
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		found, err := q.DeleteSubscribed(ctx, queries.DeleteSubscribedParams{ID: id, UserID: userID})
		if err == nil && found == 0 {
			err = ErrNoCollection
		}
		if err != nil {
			return err
		}
		return q.DeleteUnused(ctx, userID)
	})
}

// StoreSubscribed makes a collection equal to items. Those whose ETag is the same stay as they
// are, with their ids. It works in steps, because everyone else waits for the database
// meanwhile.
func (s *Store) StoreSubscribed(ctx context.Context, kind *Kind, id int64, items []dav.Item) (changed bool, err error) {
	stored, err := s.objects(ctx, id)
	if err != nil {
		return false, err
	}
	var todo []dav.Item
	for _, item := range items {
		key := dav.PathKey(item.Path)
		if old, exists := stored[key]; !exists || old.etag != item.ETag {
			todo = append(todo, item)
		}
		delete(stored, key)
	}
	for _, old := range stored {
		todo = append(todo, dav.Item{Path: old.path, Gone: true})
	}
	for batch := range slices.Chunk(todo, 200) {
		if err := db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
			for _, item := range batch {
				var err error
				if item.Gone {
					err = deleteObject(ctx, tx, id, item.Path)
				} else {
					err = putObject(ctx, tx, kind, id, item)
				}
				if err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return changed, err
		}
		changed = true
	}
	return changed, nil
}
