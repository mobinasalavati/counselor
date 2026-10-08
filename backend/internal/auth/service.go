// Package auth implements counselor and student authentication (spec §7): password and
// PIN verification, opaque database-backed sessions, and PIN lockout. HTTP concerns
// (cookies, status codes, rate limits) live in package httpapi.
package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"konkoor/internal/store"
)

const (
	DefaultBcryptCost = 12 // spec §7-1
	SessionTTL        = 30 * 24 * time.Hour

	uniqueViolation = "23505"
)

var (
	ErrInvalidCredentials = errors.New("auth: invalid credentials")
	ErrNoSession          = errors.New("auth: no valid session")
	ErrNotFound           = errors.New("auth: not found")
	ErrInvalidInput       = errors.New("auth: invalid input")
	ErrEmailTaken         = errors.New("auth: email already registered")
)

type Options struct {
	BcryptCost int // 0 means DefaultBcryptCost; tests pass bcrypt.MinCost
}

type Service struct {
	pool *pgxpool.Pool
	q    *store.Queries
	cost int
	// dummyHash is compared against when the account/token does not exist, so unknown
	// and known identities take the same time (no user enumeration by timing). It uses the
	// current cost; real hashes keep the cost they were created with.
	dummyHash string
}

func New(pool *pgxpool.Pool, opts Options) (*Service, error) {
	cost := opts.BcryptCost
	if cost == 0 {
		cost = DefaultBcryptCost
	}
	dummy, err := hashSecret("not-a-real-secret", cost)
	if err != nil {
		return nil, fmt.Errorf("auth: create dummy hash: %w", err)
	}
	return &Service{pool: pool, q: store.New(pool), cost: cost, dummyHash: dummy}, nil
}

// inTx runs fn in one transaction, rolling back on error.
func (s *Service) inTx(ctx context.Context, fn func(q *store.Queries) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op after Commit
	if err := fn(s.q.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
