package davstore

import (
	"context"
	"database/sql"
	"log/slog"

	"github.com/juggle55/scrinium/internal/contain"
	"github.com/juggle55/scrinium/internal/db"
)

// index brings objects into the index that were stored before it existed. It
// works in small steps, because everyone else waits for the database
// meanwhile, and goes on where it was after a restart.
func (s *Store) index(ctx context.Context, kind *Kind) error {
	for last := int64(0); ; {
		ids, err := s.notIndexed(ctx, kind, last)
		if err != nil || len(ids) == 0 {
			return err
		}
		for _, id := range ids {
			last = id
			err := contain.Panics(func() error { return s.indexObject(ctx, kind, id) })
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil { // the others can still be found
				slog.Error("cannot index an object for searching", "id", id, "err", err)
			}
		}
	}
}

func (s *Store) notIndexed(ctx context.Context, kind *Kind, after int64) (ids []int64, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT object_id FROM `+kind.Table+` AS i WHERE object_id > ? AND NOT EXISTS (`+kind.Indexed+`) ORDER BY object_id LIMIT 500`, after)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) indexObject(ctx context.Context, kind *Kind, id int64) error {
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		var collectionID int64
		var data string
		err := tx.QueryRowContext(ctx, `SELECT collection_id, data FROM dav_objects WHERE id = ? AND NOT unreadable`, id).Scan(&collectionID, &data)
		if err == sql.ErrNoRows {
			return nil // deleted meanwhile
		}
		if err != nil {
			return err
		}
		_, index, err := kind.Read(data)
		if err != nil || index == nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+kind.Table+` WHERE object_id = ?`, id); err != nil {
			return err
		}
		return index(ctx, tx, collectionID, id)
	})
}
