// Package plans implements study plans, their status lifecycle and their tasks (spec §5, §9, §10).
// The database guarantees one active and one draft plan per student and no overlap of real plans;
// this package adds what no constraint can: status/activated_at/completed_at coupling, allowed
// transitions and "tasks are only edited while the plan is a draft".
package plans

import (
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"konkoor/internal/analytics"
	"konkoor/internal/domain"
	"konkoor/internal/store"
)

// MaxPlanDays bounds end_date - start_date + 1. It is a sanity limit, not a spec rule.
const MaxPlanDays = 366

// Options configures the plan service's clock and the trend knobs of the analysis it stores.
type Options struct {
	// Location decides which calendar date "today" is (Asia/Tehran in production). Required.
	Location *time.Location
	// Now is the clock; nil means time.Now. Tests inject a fixed one.
	Now func() time.Time
	// Trend holds TREND_MIN_ATTEMPTED and TREND_DELTA_THRESHOLD; the zero value means
	// analytics.DefaultTrendConfig.
	Trend analytics.TrendConfig
}

type Service struct {
	pool  *pgxpool.Pool
	q     *store.Queries
	loc   *time.Location
	now   func() time.Time
	trend analytics.TrendConfig
}

// New panics on a nil Location: a server must not start with a silently wrong "today".
func New(pool *pgxpool.Pool, o Options) *Service {
	if o.Location == nil {
		panic("plans: Options.Location is required")
	}
	now := o.Now
	if now == nil {
		now = time.Now
	}
	trend := o.Trend
	if trend == (analytics.TrendConfig{}) {
		trend = analytics.DefaultTrendConfig
	}
	return &Service{pool: pool, q: store.New(pool), loc: o.Location, now: now, trend: trend}
}

// today is the current calendar date in the service's location as a UTC-midnight time.
func (s *Service) today() time.Time { return domain.TodayIn(s.now(), s.loc) }
