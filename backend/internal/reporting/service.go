// Package reporting implements the student-facing daily report: a student reads the tasks of their own
// active plan for a date and records what they did (spec §11). Every operation is scoped to the
// authenticated student; no counselor id is involved.
//
// Lock order (every writer in this package follows it): student row FOR SHARE -> plan -> daily_report
// row -> task rows (taken by the task_progress trigger) -> subject. The report row is locked after the
// plan and before any task_progress write, and nothing here takes a task lock and then a report row,
// so there is no cycle with plans.UpdateTask, which locks plan -> task -> subject.
package reporting

import (
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"konkoor/internal/store"
)

// Options configures the reporting window and clock.
type Options struct {
	// Location decides which calendar date "today" is (Asia/Tehran in production). Required.
	Location *time.Location
	// BackfillDays is how many days before today a report may still be written. Must be >= 1.
	BackfillDays int
	// Now is the clock; nil means time.Now. Tests inject a fixed one.
	Now func() time.Time
}

type Service struct {
	pool     *pgxpool.Pool
	q        *store.Queries
	loc      *time.Location
	backfill int
	now      func() time.Time
}

// New panics on a nil Location or BackfillDays < 1: both are programmer/config errors that must not
// start a server with a silently wrong reporting window.
func New(pool *pgxpool.Pool, o Options) *Service {
	if o.Location == nil {
		panic("reporting: Options.Location is required")
	}
	if o.BackfillDays < 1 {
		panic("reporting: Options.BackfillDays must be at least 1")
	}
	now := o.Now
	if now == nil {
		now = time.Now
	}
	return &Service{pool: pool, q: store.New(pool), loc: o.Location, backfill: o.BackfillDays, now: now}
}

// today is the current calendar date in the service's location as a UTC-midnight time.
func (s *Service) today() time.Time { return tehranToday(s.now(), s.loc) }
