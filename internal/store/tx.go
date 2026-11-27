package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"

	"guanka/internal/store/storedb"
)

// InTx runs fn in one transaction on pool. A nil error commits. Any other
// error rolls the transaction back and is returned, including a failed
// rollback wrapped around the original error. A panic rolls back and then
// continues to panic. A failed commit is returned.
func InTx(ctx context.Context, pool *pgxpool.Pool, fn func(q *storedb.Queries) error) (err error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback(ctx)
			panic(p)
		}
	}()
	if err = fn(storedb.New(tx)); err != nil {
		if rerr := tx.Rollback(ctx); rerr != nil {
			return fmt.Errorf("%w (rollback: %v)", err, rerr)
		}
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	return nil
}
