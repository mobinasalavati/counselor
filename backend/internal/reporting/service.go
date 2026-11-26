// Package reporting implements the student-facing daily report: a student reads the tasks of their own
// active plan for a date and records what they did (spec §11). Every operation is scoped to the
// authenticated student; no counselor id is involved.
//
// Lock order (every writer in this package follows it): student row FOR SHARE -> plan -> daily_report
// row -> task rows (taken by the task_progress trigger). The report row is locked after the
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
	// CutoffHour (0..23) is the Tehran hour at which yesterday's report closes; 0 means only today.
	CutoffHour int
	// Now is the clock; nil means time.Now. Tests inject a fixed one.
	Now func() time.Time
}

type Service struct {
	pool   *pgxpool.Pool
	q      *store.Queries
	loc    *time.Location
	cutoff int
	now    func() time.Time
}

// New panics on a nil Location or a CutoffHour outside 0..23: both are programmer/config errors that must not
// start a server with a silently wrong reporting window.
func New(pool *pgxpool.Pool, o Options) *Service {
	if o.Location == nil {
		panic("reporting: Options.Location is required")
	}
	if o.CutoffHour < 0 || o.CutoffHour > 23 {
		panic("reporting: Options.CutoffHour must be between 0 and 23")
	}
	now := o.Now
	if now == nil {
		now = time.Now
	}
	return &Service{pool: pool, q: store.New(pool), loc: o.Location, cutoff: o.CutoffHour, now: now}
}

// today is the current calendar date in the service's location as a UTC-midnight time.
func (s *Service) today() time.Time { return tehranToday(s.now(), s.loc) }

// earliest is the oldest date a report may be written for right now (see earliestWritable).
func (s *Service) earliest() time.Time { return earliestWritable(s.now(), s.loc, s.cutoff) }
