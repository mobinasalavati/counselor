-- Every statement carries the ownership predicate (spec §3-4): a plan is reachable only through a
-- student whose counselor_id matches. study_plans.student_id has the (student_id, start_date) index from
-- migration 00008.

-- Creates a draft only for an owned, non-archived student; zero rows is classified by the service.
-- FOR SHARE OF s keeps the student row locked until commit so a concurrent archive waits for the insert
-- and the is_archived check is not stale by the time the row lands (the insert's own foreign-key lock,
-- FOR KEY SHARE, is too weak: archiving is a FOR NO KEY UPDATE).
-- name: CreateDraftPlanForCounselor :one
INSERT INTO study_plans (student_id, start_date, end_date, status)
SELECT s.id, sqlc.arg(start_date)::date, sqlc.arg(end_date)::date, 'draft'
FROM students s
WHERE s.id = sqlc.arg(student_id) AND s.counselor_id = sqlc.arg(counselor_id) AND s.is_archived = false
FOR SHARE OF s
RETURNING *;

-- The follow-up draft of GenerateNext: CreateDraftPlanForCounselor with previous_plan_id, under the same
-- FOR SHARE OF s guard. The composite previous-plan foreign key keeps the chain inside one student.
-- name: CreateNextDraftForCounselor :one
INSERT INTO study_plans (student_id, start_date, end_date, status, previous_plan_id)
SELECT s.id, sqlc.arg(start_date)::date, sqlc.arg(end_date)::date, 'draft', sqlc.arg(previous_plan_id)::bigint
FROM students s
WHERE s.id = sqlc.arg(student_id) AND s.counselor_id = sqlc.arg(counselor_id) AND s.is_archived = false
FOR SHARE OF s
RETURNING *;

-- The student's draft, if any (uq_one_draft_plan allows at most one).
-- name: GetDraftPlanForStudent :one
SELECT p.* FROM study_plans p
JOIN students s ON s.id = p.student_id
WHERE p.student_id = sqlc.arg(student_id) AND s.counselor_id = sqlc.arg(counselor_id) AND p.status = 'draft';

-- Whether another active or completed plan of the student ends after end_date, i.e. the plan that ends on
-- end_date is not the student's latest real plan.
-- name: HasLaterRealPlan :one
SELECT EXISTS (
  SELECT 1 FROM study_plans p
  JOIN students s ON s.id = p.student_id
  WHERE p.student_id = sqlc.arg(student_id) AND s.counselor_id = sqlc.arg(counselor_id)
    AND p.status IN ('active', 'completed')
    AND p.end_date > sqlc.arg(end_date)::date
    AND p.id <> sqlc.arg(id)
);

-- name: GetPlanForCounselor :one
SELECT p.* FROM study_plans p
JOIN students s ON s.id = p.student_id
WHERE p.id = sqlc.arg(id) AND s.counselor_id = sqlc.arg(counselor_id);

-- Row lock for status changes and date edits. Task edits take FOR SHARE on the same row (tasks.sql), so
-- an approval and a task batch can never interleave.
-- The daily-report upsert (package reporting) takes FOR SHARE on the plan row
-- (LockActivePlanShareForStudent, reports.sql) before comparing the report date with the plan's range.
-- That is required because UpdatePlanDates evaluates its reports-outside-range guard (NOT EXISTS on
-- daily_reports) at statement snapshot and daily_reports has no DB-level range check: without the share
-- lock a report could land outside a range that is being changed concurrently. With it, a date edit
-- waits for an in-flight report (and then sees it), and a report waits for an in-flight edit (and then
-- sees the new range).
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
