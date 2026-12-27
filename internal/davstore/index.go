package davstore

import (
	"context"
	"database/sql"
	"log/slog"

	"github.com/juggle55/scrinium/internal/contain"
	"github.com/juggle55/scrinium/internal/davstore/queries"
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

// notIndexed is not in a .sql file, like the other queries with kind.Table: the
// table depends on the kind.
func (s *Store) notIndexed(ctx context.Context, kind *Kind, after int64) (ids []int64, err error) {
	query, args := `SELECT object_id FROM `+kind.Table+` AS i WHERE object_id > ? AND NOT EXISTS (`+kind.Indexed+`)`, []any{after}
	if kind.Unread != "" {
		query, args = query+` UNION SELECT object_id FROM (`+kind.Unread+`) WHERE object_id > ?`, append(args, after)
	}
	rows, err := s.db.QueryContext(ctx, query+` ORDER BY object_id LIMIT 500`, args...)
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
		o, err := queries.New(tx).ObjectToIndex(ctx, id)
		if err == sql.ErrNoRows {
			return nil // deleted meanwhile
		}
		if err != nil {
			return err
		}
		_, index, err := kind.Read(o.Data)
		if err != nil || index == nil {
			return err
		}
		if err := unlist(ctx, tx, kind, id); err != nil {
			return err
		}
		return index(ctx, tx, o.CollectionID, id)
	})
}
