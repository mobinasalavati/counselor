package motivation

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"konkoor/internal/accountability"
	"konkoor/internal/domain"
	"konkoor/internal/store"
	"konkoor/internal/txn"
)

type Badge struct {
	Code     string    `json:"code"`
	EarnedAt time.Time `json:"earned_at"`
}
type Status struct {
	ServerTime   time.Time  `json:"server_time"`
	Today        string     `json:"today"`
	EnrolledAt   *time.Time `json:"enrolled_at"`
	Current      Week       `json:"current"`
	Previous     *Week      `json:"previous"`
	GoalWeek     Week       `json:"goal_week"`
	GoalEditable bool       `json:"goal_editable"`
	Points       int        `json:"points"`
	Streak       int        `json:"streak"`
	BestStreak   int        `json:"best_streak"`
	Badges       []Badge    `json:"badges"`
}

func factsView(rows []store.ListMotivationFactsRow) []Fact {
	out := make([]Fact, 0, len(rows))
	for _, row := range rows {
		f := Fact{Date: domain.DateString(row.ReportDate), DueAt: row.DueAt.Time, State: row.State, CreatedAt: row.CreatedAt.Time, PriorReport: row.PriorReport}
		if row.SubmittedAt.Valid {
			v := row.SubmittedAt.Time
			f.SubmittedAt = &v
		}
		if row.WaivedAt.Valid {
			v := row.WaivedAt.Time
			f.WaivedAt = &v
		}
		out = append(out, f)
	}
	return out
}
func (s *Service) week(ctx context.Context, q *store.Queries, sid int64, facts []Fact, enrolled, now time.Time, start string) (Week, error) {
	calculated := CalculateWeek(facts, enrolled, now, start, s.loc)
	if calculated.Closed {
		data, err := q.GetMotivationWeek(ctx, store.GetMotivationWeekParams{StudentID: sid, WeekStart: date(start)})
		if err == nil {
			var saved Week
			if err = json.Unmarshal(data, &saved); err != nil {
				return Week{}, err
			}
			saved.Corrections = calculated.Corrections
			return saved, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return Week{}, err
		}
	}
	goal, err := q.GetMotivationGoal(ctx, store.GetMotivationGoalParams{StudentID: sid, WeekStart: date(start)})
	if err == nil {
		applyTarget(&calculated, int(goal.RequestedTarget))
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return Week{}, err
	} else if calculated.Eligible > 0 && !calculated.Closed {
		if err := q.SaveMotivationGoal(ctx, store.SaveMotivationGoalParams{StudentID: sid, WeekStart: date(start), RequestedTarget: int32(calculated.Target), AtTime: timestamp(now)}); err != nil {
			return Week{}, err
		}
	}
	if calculated.Closed {
		saved := calculated
		saved.Corrections = 0
		data, err := json.Marshal(saved)
		if err != nil {
			return Week{}, err
		}
		if err := q.SaveMotivationWeek(ctx, store.SaveMotivationWeekParams{StudentID: sid, WeekStart: date(start), Result: data}); err != nil {
			return Week{}, err
		}
	}
	return calculated, nil
}
func goalStart(facts []Fact, enrolled, now time.Time, start string, loc *time.Location) string {
	eligible := periodDays(facts, enrolled, now, start, weekClose(start, loc).AddDate(0, 0, -1).Format(dateLayout), loc, false)
	eligibleDates := map[string]bool{}
	for _, d := range eligible {
		eligibleDates[d.date] = true
	}
	for _, f := range facts {
		if eligibleDates[f.Date] && !f.DueAt.Before(enrolled) && !now.Before(f.DueAt) && f.State != "cancelled" && (f.State != "waived" || f.WaivedAt == nil || f.WaivedAt.After(now)) {
			return weekClose(start, loc).Format(dateLayout)
		}
	}
	return start
}

// Caller holds student FOR UPDATE, after any participating report/waiver transaction has committed.
func (s *Service) status(ctx context.Context, q *store.Queries, sid int64, now time.Time) (Status, error) {
	start := WeekStart(now, s.loc)
	out := Status{ServerTime: now, Today: now.In(s.loc).Format(dateLayout), Current: CalculateWeek(nil, now, now, start, s.loc), Badges: []Badge{}}
	out.GoalWeek = out.Current
	enrollment, err := q.GetMotivationEnrollment(ctx, sid)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	enrolled := enrollment.EnrolledAt.Time
	out.EnrolledAt = &enrolled
	if enrolled.After(now) {
		return out, nil
	}
	rows, err := q.ListMotivationFacts(ctx, store.ListMotivationFactsParams{StudentID: sid, EnrolledAt: enrollment.EnrolledAt})
	if err != nil {
		return out, err
	}
	facts := factsView(rows)
	// Reconcile every closed enrolled week; delayed reads recover the same boundary-based outcome.
	for week := WeekStart(enrolled, s.loc); week < start; week = weekClose(week, s.loc).Format(dateLayout) {
		w, err := s.week(ctx, q, sid, facts, enrolled, now, week)
		if err != nil {
			return out, err
		}
		if w.Eligible >= 3 && w.OnTime == w.Eligible {
			if err := q.SaveMotivationBadge(ctx, store.SaveMotivationBadgeParams{StudentID: sid, Code: "full_week", EarnedAt: timestamp(weekClose(week, s.loc))}); err != nil {
				return out, err
			}
		}
		if week == parseDay(start, s.loc).AddDate(0, 0, -7).Format(dateLayout) {
			out.Previous = &w
		}
	}
	out.Current, err = s.week(ctx, q, sid, facts, enrolled, now, start)
	if err != nil {
		return out, err
	}
	points, streak, best := earnedDays(facts, enrolled, now, s.loc)
	out.Streak = streak
	out.BestStreak = best
	for _, p := range points {
		if err := q.SaveMotivationPoint(ctx, store.SaveMotivationPointParams{StudentID: sid, ReportDate: date(p.Date), EarnedAt: timestamp(p.At)}); err != nil {
			return out, err
		}
	}
	if len(points) > 0 {
		if err := q.SaveMotivationBadge(ctx, store.SaveMotivationBadgeParams{StudentID: sid, Code: "first_report", EarnedAt: timestamp(points[0].At)}); err != nil {
			return out, err
		}
	}
	if best >= 3 {
		sequence := 0
		var reached time.Time
		for _, d := range periodDays(facts, enrolled, now, enrolled.In(s.loc).Format(dateLayout), out.Today, s.loc, true) {
			if d.success != nil {
				sequence++
				if sequence == 3 {
					reached = *d.success
					break
				}
			} else if !now.Before(d.latestDue) {
				sequence = 0
			}
		}
		if !reached.IsZero() {
			if err := q.SaveMotivationBadge(ctx, store.SaveMotivationBadgeParams{StudentID: sid, Code: "three_days", EarnedAt: timestamp(reached)}); err != nil {
				return out, err
			}
		}
	}
	allPoints, err := q.ListMotivationPoints(ctx, sid)
	if err != nil {
		return out, err
	}
	out.Points = len(allPoints)
	badges, err := q.ListMotivationBadges(ctx, sid)
	if err != nil {
		return out, err
	}
	for _, badge := range badges {
		out.Badges = append(out.Badges, Badge{Code: badge.Code, EarnedAt: badge.EarnedAt.Time})
	}
	chosen := goalStart(facts, enrolled, now, start, s.loc)
	out.GoalWeek, err = s.week(ctx, q, sid, facts, enrolled, now, chosen)
	if err != nil {
		return out, err
	}
	out.GoalEditable = out.GoalWeek.Eligible > 0
	return out, nil
}
func (s *Service) Status(ctx context.Context, sid int64) (Status, error) {
	var out Status
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		archived, err := accountability.LockStudent(ctx, q, sid, true)
		if err != nil {
			return err
		}
		if archived {
			return domain.ErrStudentArchived
		}
		out, err = s.status(ctx, q, sid, s.now())
		return err
	})
	return out, err
}
func (s *Service) SetGoal(ctx context.Context, sid int64, target int) (Status, error) {
	var out Status
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		archived, err := accountability.LockStudent(ctx, q, sid, true)
		if err != nil {
			return err
		}
		if archived {
			return domain.ErrStudentArchived
		}
		now := s.now()
		before, err := s.status(ctx, q, sid, now)
		if err != nil {
			return err
		}
		if !before.GoalEditable || target < 1 || target > before.GoalWeek.Eligible {
			return &domain.ValidationError{Fields: map[string]string{"target": "out_of_range"}}
		}
		if err := q.SaveMotivationGoal(ctx, store.SaveMotivationGoalParams{StudentID: sid, WeekStart: date(before.GoalWeek.Start), RequestedTarget: int32(target), AtTime: timestamp(now)}); err != nil {
			return err
		}
		out, err = s.status(ctx, q, sid, now)
		return err
	})
	return out, err
}
