package analytics

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5/pgtype"
	"time"

	"konkoor/internal/domain"
	"konkoor/internal/store"
)

// ActivePlanStatus is the live state of a student's active plan. For a running plan adherence is
// reported_days / elapsed_days (not plan_days: dividing by the whole plan would make every plan red on its
// second day). A plan that has not started has no adherence and no color. LastReportDate lets a client tell
// "has not reported today yet" apart from "behind" without reading the reports: it is the latest report date
// up to and including today, null when the plan has no report yet.
type ActivePlanStatus struct {
	PlanID               int64    `json:"plan_id"`
	StartDate            string   `json:"start_date"`
	EndDate              string   `json:"end_date"`
	PlanDays             int      `json:"plan_days"`
	ElapsedDays          int      `json:"elapsed_days"`
	DaysToEnd            int      `json:"days_to_end"`
	ReadyToClose         bool     `json:"ready_to_close"`
	ReportedDays         int      `json:"reported_days"`
	LastReportDate       *string  `json:"last_report_date"`
	OverallCompletionPct float64  `json:"overall_completion_pct"`
	ExpectedPct          float64  `json:"expected_pct"`
	AdherencePct         *float64 `json:"adherence_pct"`
	StatusColor          *Color   `json:"status_color"`
}

// DashboardCard is one student of the dashboard. DaysToExam is negative once the exam date has passed.
type DashboardCard struct {
	OverdueReports   int64             `json:"overdue_reports"`
	UnsettledReports int64             `json:"unsettled_reports"`
	StudentID        int64             `json:"student_id"`
	Name             string            `json:"name"`
	Track            string            `json:"track"`
	Grade            string            `json:"grade"`
	TargetRank       *int32            `json:"target_rank"`
	ExamDate         *string           `json:"exam_date"`
	DaysToExam       *int              `json:"days_to_exam"`
	ActivePlan       *ActivePlanStatus `json:"active_plan"`
}

// Dashboard is the counselor's overview: one card per non-archived student, by name then id.
type Dashboard struct {
	Today    string          `json:"today"`
	Students []DashboardCard `json:"students"`
}

// Dashboard builds the counselor's dashboard. It reads the students and their active plans once, then the
// task sums and the reported-day counts of all active plans at once, so the number of statements does not
// grow with the number of students.
func (s *Service) Dashboard(ctx context.Context, counselorID int64) (Dashboard, error) {
	today := s.today()
	rows, err := s.q.ListDashboardStudents(ctx, counselorID)
	if err != nil {
		return Dashboard{}, fmt.Errorf("list dashboard students: %w", err)
	}

	var planIDs []int64
	for _, r := range rows {
		if r.PlanID.Valid {
			planIDs = append(planIDs, r.PlanID.Int64)
		}
	}
	facts, _, err := LoadTaskFacts(ctx, s.q, counselorID, planIDs)
	if err != nil {
		return Dashboard{}, err
	}
	counts, err := s.q.CountReportedDaysForPlans(ctx, store.CountReportedDaysForPlansParams{
		PlanIds: nonNil(planIDs), CounselorID: counselorID, UpTo: domain.PgDate(today),
	})
	if err != nil {
		return Dashboard{}, fmt.Errorf("count reported days: %w", err)
	}
	reported := make(map[int64]int, len(counts))
	lastReport := make(map[int64]string, len(counts))
	for _, c := range counts {
		reported[c.PlanID] = int(c.ReportedDays)
		if c.LastReportDate.Valid {
			lastReport[c.PlanID] = c.LastReportDate.Time.Format(domain.DateLayout)
		}
	}

	out := Dashboard{Today: today.Format(domain.DateLayout), Students: make([]DashboardCard, 0, len(rows))}
	duties, err := s.q.CountCounselorObligations(ctx, store.CountCounselorObligationsParams{CounselorID: counselorID, Today: domain.PgDate(today), AtTime: pgtype.Timestamptz{Time: s.now(), Valid: true}})
	if err != nil {
		return Dashboard{}, err
	}
	byStudent := map[int64]store.CountCounselorObligationsRow{}
	for _, d := range duties {
		byStudent[d.StudentID] = d
	}
	for _, r := range rows {
		card := DashboardCard{
			OverdueReports: byStudent[r.StudentID].Overdue, UnsettledReports: byStudent[r.StudentID].Unsettled,
			StudentID: r.StudentID,
			Name:      r.Name,
			Track:     r.Track,
			Grade:     r.Grade,
			ExamDate:  domain.DatePtr(r.ExamDate),
		}
		if r.TargetRank.Valid {
			rank := r.TargetRank.Int32
			card.TargetRank = &rank
		}
		if r.ExamDate.Valid {
			days := domain.DaysInclusive(today, r.ExamDate.Time) - 1 // negative once the exam has passed
			card.DaysToExam = &days
		}
		if r.PlanID.Valid {
			var last *string
			if d, ok := lastReport[r.PlanID.Int64]; ok {
				last = &d
			}
			card.ActivePlan = activePlanStatus(r.PlanID.Int64, r.StartDate.Time, r.EndDate.Time, today,
				facts[r.PlanID.Int64], reported[r.PlanID.Int64], last)
			if card.UnsettledReports > 0 {
				card.ActivePlan.ReadyToClose = false
			}
		}
		out.Students = append(out.Students, card)
	}
	return out, nil
}

func activePlanStatus(planID int64, start, end, today time.Time, tasks []TaskFacts, reportedDays int, lastReport *string) *ActivePlanStatus {
	planDays := domain.DaysInclusive(start, end)
	elapsed := ElapsedDays(start, end, today)
	overall := WeightedCompletion(tasks)
	p := &ActivePlanStatus{
		PlanID:               planID,
		StartDate:            start.Format(domain.DateLayout),
		EndDate:              end.Format(domain.DateLayout),
		PlanDays:             planDays,
		ElapsedDays:          elapsed,
		DaysToEnd:            max(domain.DaysInclusive(today, end)-1, 0),
		ReadyToClose:         today.After(end),
		ReportedDays:         reportedDays,
		LastReportDate:       lastReport,
		OverallCompletionPct: overall,
		ExpectedPct:          ExpectedPct(elapsed, planDays),
	}
	if elapsed > 0 {
		adherence := AdherencePct(reportedDays, elapsed)
		p.AdherencePct = &adherence
		p.StatusColor = RunningColor(overall, elapsed, planDays, adherence)
	}
	return p
}
