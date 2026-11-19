// Package plans implements study plans, their status lifecycle and their tasks (spec §5, §9, §10).
// The database guarantees one active and one draft plan per student and no overlap of real plans;
// this package adds what no constraint can: status/activated_at/completed_at coupling, allowed
// transitions and "tasks are only edited while the plan is a draft".
package plans

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"konkoor/internal/store"
)

// MaxPlanDays bounds end_date - start_date + 1. It is a sanity limit, not a spec rule.
const MaxPlanDays = 366

type Service struct {
	pool *pgxpool.Pool
	q    *store.Queries
}

func New(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, q: store.New(pool)}
}
