-- Every statement carries the ownership predicate (spec §3-4): a plan is reachable only through a
-- student whose counselor_id matches. study_plans.student_id has the (student_id, start_date) index from
-- migration 00008.

-- Creates a draft only for an owned, non-archived student; zero rows is classified by the service.
-- name: CreateDraftPlanForCounselor :one
INSERT INTO study_plans (student_id, start_date, end_date, status)
SELECT s.id, sqlc.arg(start_date)::date, sqlc.arg(end_date)::date, 'draft'
FROM students s
WHERE s.id = sqlc.arg(student_id) AND s.counselor_id = sqlc.arg(counselor_id) AND s.is_archived = false
RETURNING *;

-- name: GetPlanForCounselor :one
SELECT p.* FROM study_plans p
JOIN students s ON s.id = p.student_id
WHERE p.id = sqlc.arg(id) AND s.counselor_id = sqlc.arg(counselor_id);

-- Row lock for status changes and date edits. Task edits take FOR SHARE on the same row (tasks.sql), so
-- an approval and a task batch can never interleave.
-- name: LockPlanForCounselor :one
SELECT p.* FROM study_plans p
JOIN students s ON s.id = p.student_id
WHERE p.id = sqlc.arg(id) AND s.counselor_id = sqlc.arg(counselor_id)
FOR UPDATE OF p;

-- Plan history, newest first (spec §10).
-- name: ListPlansForStudent :many
SELECT p.* FROM study_plans p
JOIN students s ON s.id = p.student_id
WHERE p.student_id = sqlc.arg(student_id) AND s.counselor_id = sqlc.arg(counselor_id)
ORDER BY p.end_date DESC, p.start_date DESC, p.id DESC;

-- Zero rows after a successful lock + status check means an existing daily report would fall outside
-- the new range (spec §3-2: reports must lie inside [start_date, end_date]).
-- name: UpdatePlanDates :one
UPDATE study_plans SET start_date = sqlc.arg(start_date)::date, end_date = sqlc.arg(end_date)::date
WHERE study_plans.id = sqlc.arg(id)
  AND study_plans.status IN ('draft', 'active')
  AND study_plans.student_id IN (SELECT s.id FROM students s WHERE s.counselor_id = sqlc.arg(counselor_id))
  AND NOT EXISTS (
    SELECT 1 FROM daily_reports r
    WHERE r.plan_id = study_plans.id
      AND (r.report_date < sqlc.arg(start_date)::date OR r.report_date > sqlc.arg(end_date)::date))
RETURNING *;
