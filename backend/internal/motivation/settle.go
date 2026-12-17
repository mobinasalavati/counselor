package motivation

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"konkoor/internal/accountability"
	"konkoor/internal/domain"
	"konkoor/internal/store"
	"konkoor/internal/txn"
)

// stateLedger is one student's stored motivation state plus the first-write-wins writes a status
// computation wants to make. With persist the writes go to the database (and into the maps); without it they
// only go into the maps, so the computed result merges stored and new rows with the stored ones winning.
type stateLedger struct {
	q       *store.Queries
	sid     int64
	persist bool
	weeks   map[string][]byte
	goals   map[string]int32
	points  map[string]time.Time
	badges  map[string]time.Time
}

// normTime gives a computed instant the same precision and location the driver returns for a stored one,
// so a badge serialises identically before and after the job persists it.
func normTime(t time.Time) time.Time { return t.Truncate(time.Microsecond).Local() }

func loadLedger(ctx context.Context, q *store.Queries, sid int64, persist bool) (*stateLedger, error) {
	l := &stateLedger{q: q, sid: sid, persist: persist, weeks: map[string][]byte{}, goals: map[string]int32{}, points: map[string]time.Time{}, badges: map[string]time.Time{}}
	weeks, err := q.ListMotivationWeeks(ctx, sid)
	if err != nil {
		return nil, err
	}
	for _, w := range weeks {
		l.weeks[domain.DateString(w.WeekStart)] = w.Result
	}
	goals, err := q.ListMotivationGoals(ctx, sid)
	if err != nil {
		return nil, err
	}
	for _, g := range goals {
		l.goals[domain.DateString(g.WeekStart)] = g.RequestedTarget
	}
	points, err := q.ListMotivationPoints(ctx, sid)
	if err != nil {
		return nil, err
	}
	for _, p := range points {
		l.points[domain.DateString(p.ReportDate)] = p.EarnedAt.Time
	}
	badges, err := q.ListMotivationBadges(ctx, sid)
	if err != nil {
		return nil, err
	}
	for _, b := range badges {
		l.badges[b.Code] = b.EarnedAt.Time
	}
	return l, nil
}

func (l *stateLedger) pinGoal(ctx context.Context, start string, target int, now time.Time) error {
	if _, ok := l.goals[start]; ok {
		return nil
	}
	l.goals[start] = int32(target)
	if !l.persist {
		return nil
	}
	return l.q.PinMotivationGoal(ctx, store.PinMotivationGoalParams{StudentID: l.sid, WeekStart: date(start), RequestedTarget: int32(target), AtTime: timestamp(now)})
}
func (l *stateLedger) saveWeek(ctx context.Context, start string, data []byte) error {
	if _, ok := l.weeks[start]; ok {
		return nil
	}
	l.weeks[start] = data
	if !l.persist {
		return nil
	}
	return l.q.SaveMotivationWeek(ctx, store.SaveMotivationWeekParams{StudentID: l.sid, WeekStart: date(start), Result: json.RawMessage(data)})
}
func (l *stateLedger) savePoint(ctx context.Context, day string, at time.Time) error {
	if _, ok := l.points[day]; ok {
		return nil
	}
	l.points[day] = normTime(at)
	if !l.persist {
		return nil
	}
	return l.q.SaveMotivationPoint(ctx, store.SaveMotivationPointParams{StudentID: l.sid, ReportDate: date(day), EarnedAt: timestamp(at)})
}
func (l *stateLedger) saveBadge(ctx context.Context, code string, at time.Time) error {
	if _, ok := l.badges[code]; ok {
		return nil
	}
	l.badges[code] = normTime(at)
	if !l.persist {
		return nil
	}
	return l.q.SaveMotivationBadge(ctx, store.SaveMotivationBadgeParams{StudentID: l.sid, Code: code, EarnedAt: timestamp(at)})
}
func (l *stateLedger) badgeList() []Badge {
	out := make([]Badge, 0, len(l.badges))
	for code, at := range l.badges {
		out = append(out, Badge{Code: code, EarnedAt: at})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].EarnedAt.Equal(out[j].EarnedAt) {
			return out[i].EarnedAt.Before(out[j].EarnedAt)
		}
		return out[i].Code < out[j].Code
	})
	return out
}

const settleLockTimeout = 2 * time.Second

// SettleStudent persists one student's first-write-wins motivation rows (closed-week snapshots, default
// goals, points, badges) with the same computation the GET uses. It takes the student lock like any writer
// and gives up after a short lock timeout; an archived student is skipped.
func (s *Service) SettleStudent(ctx context.Context, sid int64) error {
	return txn.RunWithLockTimeout(ctx, s.pool, settleLockTimeout, func(q *store.Queries) error {
		archived, err := accountability.LockStudent(ctx, q, sid, true)
		if err != nil {
			return err
		}
		if archived {
			return nil
		}
		_, err = s.status(ctx, q, sid, s.now(), true)
		return err
	})
}

// SettleAll settles every enrolled, non-archived student, one transaction each. A student whose lock is busy
// is skipped (retried on the next tick); other failures are logged and do not stop the pass.
func (s *Service) SettleAll(ctx context.Context, logger *slog.Logger) (settled, skipped int) {
	ids, err := s.q.ListMotivationSettleStudents(ctx, timestamp(s.now()))
	if err != nil {
		if ctx.Err() == nil {
			logger.Error("motivation settle: list failed", slog.String("error", err.Error()))
		}
		return 0, 0
	}
	for _, id := range ids {
		if ctx.Err() != nil {
			return settled, skipped
		}
		err := s.SettleStudent(ctx, id)
		var pg *pgconn.PgError
		switch {
		case err == nil:
			settled++
		case errors.As(err, &pg) && pg.Code == "55P03":
			skipped++
		case errors.Is(err, domain.ErrNotFound):
			skipped++
		default:
			if ctx.Err() == nil {
				logger.Error("motivation settle failed", slog.Int64("student_id", id), slog.String("error", err.Error()))
			}
		}
	}
	return settled, skipped
}

// RunSettleLoop settles once at start and then every interval until ctx is cancelled.
func (s *Service) RunSettleLoop(ctx context.Context, logger *slog.Logger, every time.Duration) {
	if every <= 0 {
		logger.Error("motivation settle disabled: non-positive interval", slog.Duration("interval", every))
		return
	}
	run := func() {
		if settled, skipped := s.SettleAll(ctx, logger); skipped > 0 {
			logger.Info("motivation settle skipped busy students", slog.Int("settled", settled), slog.Int("skipped", skipped))
		}
	}
	run()
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run()
		}
	}
}
