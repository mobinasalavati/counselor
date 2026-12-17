// Package txn runs a function inside one database transaction.
package txn

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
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

// RunReadOnly executes fn in a REPEATABLE READ, read-only transaction: one consistent snapshot, no row
// locks, and the database refuses any write fn attempts.
func RunReadOnly(ctx context.Context, pool *pgxpool.Pool, fn func(q *store.Queries) error) error {
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(store.New(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// RunWithLockTimeout is Run with SET LOCAL lock_timeout, so a background job gives up on a busy row
// (SQLSTATE 55P03) instead of queueing behind a request.
func RunWithLockTimeout(ctx context.Context, pool *pgxpool.Pool, timeout time.Duration, fn func(q *store.Queries) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, fmt.Sprintf("SET LOCAL lock_timeout = '%dms'", timeout.Milliseconds())); err != nil {
		return err
	}
	if err := fn(store.New(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
