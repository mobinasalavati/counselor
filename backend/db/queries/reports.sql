-- Student daily reports (spec §11). Every statement is scoped by the student_id taken from the student's
-- session, never from the request body.
-- Lock order for every writer: student row FOR SHARE -> plan row FOR SHARE -> daily_reports row (the
-- upsert's row lock) -> task rows (FOR SHARE, taken by the task_progress trigger).

-- A concurrent archive (FOR NO KEY UPDATE on the student) waits for the report, or the report sees the
-- archive.
-- name: LockStudentShare :one
SELECT s.is_archived FROM students s
WHERE s.id = sqlc.arg(id)
FOR SHARE OF s;

-- Counselor edits and cancels take FOR UPDATE on this row, so they wait for an in-flight report, and a
-- plan cancelled while this statement waits stops matching (the WHERE is re-evaluated after the wait).
-- The report date must be compared with the plan's range only after this lock is held: daily_reports has
-- no range CHECK and UpdatePlanDates evaluates its reports guard at statement snapshot.
-- name: LockActivePlanShareForStudent :one
SELECT p.* FROM study_plans p
WHERE p.student_id = sqlc.arg(student_id) AND p.status = 'active'
FOR SHARE OF p;

-- name: ListTaskTypesForPlan :many
SELECT t.id, t.task_type FROM tasks t
WHERE t.plan_id = sqlc.arg(plan_id) AND t.student_id = sqlc.arg(student_id)
ORDER BY t.id;

-- This is the roadmap's "upsert enforces range, backfill window and active-only": the service checks the
-- same rules first to answer with field errors, and zero rows here means the two disagree. The
-- ON CONFLICT ... DO UPDATE row lock is what serialises two submissions of one day, so it must run
-- before any task_progress write.
-- name: UpsertDailyReport :one
INSERT INTO daily_reports (plan_id, student_id, report_date, note)
SELECT p.id, p.student_id, sqlc.arg(report_date)::date, sqlc.narg(note)::text
FROM study_plans p
WHERE p.id = sqlc.arg(plan_id) AND p.student_id = sqlc.arg(student_id) AND p.status = 'active'
  AND sqlc.arg(report_date)::date BETWEEN p.start_date AND p.end_date
  AND sqlc.arg(report_date)::date BETWEEN sqlc.arg(earliest)::date AND sqlc.arg(today)::date
ON CONFLICT (plan_id, report_date) DO UPDATE SET note = EXCLUDED.note
RETURNING *;

-- Zero rows affected means the task is not one of this student's tasks of this plan.
-- name: UpsertTaskProgress :execrows
INSERT INTO task_progress (plan_id, task_id, daily_report_id, amount, correct_count, wrong_count, blank_count)
SELECT t.plan_id, t.id, sqlc.arg(daily_report_id)::bigint, sqlc.narg(amount)::numeric,
       sqlc.narg(correct_count)::int, sqlc.narg(wrong_count)::int, sqlc.narg(blank_count)::int
FROM tasks t
WHERE t.id = sqlc.arg(task_id) AND t.plan_id = sqlc.arg(plan_id) AND t.student_id = sqlc.arg(student_id)
ON CONFLICT (task_id, daily_report_id) DO UPDATE SET
  amount = EXCLUDED.amount, correct_count = EXCLUDED.correct_count,
  wrong_count = EXCLUDED.wrong_count, blank_count = EXCLUDED.blank_count;

-- Removes the day's progress rows that are not in the submission (a report is a full replacement).
-- Callers MUST pass a non-nil (possibly empty) slice: a NULL array makes the predicate NULL and deletes
-- nothing.
-- name: DeleteTaskProgressExcept :execrows
DELETE FROM task_progress
WHERE daily_report_id = sqlc.arg(daily_report_id) AND plan_id = sqlc.arg(plan_id)
  AND NOT (task_id = ANY(sqlc.arg(keep_task_ids)::bigint[]));

-- name: ListProgressForReports :many
SELECT tp.daily_report_id, tp.task_id, tp.amount, tp.correct_count, tp.wrong_count, tp.blank_count
FROM task_progress tp
JOIN daily_reports r ON r.id = tp.daily_report_id
WHERE tp.daily_report_id = ANY(sqlc.arg(report_ids)::bigint[]) AND r.student_id = sqlc.arg(student_id)
ORDER BY tp.daily_report_id, tp.task_id;
