-- Status changes. The service locks the plan row first (LockPlanForCounselor) and checks the
-- transition; the WHERE clauses repeat the status guard and the ownership predicate as defence in depth.
-- activated_at / completed_at are set here, in the same statement as status, because no constraint ties them together.

-- name: CountTasksForPlan :one
SELECT count(*) FROM tasks
WHERE plan_id = sqlc.arg(plan_id)
  AND student_id IN (SELECT s.id FROM students s WHERE s.counselor_id = sqlc.arg(counselor_id));

-- The active plan a replacing approval must close, row-locked (FOR UPDATE, taken after the draft's lock).
-- Report upserts hold this row FOR SHARE, so the approval waits for an in-flight report and then counts it.
-- name: LockActivePlanForStudentUpdate :one
SELECT p.* FROM study_plans p
JOIN students s ON s.id = p.student_id
WHERE p.student_id = sqlc.arg(student_id) AND p.status = 'active' AND s.counselor_id = sqlc.arg(counselor_id)
FOR UPDATE OF p;

-- Completes a locked active plan at cutoff (Complete: today; a replacing approval: min(today, draft start - 1)).
-- Cutoff rule: end_date becomes LEAST(end_date, cutoff), so a plan closed early stores the range it really
-- ran; the caller has already refused cutoff < start_date. A report dated after the cutoff would fall
-- outside that range, so the NOT EXISTS guard makes the statement match no row (-> reports_outside_range).
-- planned_end_date rule: it keeps the original end_date only when the cutoff shortens the range, and stays
-- NULL otherwise. Every right-hand side of SET sees the OLD row, so planned_end_date gets the pre-close
-- end_date even though end_date is assigned in the same statement. This is the only statement that writes
-- planned_end_date (study_plans_planned_end_date_check: NULL, or completed with planned_end_date > end_date).
-- name: CompletePlanForCounselor :one
UPDATE study_plans SET
  status = 'completed',
  completed_at = now(),
  planned_end_date = CASE WHEN sqlc.arg(cutoff)::date < study_plans.end_date THEN study_plans.end_date END,
  end_date = LEAST(study_plans.end_date, sqlc.arg(cutoff)::date)
WHERE study_plans.id = sqlc.arg(id)
  AND study_plans.status = 'active'
  AND study_plans.student_id IN (SELECT s.id FROM students s WHERE s.counselor_id = sqlc.arg(counselor_id))
  AND NOT EXISTS (
    SELECT 1 FROM daily_reports r
    WHERE r.plan_id = study_plans.id AND r.report_date > sqlc.arg(cutoff)::date)
RETURNING *;

-- Activates the draft (after a replacing approval has completed the old plan: uq_one_active_plan is checked
-- per statement, so the order matters). May raise uq_one_active_plan (23505) or no_plan_overlap (23P01).
-- name: ActivatePlanForCounselor :one
UPDATE study_plans SET status = 'active', activated_at = now()
WHERE study_plans.id = sqlc.arg(id)
  AND study_plans.status = 'draft'
  AND study_plans.student_id IN (SELECT s.id FROM students s WHERE s.counselor_id = sqlc.arg(counselor_id))
RETURNING *;

-- name: CancelPlanForCounselor :one
UPDATE study_plans SET status = 'cancelled'
WHERE study_plans.id = sqlc.arg(id)
  AND study_plans.status IN ('draft', 'active')
  AND study_plans.student_id IN (SELECT s.id FROM students s WHERE s.counselor_id = sqlc.arg(counselor_id))
RETURNING *;

-- Tasks, reports and analyses cascade; a plan that is another plan's previous_plan_id raises 23503.
-- name: DeleteDraftPlanForCounselor :execrows
DELETE FROM study_plans
WHERE study_plans.id = sqlc.arg(id)
  AND study_plans.status = 'draft'
  AND study_plans.student_id IN (SELECT s.id FROM students s WHERE s.counselor_id = sqlc.arg(counselor_id));
