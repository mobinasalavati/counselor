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
ON CONFLICT (plan_id, report_date) DO UPDATE SET note = EXCLUDED.note, revision=daily_reports.revision+1
RETURNING *;

-- Zero rows affected means the task is not one of this student's tasks of this plan.
-- name: UpsertTaskProgress :execrows
INSERT INTO task_progress (plan_id, task_id, daily_report_id, amount, correct_count, wrong_count, blank_count, minutes)
SELECT t.plan_id, t.id, sqlc.arg(daily_report_id)::bigint, sqlc.narg(amount)::numeric,
       sqlc.narg(correct_count)::int, sqlc.narg(wrong_count)::int, sqlc.narg(blank_count)::int,
       sqlc.narg(minutes)::int
FROM tasks t
WHERE t.id = sqlc.arg(task_id) AND t.plan_id = sqlc.arg(plan_id) AND t.student_id = sqlc.arg(student_id)
ON CONFLICT (task_id, daily_report_id) DO UPDATE SET
  amount = EXCLUDED.amount, correct_count = EXCLUDED.correct_count,
  wrong_count = EXCLUDED.wrong_count, blank_count = EXCLUDED.blank_count,
  minutes = EXCLUDED.minutes;

-- Removes the day's progress rows that are not in the submission (a report is a full replacement).
-- Callers MUST pass a non-nil (possibly empty) slice: a NULL array makes the predicate NULL and deletes
-- nothing.
-- name: DeleteTaskProgressExcept :execrows
DELETE FROM task_progress
WHERE daily_report_id = sqlc.arg(daily_report_id) AND plan_id = sqlc.arg(plan_id)
  AND NOT (task_id = ANY(sqlc.arg(keep_task_ids)::bigint[]));

-- name: ListProgressForReports :many
SELECT tp.daily_report_id, tp.task_id, tp.amount, tp.correct_count, tp.wrong_count, tp.blank_count, tp.minutes
FROM task_progress tp
JOIN daily_reports r ON r.id = tp.daily_report_id
WHERE tp.daily_report_id = ANY(sqlc.arg(report_ids)::bigint[]) AND r.student_id = sqlc.arg(student_id)
ORDER BY tp.daily_report_id, tp.task_id;

-- The student's own active plan, read without a lock: the plan view is a snapshot, and every write path
-- re-checks under its own locks.
-- name: GetActivePlanForStudentSelf :one
SELECT * FROM study_plans
WHERE student_id = sqlc.arg(student_id) AND status = 'active';

-- Each task of the plan with the sum of everything reported against it so far. A task with no progress
-- yields zeros (the LEFT JOIN row has NULLs, and COALESCE makes them 0). The raw amount sum and the three
-- count sums are returned as stored; the service decides which of them applies to the task's type.
-- name: ListTasksWithTotalsForPlan :many
SELECT t.id, t.subject_id, s.name AS subject_name, t.title, t.task_type, t.target_value, t.unit, t.weight,
       COALESCE(SUM(tp.amount), 0)::numeric AS amount_total,
       COALESCE(SUM(tp.correct_count), 0)::bigint AS correct_total,
       COALESCE(SUM(tp.wrong_count), 0)::bigint AS wrong_total,
       COALESCE(SUM(tp.blank_count), 0)::bigint AS blank_total
FROM tasks t
JOIN subjects s ON s.id = t.subject_id
LEFT JOIN task_progress tp ON tp.task_id = t.id
WHERE t.plan_id = sqlc.arg(plan_id) AND t.student_id = sqlc.arg(student_id)
GROUP BY t.id, s.name
ORDER BY t.id;

-- Reports are reached through the student's plans (and also carry the student id themselves), so a report
-- can only be returned when both agree on the student.
-- name: ListReportsForStudentInRange :many
SELECT r.* FROM daily_reports r
JOIN study_plans p ON p.id = r.plan_id
WHERE p.student_id = sqlc.arg(student_id) AND r.student_id = sqlc.arg(student_id)
  AND r.report_date BETWEEN sqlc.arg(from_date)::date AND sqlc.arg(to_date)::date
ORDER BY r.report_date, r.id;

-- A plan's reports for its counselor: the owner is checked in the WHERE (students.counselor_id), and the
-- report must agree with the plan on the student. Any plan status.
-- name: ListReportsForPlanForCounselor :many
SELECT r.* FROM daily_reports r
JOIN study_plans p ON p.id = r.plan_id
JOIN students s ON s.id = p.student_id
WHERE r.plan_id = sqlc.arg(plan_id) AND s.counselor_id = sqlc.arg(counselor_id) AND r.student_id = p.student_id
ORDER BY r.report_date, r.id;

-- The student's plans that were ever active (drafts and plans cancelled as drafts never appear), newest first.
-- name: ListActivatedPlansForStudentSelf :many
SELECT * FROM study_plans
WHERE student_id = sqlc.arg(student_id) AND activated_at IS NOT NULL
ORDER BY start_date DESC, id DESC;

-- name: GetActivatedPlanForStudentSelf :one
SELECT * FROM study_plans
WHERE id = sqlc.arg(id) AND student_id = sqlc.arg(student_id) AND activated_at IS NOT NULL;

-- name: ListReportsForPlanForStudentSelf :many
SELECT r.* FROM daily_reports r
WHERE r.plan_id = sqlc.arg(plan_id) AND r.student_id = sqlc.arg(student_id)
ORDER BY r.report_date, r.id;
