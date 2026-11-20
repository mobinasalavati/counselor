package plans

import (
	"context"
	"fmt"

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
// The student's archived flag is deliberately not consulted: see TestApprove_AnExistingDraftOfAnArchivedStudentCanStillBeApproved
// (open product decision).
func (s *Service) Approve(ctx context.Context, counselorID, id int64, replaceActive bool) (Plan, error) {
	var out Plan
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		p, err := lockPlan(ctx, q, counselorID, id)
		if err != nil {
			return err
		}
		if !CanTransition(p.Status, StatusActive) {
			return ErrPlanNotDraft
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
func (s *Service) Cancel(ctx context.Context, counselorID, id int64) (Plan, error) {
	var out Plan
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		p, err := lockPlan(ctx, q, counselorID, id)
		if err != nil {
			return err
		}
		if !CanTransition(p.Status, StatusCancelled) {
			return ErrPlanNotCancellable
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
			return wrap("delete plan", err)
		}
		if n == 0 {
			return fmt.Errorf("plan %d was locked as a draft but not deleted", p.ID)
		}
		return nil
	})
}
