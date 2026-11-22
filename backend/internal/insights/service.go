// Package insights is the AI side of a completed plan's analysis: it builds the anonymous prompt context
// from the stored numbers and the student's notes (context.go) and writes or regenerates the analysis notes
// (notes.go). The numbers always come from Go; the model only words them. No database transaction is open
// while the provider is called, a failed generation is stored as ai_status 'failed' and never touches the
// numbers, and prompts and replies are never logged.
package insights

import (
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"konkoor/internal/ai"
	"konkoor/internal/analytics"
	"konkoor/internal/domain"
	"konkoor/internal/ratelimit"
	"konkoor/internal/store"
)

// Options configures the service.
type Options struct {
	// Generator calls the provider; nil means AI is disabled (Enabled is false and every generation
	// answers ai.ErrNotConfigured).
	Generator *ai.Generator
	// Location decides which calendar date "today" is (Asia/Tehran in production). Required.
	Location *time.Location
	// Now is the clock; nil means time.Now. Tests inject a fixed one.
	Now func() time.Time
	// Trend holds the trend knobs used when an analysis has to be computed on the fly; the zero value
	// means analytics.DefaultTrendConfig.
	Trend analytics.TrendConfig
	// Logger receives the generation failures that cannot be answered to anyone; nil means slog.Default.
	Logger *slog.Logger
	// CopyBudget limits the provider calls of CopyMessage per counselor (keyed by counselor id); nil means
	// unlimited. When it is used up the message is built from the template, never refused.
	CopyBudget *ratelimit.Limiter
}

// Service builds prompt contexts and writes AI notes for completed plans. Every query carries the counselor
// ownership predicate, so another counselor's plan is domain.ErrNotFound.
type Service struct {
	pool       *pgxpool.Pool
	q          *store.Queries
	gen        *ai.Generator
	analytics  *analytics.Service
	loc        *time.Location
	now        func() time.Time
	logger     *slog.Logger
	copyBudget *ratelimit.Limiter
}

// New panics on a nil Location: a server must not start with a silently wrong "today".
func New(pool *pgxpool.Pool, o Options) *Service {
	if o.Location == nil {
		panic("insights: Options.Location is required")
	}
	now := o.Now
	if now == nil {
		now = time.Now
	}
	logger := o.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		pool:       pool,
		q:          store.New(pool),
		gen:        o.Generator,
		analytics:  analytics.New(pool, analytics.Options{Location: o.Location, Now: now, Trend: o.Trend}),
		loc:        o.Location,
		now:        now,
		logger:     logger,
		copyBudget: o.CopyBudget,
	}
}

// Enabled reports whether a provider is configured.
func (s *Service) Enabled() bool { return s.gen != nil }

// today is the current calendar date in the service's location as a UTC-midnight time.
func (s *Service) today() time.Time { return domain.TodayIn(s.now(), s.loc) }
