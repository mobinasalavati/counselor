package reporting

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"konkoor/internal/analytics"
	"konkoor/internal/domain"
	"konkoor/internal/numeric"
	"konkoor/internal/store"
)

// maxListDays bounds a report list, counted inclusively like plans.MaxPlanDays.
const maxListDays = 366

// defaultListDays is how far before `to` a report list starts when `from` is omitted.
const defaultListDays = 7

// PlanSummary is the part of the student's active plan the report screen needs. It carries neither the
// student id, the plan's source plan nor its timestamps beyond activation.
type PlanSummary struct {
	ID          int64      `json:"id"`
	StartDate   string     `json:"start_date"`
	EndDate     string     `json:"end_date"`
	ActivatedAt *time.Time `json:"activated_at"`
}

// PlanTask is one task of the plan with what has been reported against it so far. DoneSoFar is the raw
// cumulative sum (study: amounts; test: correct + wrong + blank); it is not capped by TargetValue.
// ProgressPct is min(DoneSoFar / TargetValue, 1) * 100 rounded to 2 decimals. The three totals are non-nil
// only for test tasks.
type PlanTask struct {
	ID           int64   `json:"id"`
	SubjectID    int64   `json:"subject_id"`
	SubjectName  string  `json:"subject_name"`
	Title        string  `json:"title"`
	TaskType     string  `json:"task_type"`
	TargetValue  float64 `json:"target_value"`
	Unit         string  `json:"unit"`
	Weight       int32   `json:"weight"`
	DoneSoFar    float64 `json:"done_so_far"`
	ProgressPct  float64 `json:"progress_pct"`
	CorrectTotal *int64  `json:"correct_total"`
	WrongTotal   *int64  `json:"wrong_total"`
	BlankTotal   *int64  `json:"blank_total"`
}

// StudentPlan is the student's active plan with its tasks. Today is the current date in the service's
// location. EarliestReportDate/LatestReportDate bound the dates a report may be written for right now;
// both are nil when the plan has no reportable day (it has not started yet, or its last day has
// closed).
type StudentPlan struct {
	Plan               PlanSummary `json:"plan"`
	Tasks              []PlanTask  `json:"tasks"`
	Today              string      `json:"today"`
	EarliestReportDate *string     `json:"earliest_report_date"`
	LatestReportDate   *string     `json:"latest_report_date"`
}

// ActivePlan returns the student's active plan with the cumulative sums of their reports, or
// ErrPlanNotActive when they have none.
func (s *Service) ActivePlan(ctx context.Context, studentID int64) (StudentPlan, error) {
	now := s.now()
	today := tehranToday(now, s.loc)
	plan, err := s.q.GetActivePlanForStudentSelf(ctx, studentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return StudentPlan{}, ErrPlanNotActive
	}
	if err != nil {
		return StudentPlan{}, fmt.Errorf("get active plan: %w", err)
	}
	rows, err := s.q.ListTasksWithTotalsForPlan(ctx, store.ListTasksWithTotalsForPlanParams{
		PlanID: plan.ID, StudentID: studentID,
	})
	if err != nil {
		return StudentPlan{}, fmt.Errorf("list plan tasks: %w", err)
	}

	out := StudentPlan{
		Plan: PlanSummary{
			ID:        plan.ID,
			StartDate: domain.DateString(plan.StartDate),
			EndDate:   domain.DateString(plan.EndDate),
		},
		Tasks: make([]PlanTask, 0, len(rows)),
		Today: today.Format(domain.DateLayout),
	}
	if plan.ActivatedAt.Valid {
		at := plan.ActivatedAt.Time
		out.Plan.ActivatedAt = &at
	}
	for _, r := range rows {
		out.Tasks = append(out.Tasks, planTask(r))
	}
	if earliest, latest, ok := reportableRange(plan.StartDate.Time, plan.EndDate.Time, today, earliestWritable(now, s.loc, s.cutoff)); ok {
		e, l := earliest.Format(domain.DateLayout), latest.Format(domain.DateLayout)
		out.EarliestReportDate, out.LatestReportDate = &e, &l
	}
	return out, nil
}

func planTask(r store.ListTasksWithTotalsForPlanRow) PlanTask {
	t := PlanTask{
		ID:          r.ID,
		SubjectID:   r.SubjectID,
		SubjectName: r.SubjectName,
		Title:       r.Title,
		TaskType:    r.TaskType,
		TargetValue: numeric.ToFloat(r.TargetValue),
		Unit:        r.Unit,
		Weight:      r.Weight,
	}
	facts := analytics.TaskFacts{
		TaskID: r.ID, SubjectID: r.SubjectID, TaskType: r.TaskType, Target: t.TargetValue, Weight: r.Weight,
		AmountTotal: numeric.ToFloat(r.AmountTotal), Correct: r.CorrectTotal, Wrong: r.WrongTotal, Blank: r.BlankTotal,
	}
	if r.TaskType == "test" {
		c, w, b := r.CorrectTotal, r.WrongTotal, r.BlankTotal
		t.CorrectTotal, t.WrongTotal, t.BlankTotal = &c, &w, &b
	}
	t.DoneSoFar = facts.DoneSoFar()
	t.ProgressPct = analytics.Round2(analytics.ProgressPct(facts))
	return t
}

// List returns the student's reports (all their plans) dated within [from, to], ascending by date, each
// with its entries. An empty to means today and an empty from means to minus defaultListDays. The
// result is never nil.
func (s *Service) List(ctx context.Context, studentID int64, from, to string) ([]Report, error) {
	fromDate, toDate, err := s.listRange(from, to)
	if err != nil {
		return nil, err
	}
	reports, err := s.q.ListReportsForStudentInRange(ctx, store.ListReportsForStudentInRangeParams{
		StudentID: studentID, FromDate: domain.PgDate(fromDate), ToDate: domain.PgDate(toDate),
	})
	if err != nil {
		return nil, fmt.Errorf("list reports: %w", err)
	}
	return s.reportsWithEntries(ctx, studentID, reports)
}

// ListForPlan returns every report of the counselor's plan (any status), ascending by date then id, each with
// its entries. A plan that is missing or belongs to another counselor is domain.ErrNotFound. The result is
// never nil.
func (s *Service) ListForPlan(ctx context.Context, counselorID, planID int64) ([]Report, error) {
	plan, err := s.q.GetPlanForCounselor(ctx, store.GetPlanForCounselorParams{ID: planID, CounselorID: counselorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get plan: %w", err)
	}
	reports, err := s.q.ListReportsForPlanForCounselor(ctx, store.ListReportsForPlanForCounselorParams{
		PlanID: planID, CounselorID: counselorID,
	})
	if err != nil {
		return nil, fmt.Errorf("list plan reports: %w", err)
	}
	return s.reportsWithEntries(ctx, plan.StudentID, reports)
}

// reportsWithEntries attaches each report's entries (ordered by task id). reports must all be the student's.
func (s *Service) reportsWithEntries(ctx context.Context, studentID int64, reports []store.DailyReport) ([]Report, error) {
	out := make([]Report, 0, len(reports))
	if len(reports) == 0 {
		return out, nil
	}

	ids := make([]int64, 0, len(reports))
	for _, r := range reports {
		ids = append(ids, r.ID)
	}
	progress, err := s.q.ListProgressForReports(ctx, store.ListProgressForReportsParams{ReportIds: ids, StudentID: studentID})
	if err != nil {
		return nil, fmt.Errorf("list task progress: %w", err)
	}
	byReport := make(map[int64][]store.ListProgressForReportsRow, len(reports))
	reviews, err := s.q.ListReportReviewReceipts(ctx, store.ListReportReviewReceiptsParams{StudentID: studentID, ReportIds: ids})
	if err != nil {
		return nil, fmt.Errorf("list review receipts: %w", err)
	}
	byReview := make(map[int64]*ReviewReceipt, len(reviews))
	for _, r := range reviews {
		byReview[r.ReportID] = &ReviewReceipt{ReportRevision: r.ReportRevision, Reaction: r.Reaction, Message: r.Message, CounselorName: r.CounselorName, ReviewedAt: r.ReviewedAt.Time, UpdatedAt: r.UpdatedAt.Time}
	}
	for _, p := range progress {
		byReport[p.DailyReportID] = append(byReport[p.DailyReportID], p)
	}
	for _, r := range reports {
		view := reportView(r, byReport[r.ID])
		review := byReview[r.ID]
		view.Feedback = &ReportFeedback{Review: review, ReportRevision: r.Revision, Current: review != nil && review.ReportRevision == r.Revision}
		out = append(out, view)
	}
	return out, nil
}

// listRange applies the defaults and validates the range; every problem is reported at once.
func (s *Service) listRange(from, to string) (time.Time, time.Time, error) {
	fe := domain.FieldErrors{}
	toDate, fromDate := s.today(), time.Time{}
	toOK, fromOK := true, true
	if to != "" {
		toDate, toOK = domain.ParseDate(to)
		if !toOK {
			fe.Add("to", "invalid_date")
		}
	}
	if from != "" {
		fromDate, fromOK = domain.ParseDate(from)
		if !fromOK {
			fe.Add("from", "invalid_date")
		}
	} else if toOK {
		fromDate = toDate.AddDate(0, 0, -defaultListDays)
	}
	if toOK && fromOK {
		switch {
		case fromDate.After(toDate):
			fe.Add("from", "after_to")
		case domain.DaysInclusive(fromDate, toDate) > maxListDays:
			fe.Add("to", "range_too_large")
		}
	}
	if err := fe.Err(); err != nil {
		return time.Time{}, time.Time{}, err
	}
	return fromDate, toDate, nil
}
