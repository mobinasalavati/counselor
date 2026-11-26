package reporting

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"konkoor/internal/domain"
	"konkoor/internal/store"
)

// StudentPlanItem is one entry of the student's "previous plans" list: a plan that was active at some
// point (drafts and plans cancelled as drafts never appear). Current is true only for the active plan.
type StudentPlanItem struct {
	ID             int64      `json:"id"`
	StartDate      string     `json:"start_date"`
	EndDate        string     `json:"end_date"`
	PlannedEndDate *string    `json:"planned_end_date"`
	Status         string     `json:"status"`
	ActivatedAt    *time.Time `json:"activated_at"`
	CompletedAt    *time.Time `json:"completed_at"`
	Current        bool       `json:"current"`
}

// StudentPlanDetail is a read-only view of one plan: its tasks with their cumulative progress and every
// report written against it, ascending by date.
type StudentPlanDetail struct {
	Plan    StudentPlanItem `json:"plan"`
	Tasks   []PlanTask      `json:"tasks"`
	Reports []Report        `json:"reports"`
}

func studentPlanItem(p store.StudyPlan) StudentPlanItem {
	return StudentPlanItem{
		ID:             p.ID,
		StartDate:      domain.DateString(p.StartDate),
		EndDate:        domain.DateString(p.EndDate),
		PlannedEndDate: domain.DatePtr(p.PlannedEndDate),
		Status:         p.Status,
		ActivatedAt:    timestamptzPtr(p.ActivatedAt),
		CompletedAt:    timestamptzPtr(p.CompletedAt),
		Current:        p.Status == "active",
	}
}

func timestamptzPtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time
	return &v
}

// ListPlans returns the student's plans that were ever active, newest first (start date, then id). The
// result is never nil.
func (s *Service) ListPlans(ctx context.Context, studentID int64) ([]StudentPlanItem, error) {
	plans, err := s.q.ListActivatedPlansForStudentSelf(ctx, studentID)
	if err != nil {
		return nil, fmt.Errorf("list plans: %w", err)
	}
	out := make([]StudentPlanItem, 0, len(plans))
	for _, p := range plans {
		out = append(out, studentPlanItem(p))
	}
	return out, nil
}

// PlanDetail returns one of the student's plans with its tasks and reports. A plan that is missing,
// belongs to another student or was never activated is domain.ErrNotFound. These are plain reads.
func (s *Service) PlanDetail(ctx context.Context, studentID, planID int64) (StudentPlanDetail, error) {
	plan, err := s.q.GetActivatedPlanForStudentSelf(ctx, store.GetActivatedPlanForStudentSelfParams{ID: planID, StudentID: studentID})
	if errors.Is(err, pgx.ErrNoRows) {
		return StudentPlanDetail{}, domain.ErrNotFound
	}
	if err != nil {
		return StudentPlanDetail{}, fmt.Errorf("get plan: %w", err)
	}
	rows, err := s.q.ListTasksWithTotalsForPlan(ctx, store.ListTasksWithTotalsForPlanParams{PlanID: plan.ID, StudentID: studentID})
	if err != nil {
		return StudentPlanDetail{}, fmt.Errorf("list plan tasks: %w", err)
	}
	reports, err := s.q.ListReportsForPlanForStudentSelf(ctx, store.ListReportsForPlanForStudentSelfParams{PlanID: plan.ID, StudentID: studentID})
	if err != nil {
		return StudentPlanDetail{}, fmt.Errorf("list plan reports: %w", err)
	}
	withEntries, err := s.reportsWithEntries(ctx, studentID, reports)
	if err != nil {
		return StudentPlanDetail{}, err
	}
	out := StudentPlanDetail{Plan: studentPlanItem(plan), Tasks: make([]PlanTask, 0, len(rows)), Reports: withEntries}
	for _, r := range rows {
		out.Tasks = append(out.Tasks, planTask(r))
	}
	return out, nil
}
