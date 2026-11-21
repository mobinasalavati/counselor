package analytics

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"konkoor/internal/domain"
	"konkoor/internal/store"
)

// Options configures the read service's clock and the trend knobs used when an analysis is computed on
// the fly.
type Options struct {
	// Location decides which calendar date "today" is (Asia/Tehran in production). Required.
	Location *time.Location
	// Now is the clock; nil means time.Now. Tests inject a fixed one.
	Now func() time.Time
	// Trend holds TREND_MIN_ATTEMPTED and TREND_DELTA_THRESHOLD; the zero value means DefaultTrendConfig.
	Trend TrendConfig
}

// Service is the counselor-facing read side of the analytics: the dashboard, a plan's analysis and a
// subject's history. It only reads; the analysis rows are written by the plan completion routine. Every
// query carries the counselor ownership predicate, so another counselor's data is domain.ErrNotFound.
type Service struct {
	q     *store.Queries
	loc   *time.Location
	now   func() time.Time
	trend TrendConfig
}

// New panics on a nil Location: a server must not start with a silently wrong "today".
func New(pool *pgxpool.Pool, o Options) *Service {
	if o.Location == nil {
		panic("analytics: Options.Location is required")
	}
	now := o.Now
	if now == nil {
		now = time.Now
	}
	trend := o.Trend
	if trend == (TrendConfig{}) {
		trend = DefaultTrendConfig
	}
	return &Service{q: store.New(pool), loc: o.Location, now: now, trend: trend}
}

// today is the current calendar date in the service's location as a UTC-midnight time.
func (s *Service) today() time.Time { return domain.TodayIn(s.now(), s.loc) }

// Analysis returns the analysis of a completed plan of the counselor: the stored one, or, for a completed
// plan that has none (it was closed by the replace_active path), one computed from the raw data with
// Stored false. A plan that is not completed is ErrPlanNotCompleted carrying its status; a plan that is
// not the counselor's is domain.ErrNotFound.
func (s *Service) Analysis(ctx context.Context, counselorID, planID int64) (PlanAnalysis, error) {
	p, err := s.q.GetPlanForCounselor(ctx, store.GetPlanForCounselorParams{ID: planID, CounselorID: counselorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return PlanAnalysis{}, domain.ErrNotFound
	}
	if err != nil {
		return PlanAnalysis{}, err
	}
	if p.Status != "completed" {
		return PlanAnalysis{}, ErrPlanNotCompleted.With(map[string]any{"status": p.Status})
	}

	stored, ok, err := LoadStored(ctx, s.q, counselorID, planID)
	if err != nil || ok {
		return stored, err
	}
	ref := PlanRef{ID: p.ID, StudentID: p.StudentID, Start: p.StartDate.Time, End: p.EndDate.Time, Status: p.Status}
	if p.PlannedEndDate.Valid {
		planned := p.PlannedEndDate.Time
		ref.PlannedEnd = &planned
	}
	return Compute(ctx, s.q, counselorID, ref, s.trend)
}
