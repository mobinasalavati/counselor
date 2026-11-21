package plans

import (
	"context"
	"fmt"

	"konkoor/internal/domain"
	"konkoor/internal/store"
	"konkoor/internal/txn"
)

// Approve moves a draft to active (spec §9 step 3) and stamps activated_at.
//
// The plan row is locked first, so concurrent approvals serialise and the loser sees a non-draft plan.
// A plan without tasks is refused (spec §6-4: Σ weight would be 0). If the student already has an active
// plan: replaceActive=false answers ErrActivePlanExists; replaceActive=true completes it first and then
// activates the draft, as two ordered statements in one transaction (uq_one_active_plan is checked per
// statement, so the order matters; any failure, including no_plan_overlap, rolls both back).
// The database can still object at the activation (uq_one_active_plan from a concurrent writer,
// no_plan_overlap); both surface as 409 conflicts.
//
// replaceActive completes the old plan with its ORIGINAL end_date, so it only works when the draft starts
// after the old plan's end. A draft that overlaps the plan it would replace fails with ErrPlanOverlap and
// both plans stay as they were (TestApprove_ReplaceIsAtomicWhenTheNewRangeOverlaps); the counselor must
// cancel the old plan first (cancelled plans are excluded from the no_plan_overlap constraint).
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
			if _, err := q.CompleteActivePlanForStudent(ctx, store.CompleteActivePlanForStudentParams{StudentID: p.StudentID, CounselorID: counselorID}); err != nil {
				return wrap("complete active plan", err)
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
