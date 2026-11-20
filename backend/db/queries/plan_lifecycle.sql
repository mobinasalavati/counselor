-- Status changes. The service locks the plan row first (LockPlanForCounselor) and checks the
-- transition; the WHERE clauses repeat the status guard and the ownership predicate as defence in depth.
-- activated_at / completed_at are set here, in the same statement as status, because no constraint ties them together.

-- name: CountTasksForPlan :one
SELECT count(*) FROM tasks
WHERE plan_id = sqlc.arg(plan_id)
  AND student_id IN (SELECT s.id FROM students s WHERE s.counselor_id = sqlc.arg(counselor_id));

-- Step 1 of a replacing approval: complete the student's current active plan. Must run BEFORE the
-- activation, because uq_one_active_plan is checked per statement.
-- name: CompleteActivePlanForStudent :execrows
UPDATE study_plans SET status = 'completed', completed_at = now()
WHERE study_plans.student_id = sqlc.arg(student_id)
  AND study_plans.status = 'active'
  AND study_plans.student_id IN (SELECT s.id FROM students s WHERE s.counselor_id = sqlc.arg(counselor_id));

-- Step 2: activate the draft. May raise uq_one_active_plan (23505) or no_plan_overlap (23P01).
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
