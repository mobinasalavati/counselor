// Package txn runs a function inside one database transaction.
package txn

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"konkoor/internal/store"
)

// Run executes fn with queries bound to a new transaction: commit when fn returns nil, otherwise roll back.
// The rollback after a successful commit is a no-op.
func Run(ctx context.Context, pool *pgxpool.Pool, fn func(q *store.Queries) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(store.New(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
