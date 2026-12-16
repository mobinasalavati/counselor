package plans

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"konkoor/internal/accountability"
	"konkoor/internal/domain"
	"konkoor/internal/store"
	"konkoor/internal/txn"
)

// Plan is the API view of a study_plans row. PlannedEndDate is null except on a completed plan that was
// closed before its planned last day: it then holds that original last day, and EndDate the day it closed.
type Plan struct {
	ID             int64      `json:"id"`
	StudentID      int64      `json:"student_id"`
	StartDate      string     `json:"start_date"`
	EndDate        string     `json:"end_date"`
	PlannedEndDate *string    `json:"planned_end_date"`
	Status         string     `json:"status"`
	PreviousPlanID *int64     `json:"previous_plan_id"`
	ActivatedAt    *time.Time `json:"activated_at"`
	CompletedAt    *time.Time `json:"completed_at"`
	CreatedAt      time.Time  `json:"created_at"`
}

func planView(p store.StudyPlan) Plan {
	v := Plan{
		ID: p.ID, StudentID: p.StudentID, StartDate: domain.DateString(p.StartDate), EndDate: domain.DateString(p.EndDate),
		PlannedEndDate: domain.DatePtr(p.PlannedEndDate), Status: p.Status, CreatedAt: p.CreatedAt.Time,
	}
	if p.PreviousPlanID.Valid {
		id := p.PreviousPlanID.Int64
		v.PreviousPlanID = &id
	}
	if p.ActivatedAt.Valid {
		t := p.ActivatedAt.Time
		v.ActivatedAt = &t
	}
	if p.CompletedAt.Valid {
		t := p.CompletedAt.Time
		v.CompletedAt = &t
	}
	return v
}

// lockPlan row-locks an owned plan for a status or date change.
func lockPlan(ctx context.Context, q *store.Queries, counselorID, id int64) (store.StudyPlan, error) {
	owned, err := q.GetPlanForCounselor(ctx, store.GetPlanForCounselorParams{ID: id, CounselorID: counselorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.StudyPlan{}, domain.ErrNotFound
	}
	if err != nil {
		return store.StudyPlan{}, err
	}
	if _, err := accountability.LockOwnedStudent(ctx, q, counselorID, owned.StudentID, false); err != nil {
		return store.StudyPlan{}, err
	}
	p, err := q.LockPlanForCounselor(ctx, store.LockPlanForCounselorParams{ID: id, CounselorID: counselorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.StudyPlan{}, domain.ErrNotFound
	}
	if err != nil {
		return store.StudyPlan{}, fmt.Errorf("lock plan: %w", err)
	}
	return p, nil
}

type CreateInput struct {
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
}

// Create makes a draft plan for an owned, non-archived student (spec §10). A second draft is
// ErrDraftPlanExists (uq_one_draft_plan).
func (s *Service) Create(ctx context.Context, counselorID, studentID int64, in CreateInput) (Plan, error) {
	fe := domain.FieldErrors{}
	start, end := parseRange(in.StartDate, in.EndDate, fe)
	if err := fe.Err(); err != nil {
		return Plan{}, err
	}
	row, err := s.q.CreateDraftPlanForCounselor(ctx, store.CreateDraftPlanForCounselorParams{
		StartDate: domain.PgDate(start), EndDate: domain.PgDate(end), StudentID: studentID, CounselorID: counselorID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Plan{}, domain.ClassifyMissingStudent(ctx, s.q, counselorID, studentID)
	}
	if err != nil {
		return Plan{}, wrap("create plan", err)
	}
	return planView(row), nil
}

// Get returns one owned plan.
func (s *Service) Get(ctx context.Context, counselorID, id int64) (Plan, error) {
	row, err := s.q.GetPlanForCounselor(ctx, store.GetPlanForCounselorParams{ID: id, CounselorID: counselorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Plan{}, domain.ErrNotFound
	}
	if err != nil {
		return Plan{}, fmt.Errorf("get plan: %w", err)
	}
	return planView(row), nil
}

// List returns a student's plans, newest first. An unowned student is ErrNotFound, not an empty list.
func (s *Service) List(ctx context.Context, counselorID, studentID int64) ([]Plan, error) {
	if _, err := s.q.GetOwnedStudentState(ctx, store.GetOwnedStudentStateParams{ID: studentID, CounselorID: counselorID}); errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	} else if err != nil {
		return nil, fmt.Errorf("check student: %w", err)
	}
	rows, err := s.q.ListPlansForStudent(ctx, store.ListPlansForStudentParams{StudentID: studentID, CounselorID: counselorID})
	if err != nil {
		return nil, fmt.Errorf("list plans: %w", err)
	}
	out := make([]Plan, 0, len(rows))
	for _, r := range rows {
		out = append(out, planView(r))
	}
	return out, nil
}

type UpdateInput struct {
	StartDate *string `json:"start_date"`
	EndDate   *string `json:"end_date"`
}

// Update changes the date range of a draft or active plan (spec §10). For an active plan the new range
// must keep every existing daily report inside it, and no_plan_overlap may refuse it.
func (s *Service) Update(ctx context.Context, counselorID, id int64, in UpdateInput) (Plan, error) {
	if in.StartDate == nil && in.EndDate == nil {
		return Plan{}, &domain.ValidationError{Fields: map[string]string{"body": "no_fields"}}
	}
	var out Plan
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		p, err := lockPlan(ctx, q, counselorID, id)
		if err != nil {
			return err
		}
		if p.Status != StatusDraft && p.Status != StatusActive {
			return ErrPlanNotEditable
		}
		start, end := domain.DateString(p.StartDate), domain.DateString(p.EndDate)
		if in.StartDate != nil {
			start = *in.StartDate
		}
		if in.EndDate != nil {
			end = *in.EndDate
		}
		fe := domain.FieldErrors{}
		s0, e0 := parseRange(start, end, fe)
		if err := fe.Err(); err != nil {
			return err
		}
		reference := s.now()
		if err := accountability.CheckRange(ctx, q, id, start, end, reference.In(s.loc).Format(domain.DateLayout)); err != nil {
			return err
		}
		row, err := q.UpdatePlanDates(ctx, store.UpdatePlanDatesParams{
			StartDate: domain.PgDate(s0), EndDate: domain.PgDate(e0), ID: id, CounselorID: counselorID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrReportsOutsideRange // the plan is locked and editable, so only the reports guard can match nothing
		}
		if err != nil {
			return wrap("update plan dates", err)
		}
		if err := accountability.SyncPlan(ctx, q, row.ID, row.StudentID, reference, s.loc); err != nil {
			return err
		}
		out = planView(row)
		return nil
	})
	if err != nil {
		return Plan{}, err
	}
	return out, nil
}
