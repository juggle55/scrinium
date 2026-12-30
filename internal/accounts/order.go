package accounts

import (
	"context"
	"database/sql"
	"slices"

	"github.com/juggle55/scrinium/internal/accounts/queries"
	"github.com/juggle55/scrinium/internal/db"
)

// Sort puts the accounts of a user into this order. Those that are not in it come after it, as they were:
// another browser may have added them meanwhile. The first one that can send is also the one to write from.
func (s *Store) Sort(ctx context.Context, userID int64, order []int64) error {
	return db.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		q := s.q.WithTx(tx)
		all, err := q.AccountOrder(ctx, userID)
		if err != nil {
			return err
		}
		next := make([]int64, 0, len(all))
		for _, id := range slices.Concat(order, all) {
			if !slices.Contains(all, id) {
				return ErrNotFound
			}
			if !slices.Contains(next, id) {
				next = append(next, id)
			}
		}
		for i, id := range next {
			if err := q.SetPosition(ctx, queries.SetPositionParams{Position: int64(i + 1), ID: id, UserID: userID}); err != nil {
				return err
			}
		}
		return nil
	})
}
