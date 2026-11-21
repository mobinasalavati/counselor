package plans

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"konkoor/internal/domain"
	"konkoor/internal/store"
	"konkoor/internal/txn"
)

// NextPlan is the answer of GenerateNext: the student's draft with its tasks, and whether that draft was
// already there (200) rather than created by this call (201).
type NextPlan struct {
	PlanDetail
	AlreadyExisted bool `json:"already_existed"`
}

// GenerateNext drafts the plan that follows the completed plan id (spec §8, §9 step 4).
//
// This is the deterministic Phase 6 behavior: the draft gets previous_plan_id = id, start_date =
// max(id's end_date + 1, today), the same length as id's actual run (end_date, not planned_end_date; it
// never exceeds MaxPlanDays because the previous plan obeyed it) and copies of id's tasks whose subject is
// not archived (title, task_type, target_value, unit, weight; source 'counselor'). Phase 9 replaces the
// copied targets with clamped AI suggestions (source 'ai') behind the same contract: dates, idempotency and
// refusals stay as they are.
//
// Idempotent (spec §8-6): when the student already has a draft, whatever made it, that draft is returned
// with AlreadyExisted true and nothing is written. Concurrent calls create exactly one draft: the losers of
// uq_one_draft_plan re-read the winner's draft and return it with AlreadyExisted true.
//
// Precedence: a plan that is not the counselor's is domain.ErrNotFound; a plan that is not completed is
// ErrPlanNotCompleted with Details {"status": <current status>}; an archived student is
// domain.ErrStudentArchived; an existing draft is returned; a plan that is not the student's latest real
// plan (an active or completed plan ends after it) is ErrPlanNotLatest.
//
// Locks: the source plan, the student state, the existing draft and the later-plan check are read without
// locks (a completed plan is terminal; uq_one_draft_plan and the guarded insert settle the races). The
// insert takes the student FOR SHARE (a concurrent archive waits), then the source plan's subjects are
// taken FOR SHARE before the copy, so the archived filter cannot go stale: student -> subject, the global
// lock order.
func (s *Service) GenerateNext(ctx context.Context, counselorID, id int64) (NextPlan, error) {
	var (
		studentID int64
		draftID   int64
		existed   bool
	)
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		prev, err := q.GetPlanForCounselor(ctx, store.GetPlanForCounselorParams{ID: id, CounselorID: counselorID})
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("get plan: %w", err)
		}
		if prev.Status != StatusCompleted {
			return ErrPlanNotCompleted.With(map[string]any{"status": prev.Status})
		}
		studentID = prev.StudentID
		archived, err := q.GetOwnedStudentState(ctx, store.GetOwnedStudentStateParams{ID: prev.StudentID, CounselorID: counselorID})
		if err != nil {
			return fmt.Errorf("check student: %w", err)
		}
		if archived {
			return domain.ErrStudentArchived
		}
		draft, err := q.GetDraftPlanForStudent(ctx, store.GetDraftPlanForStudentParams{StudentID: prev.StudentID, CounselorID: counselorID})
		if err == nil {
			draftID, existed = draft.ID, true
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("get draft: %w", err)
		}
		later, err := q.HasLaterRealPlan(ctx, store.HasLaterRealPlanParams{
			StudentID: prev.StudentID, CounselorID: counselorID, EndDate: prev.EndDate, ID: prev.ID,
		})
		if err != nil {
			return fmt.Errorf("check later plans: %w", err)
		}
		if later {
			return ErrPlanNotLatest
		}

		days := int(prev.EndDate.Time.Sub(prev.StartDate.Time).Hours()/24) + 1
		start := prev.EndDate.Time.AddDate(0, 0, 1)
		if today := s.today(); today.After(start) {
			start = today
		}
		end := start.AddDate(0, 0, days-1)
		row, err := q.CreateNextDraftForCounselor(ctx, store.CreateNextDraftForCounselorParams{
			StartDate: domain.PgDate(start), EndDate: domain.PgDate(end), PreviousPlanID: prev.ID,
			StudentID: prev.StudentID, CounselorID: counselorID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ClassifyMissingStudent(ctx, q, counselorID, prev.StudentID)
		}
		if err != nil {
			return wrap("create next draft", err)
		}

		tasks, err := q.ListTasksForPlan(ctx, store.ListTasksForPlanParams{PlanID: prev.ID, CounselorID: counselorID})
		if err != nil {
			return fmt.Errorf("list tasks: %w", err)
		}
		subjectIDs := make([]int64, 0, len(tasks))
		for _, t := range tasks {
			subjectIDs = append(subjectIDs, t.SubjectID)
		}
		if _, err := loadSubjects(ctx, q, counselorID, prev.StudentID, subjectIDs); err != nil {
			return err
		}
		if _, err := q.CopyTasksToPlan(ctx, store.CopyTasksToPlanParams{
			ToPlanID: row.ID, FromPlanID: prev.ID, StudentID: prev.StudentID, CounselorID: counselorID,
		}); err != nil {
			return fmt.Errorf("copy tasks: %w", err)
		}
		draftID = row.ID
		return nil
	})
	if errors.Is(err, ErrDraftPlanExists) {
		// A concurrent call created the draft between our read and our insert: return it.
		draftID, existed, err = s.racedDraft(ctx, counselorID, studentID, err)
	}
	if err != nil {
		return NextPlan{}, err
	}
	d, err := s.Detail(ctx, counselorID, draftID)
	if err != nil {
		return NextPlan{}, err
	}
	return NextPlan{PlanDetail: d, AlreadyExisted: existed}, nil
}

// racedDraft reads the draft that won uq_one_draft_plan. If it is already gone (approved or deleted in the
// meantime), the original conflict stands.
func (s *Service) racedDraft(ctx context.Context, counselorID, studentID int64, conflict error) (int64, bool, error) {
	draft, err := s.q.GetDraftPlanForStudent(ctx, store.GetDraftPlanForStudentParams{StudentID: studentID, CounselorID: counselorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, conflict
	}
	if err != nil {
		return 0, false, fmt.Errorf("get draft: %w", err)
	}
	return draft.ID, true, nil
}
