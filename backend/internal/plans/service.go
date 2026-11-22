// Package plans implements study plans, their status lifecycle and their tasks (spec §5, §9, §10).
// The database guarantees one active and one draft plan per student and no overlap of real plans;
// this package adds what no constraint can: status/activated_at/completed_at coupling, allowed
// transitions and "tasks are only edited while the plan is a draft".
//
// Lock order (shared with internal/reporting): student FOR SHARE -> plan (FOR SHARE for task edits and
// report upserts; FOR UPDATE for approve, cancel, update, delete and complete) -> daily_report row -> task
// row -> subject FOR SHARE. Approve with replace_active locks the draft and then the student's active plan,
// both FOR UPDATE, and completes the active plan (completeLocked) while holding both. Completion writes
// end_date, planned_end_date and the analysis rows under the plan's FOR UPDATE lock, so it adds no lock of
// its own; report upserts hold the plan FOR SHARE, so a completion waits for an in-flight report and counts
// it, and a report that arrives during a completion waits and then finds no active plan. The AI notes of a
// completed plan are written by Options.Notes after that transaction committed, so no plan lock is held while
// the provider is called. Every transaction is READ COMMITTED (txn.Run).
package plans

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"konkoor/internal/analytics"
	"konkoor/internal/domain"
	"konkoor/internal/store"
)

// MaxPlanDays bounds end_date - start_date + 1. It is a sanity limit, not a spec rule.
const MaxPlanDays = 366

// NotesWriter writes the AI notes of a plan's stored analysis (package insights). It reports nothing: a
// failure is stored as the analysis' ai_status 'failed'. It runs after the completion transaction committed.
type NotesWriter interface {
	WriteNotes(ctx context.Context, counselorID, planID int64)
}

// The ai_status of a generate-next call.
const (
	SuggestionOK      = "ok"      // the model's targets were applied (some tasks may still keep their own)
	SuggestionFailed  = "failed"  // the provider failed or answered unusably; every target was copied
	SuggestionSkipped = "skipped" // AI is off or there was nothing to size; every target was copied
)

// TargetSuggestions is the AI's answer for the next plan: the already clamped target per task id of the
// source plan (only tasks the model sized have an entry) and the status to report.
type TargetSuggestions struct {
	Targets map[int64]float64
	Status  string
}

// TargetSuggester sizes the next plan's tasks from the completed plan counselorID's planID (package
// insights). It is called with no transaction open; the error is for database failures only, a provider
// failure is Status SuggestionFailed.
type TargetSuggester interface {
	SuggestTargets(ctx context.Context, counselorID, planID int64) (TargetSuggestions, error)
}

// Options configures the plan service's clock and the trend knobs of the analysis it stores.
type Options struct {
	// Location decides which calendar date "today" is (Asia/Tehran in production). Required.
	Location *time.Location
	// Now is the clock; nil means time.Now. Tests inject a fixed one.
	Now func() time.Time
	// Trend holds TREND_MIN_ATTEMPTED and TREND_DELTA_THRESHOLD; the zero value means
	// analytics.DefaultTrendConfig.
	Trend analytics.TrendConfig
	// Notes writes the analysis notes after Complete committed. nil (AI disabled) stores 'skipped' and
	// writes no notes. Approve with replace_active never uses it.
	Notes NotesWriter
	// Suggester sizes the tasks of GenerateNext's draft. nil (AI disabled) copies every target and reports
	// ai_status 'skipped'.
	Suggester TargetSuggester
	// Logger receives the rare warnings the service cannot return as an error (it never gets prompts or
	// replies); nil means slog.Default().
	Logger *slog.Logger
}

type Service struct {
	log       *slog.Logger
	pool      *pgxpool.Pool
	q         *store.Queries
	loc       *time.Location
	now       func() time.Time
	trend     analytics.TrendConfig
	notes     NotesWriter
	suggester TargetSuggester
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
	logger := o.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{pool: pool, q: store.New(pool), loc: o.Location, now: now, trend: trend, notes: o.Notes, suggester: o.Suggester, log: logger}
}

// today is the current calendar date in the service's location as a UTC-midnight time.
func (s *Service) today() time.Time { return domain.TodayIn(s.now(), s.loc) }
