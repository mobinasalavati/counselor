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

// Approve moves a draft to active (spec §9 step 3) and stamps activated_at.
//
// The plan row is locked first, so concurrent approvals serialise and the loser sees a non-draft plan.
// A plan without tasks is refused (spec §6-4: Σ weight would be 0). If the student already has an active
// plan: replaceActive=false answers ErrActivePlanExists; replaceActive=true completes it first and then
// activates the draft, in one transaction (uq_one_active_plan is checked per statement, so the order
// matters; any failure rolls both back). The database can still object at the activation
// (uq_one_active_plan from a concurrent writer, no_plan_overlap with a completed plan); both surface as 409
// conflicts.
//
// replaceActive closes the old plan through the same routine as Complete (completeLocked) at a cutoff:
// if the old plan has started (today >= its start_date) the cutoff is min(today, draft start_date - 1); if
// it has not started yet (it never ran, so it has no reports) the cutoff is draft start_date - 1. The old
// plan's end_date becomes min(end_date, cutoff), so its range ends before the draft starts and
// no_plan_overlap is satisfied; when that shortens the range the original end is kept in planned_end_date,
// and the old plan's analysis is stored (a never-run plan gets 0 reported days). Refusals, with nothing
// changed: a cutoff before the old plan's start_date answers ErrPlanOverlap, and the counselor cancels the
// old plan instead. In both cases that happens exactly when the draft starts on or before the old plan's
// first day (a started plan has today >= start_date, so only draft start_date - 1 can fall below it). A
// report of the old plan dated after the cutoff (a draft starting today or earlier) answers
// ErrReportsOutsideRange. Without an active plan replaceActive is a plain approval.
//
// Lock order: the draft FOR UPDATE, then the student's active plan FOR UPDATE
// (LockActivePlanForStudentUpdate). Report upserts hold the active plan FOR SHARE, so an in-flight report
// is waited for and counted in the old plan's analysis.
//
// A plan that is not a draft answers ErrPlanNotDraft with Details {"status": <current status>}.
// When the student has an active plan and replaceActive is false, ErrActivePlanExists wins over an overlap
// of the two ranges: precedence follows PostgreSQL's index check order (TestApprove_ActivePlanExistsWinsOverOverlapWhenNotReplacing).
//
// A draft of an archived student cannot be approved, with or without replaceActive: ErrStudentArchived
// (TestApprove_ArchivedStudentIsRefused). The check runs after the not-a-draft check (a completed plan of an
// archived student still answers ErrPlanNotDraft) and before the empty-plan check (an empty draft of an
// archived student answers ErrStudentArchived). The students row is read without a lock: a concurrent
// archive that commits after the read can let this one approval through, which is acceptable because
// archiving never touches plans and the plan can be cancelled afterwards. Cancel and Delete are not
// affected by the archived flag.
func (s *Service) Approve(ctx context.Context, counselorID, id int64, replaceActive bool) (Plan, error) {
	var out Plan
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		p, err := lockPlan(ctx, q, counselorID, id)
		if err != nil {
			return err
		}
		if !CanTransition(p.Status, StatusActive) {
			return ErrPlanNotDraft.With(map[string]any{"status": p.Status})
		}
		archived, err := q.GetOwnedStudentState(ctx, store.GetOwnedStudentStateParams{ID: p.StudentID, CounselorID: counselorID})
		if err != nil {
			return fmt.Errorf("check student: %w", err)
		}
		if archived {
			return domain.ErrStudentArchived
		}
		n, err := q.CountTasksForPlan(ctx, store.CountTasksForPlanParams{PlanID: p.ID, CounselorID: counselorID})
		if err != nil {
			return fmt.Errorf("count tasks: %w", err)
		}
		if n == 0 {
			return ErrPlanEmpty
		}
		if replaceActive {
			if err := s.closeActiveForReplacement(ctx, q, counselorID, p); err != nil {
				return err
			}
		}
		row, err := q.ActivatePlanForCounselor(ctx, store.ActivatePlanForCounselorParams{ID: p.ID, CounselorID: counselorID})
		if err != nil {
			return wrap("activate plan", err)
		}
		out = planView(row)
		return nil
	})
	if err != nil {
		return Plan{}, err
	}
	return out, nil
}

// closeActiveForReplacement completes the student's active plan, if there is one, at
// the cutoff described in Approve before the locked draft is activated.
func (s *Service) closeActiveForReplacement(ctx context.Context, q *store.Queries, counselorID int64, draft store.StudyPlan) error {
	active, err := q.LockActivePlanForStudentUpdate(ctx, store.LockActivePlanForStudentUpdateParams{
		StudentID: draft.StudentID, CounselorID: counselorID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // nothing to replace
	}
	if err != nil {
		return fmt.Errorf("lock active plan: %w", err)
	}
	// A started plan closes at min(today, draft start - 1). A plan that has not started yet never ran (no
	// report can exist), so today does not bound it: it closes at the day before the draft.
	cutoff := draft.StartDate.Time.AddDate(0, 0, -1)
	if today := s.today(); !today.Before(active.StartDate.Time) && today.Before(cutoff) {
		cutoff = today
	}
	if cutoff.Before(active.StartDate.Time) {
		return ErrPlanOverlap
	}
	_, _, err = s.completeLocked(ctx, q, counselorID, active, cutoff)
	return err
}

// Cancel moves a draft or active plan to cancelled (spec §10). Cancelled plans keep their history.
// A completed or cancelled plan answers ErrPlanNotCancellable with Details {"status": <current status>}.
func (s *Service) Cancel(ctx context.Context, counselorID, id int64) (Plan, error) {
	var out Plan
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		p, err := lockPlan(ctx, q, counselorID, id)
		if err != nil {
			return err
		}
		if !CanTransition(p.Status, StatusCancelled) {
			return ErrPlanNotCancellable.With(map[string]any{"status": p.Status})
		}
		row, err := q.CancelPlanForCounselor(ctx, store.CancelPlanForCounselorParams{ID: p.ID, CounselorID: counselorID})
		if err != nil {
			return wrap("cancel plan", err)
		}
		out = planView(row)
		return nil
	})
	if err != nil {
		return Plan{}, err
	}
	return out, nil
}

// Delete removes a draft plan and, by cascade, its tasks (spec §10: drafts only). A plan that another
// plan references through previous_plan_id is ErrPlanReferenced; cancel it instead.
func (s *Service) Delete(ctx context.Context, counselorID, id int64) error {
	return txn.Run(ctx, s.pool, func(q *store.Queries) error {
		p, err := lockPlan(ctx, q, counselorID, id)
		if err != nil {
			return err
		}
		if p.Status != StatusDraft {
			return ErrPlanNotDraft
		}
		n, err := q.DeleteDraftPlanForCounselor(ctx, store.DeleteDraftPlanForCounselorParams{ID: p.ID, CounselorID: counselorID})
		if err != nil {
			if isReferencedPlanViolation(err) {
				return ErrPlanReferenced
			}
			return wrap("delete plan", err)
		}
		if n == 0 {
			return fmt.Errorf("plan %d was locked as a draft but not deleted", p.ID)
		}
		return nil
	})
}
