// Package studystats computes a student's study statistics for a day, a Saturday..Friday week or a Jalali
// month (spec 2026-11-23 §6-4): day statuses, recorded days out of plan days, known study time, questions,
// score and per-subject time. Only active and completed plans count; cancelled plans are excluded. Every
// number is computed here; the UI never recomputes them. The service only reads (plain snapshot reads).
package studystats

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"konkoor/internal/analytics"
	"konkoor/internal/domain"
	"konkoor/internal/numeric"
	"konkoor/internal/store"
)

// Options configures the service's clock and the trend knobs (used by the weekly report).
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
	q     *store.Queries
	loc   *time.Location
	now   func() time.Time
	trend analytics.TrendConfig
}

// New panics on a nil Location: a server must not start with a silently wrong "today".
func New(pool *pgxpool.Pool, o Options) *Service {
	if o.Location == nil {
		panic("studystats: Options.Location is required")
	}
	now := o.Now
	if now == nil {
		now = time.Now
	}
	trend := o.Trend
	if trend == (analytics.TrendConfig{}) {
		trend = analytics.DefaultTrendConfig
	}
	return &Service{q: store.New(pool), loc: o.Location, now: now, trend: trend}
}

// today is the current calendar date in the service's location as a UTC-midnight time.
func (s *Service) today() time.Time { return domain.TodayIn(s.now(), s.loc) }

// ForStudent returns the statistics of the student's own data. scale is day|week|month (empty means week)
// and date the anchor (empty means today); an unknown scale is invalid_scale, a malformed date
// invalid_date and a date after today in_the_future, all as one domain.ValidationError.
func (s *Service) ForStudent(ctx context.Context, studentID int64, scale, date string) (Stats, error) {
	today := s.today()
	from, to, err := parseRange(scale, date, today)
	if err != nil {
		return Stats{}, err
	}
	if scale == "" {
		scale = ScaleWeek
	}
	plans, reports, err := s.load(ctx, studentID, from, to)
	if err != nil {
		return Stats{}, err
	}
	return BuildStats(scale, from, to, today, plans, reports), nil
}

// ForCounselor returns the statistics of one of the counselor's students, archived ones included
// (read-only history). Another counselor's or a missing student is domain.ErrNotFound.
func (s *Service) ForCounselor(ctx context.Context, counselorID, studentID int64, scale, date string) (Stats, error) {
	_, err := s.q.GetOwnedStudentState(ctx, store.GetOwnedStudentStateParams{ID: studentID, CounselorID: counselorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Stats{}, domain.ErrNotFound
	}
	if err != nil {
		return Stats{}, fmt.Errorf("get student: %w", err)
	}
	return s.ForStudent(ctx, studentID, scale, date)
}

// parseRange validates the query parameters and returns the range they name.
func parseRange(scale, date string, today time.Time) (from, to time.Time, err error) {
	fe := domain.NewFieldErrors()
	if scale == "" {
		scale = ScaleWeek
	}
	anchor := today
	if date != "" {
		d, ok := domain.ParseDate(date)
		switch {
		case !ok:
			fe.Add("date", CodeInvalidDate)
		case d.After(today):
			fe.Add("date", CodeInTheFuture)
		default:
			anchor = d
		}
	}
	from, to, ok := RangeFor(scale, anchor)
	if !ok {
		fe.Add("scale", CodeInvalidScale)
	}
	if err := fe.Err(); err != nil {
		return time.Time{}, time.Time{}, err
	}
	return from, to, nil
}

// load reads the student's active and completed plans overlapping from..to (with their tasks) and the
// reports of such plans dated from..to (with their progress rows). Every query is scoped by studentID.
func (s *Service) load(ctx context.Context, studentID int64, from, to time.Time) ([]PlanSpan, []ReportFacts, error) {
	planRows, err := s.q.ListRealPlansForStudentInRange(ctx, store.ListRealPlansForStudentInRangeParams{
		StudentID: studentID, FromDate: domain.PgDate(from), ToDate: domain.PgDate(to),
	})
	if err != nil {
		return nil, nil, fmt.Errorf("list plans: %w", err)
	}
	plans := make([]PlanSpan, 0, len(planRows))
	planIDs := make([]int64, 0, len(planRows))
	index := make(map[int64]int, len(planRows))
	for _, p := range planRows {
		span := PlanSpan{ID: p.ID, Start: p.StartDate.Time, End: p.EndDate.Time, PaceEnd: p.EndDate.Time, Tasks: []TaskTarget{}}
		if p.PlannedEndDate.Valid {
			span.PaceEnd = p.PlannedEndDate.Time
		}
		index[p.ID] = len(plans)
		plans = append(plans, span)
		planIDs = append(planIDs, p.ID)
	}
	if len(planIDs) > 0 {
		tasks, err := s.q.ListTaskTargetsForPlans(ctx, store.ListTaskTargetsForPlansParams{PlanIds: planIDs, StudentID: studentID})
		if err != nil {
			return nil, nil, fmt.Errorf("list tasks: %w", err)
		}
		for _, t := range tasks {
			i, ok := index[t.PlanID]
			if !ok {
				continue
			}
			plans[i].Tasks = append(plans[i].Tasks, TaskTarget{
				TaskID: t.ID, SubjectID: t.SubjectID, TaskType: t.TaskType, Unit: t.Unit,
				Target: numeric.ToFloat(t.TargetValue), Weight: t.Weight,
			})
		}
	}

	reportRows, err := s.q.ListRealReportsForStudentInRange(ctx, store.ListRealReportsForStudentInRangeParams{
		StudentID: studentID, FromDate: domain.PgDate(from), ToDate: domain.PgDate(to),
	})
	if err != nil {
		return nil, nil, fmt.Errorf("list reports: %w", err)
	}
	reports := make([]ReportFacts, 0, len(reportRows))
	reportIDs := make([]int64, 0, len(reportRows))
	byReport := make(map[int64]int, len(reportRows))
	for _, r := range reportRows {
		byReport[r.ID] = len(reports)
		reports = append(reports, ReportFacts{Date: r.ReportDate.Time, PlanID: r.PlanID, Entries: []EntryFacts{}, UnknownTime: r.ActivityKind == "unassigned"})
		reportIDs = append(reportIDs, r.ID)
	}
	if len(reportIDs) > 0 {
		rows, err := s.q.ListStatsProgressForReports(ctx, store.ListStatsProgressForReportsParams{ReportIds: reportIDs, StudentID: studentID})
		if err != nil {
			return nil, nil, fmt.Errorf("list progress: %w", err)
		}
		for _, r := range rows {
			i, ok := byReport[r.DailyReportID]
			if !ok {
				continue
			}
			reports[i].Entries = append(reports[i].Entries, EntryFacts{
				TaskID: r.TaskID, SubjectID: r.SubjectID, SubjectName: r.SubjectName, Title: r.Title,
				TaskType: r.TaskType, Unit: r.Unit, Amount: numericPtr(r.Amount),
				Correct: int4Ptr(r.CorrectCount), Wrong: int4Ptr(r.WrongCount), Blank: int4Ptr(r.BlankCount),
				Minutes: int4Ptr(r.Minutes),
			})
		}
	}
	return plans, reports, nil
}

func numericPtr(n pgtype.Numeric) *float64 {
	if !n.Valid {
		return nil
	}
	v := numeric.ToFloat(n)
	return &v
}

func int4Ptr(n pgtype.Int4) *int32 {
	if !n.Valid {
		return nil
	}
	v := n.Int32
	return &v
}
