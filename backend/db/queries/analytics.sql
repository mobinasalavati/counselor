-- Deterministic plan analysis (spec §6). Every statement is read-only except the two inserts, and every
-- statement carries the counselor ownership predicate (students.counselor_id) in its WHERE, so another
-- counselor's data is simply absent.
-- The previous plan of a subject is chosen by end_date, never by study_plans.previous_plan_id: the
-- replace_active path never sets that column. Archived subjects are included everywhere.

-- Per task of the given plans: the task's static facts and the sum of everything reported against it. A
-- LEFT JOIN row without progress yields zeros. The raw sums are returned as stored, so a study task has
-- zero correct/wrong/blank totals and a test task has a zero amount total (the progress shape CHECK
-- guarantees the unused columns are NULL).
-- name: ListTaskFactsForPlans :many
SELECT t.plan_id, t.id, t.subject_id, sub.name AS subject_name, sub.baseline_level, t.task_type,
       t.target_value, t.weight,
       COALESCE(SUM(tp.amount), 0)::numeric AS amount_total,
       COALESCE(SUM(tp.correct_count), 0)::bigint AS correct_total,
       COALESCE(SUM(tp.wrong_count), 0)::bigint AS wrong_total,
       COALESCE(SUM(tp.blank_count), 0)::bigint AS blank_total
FROM tasks t
JOIN study_plans p ON p.id = t.plan_id
JOIN students st ON st.id = p.student_id
JOIN subjects sub ON sub.id = t.subject_id
LEFT JOIN task_progress tp ON tp.task_id = t.id
WHERE t.plan_id = ANY(sqlc.arg(plan_ids)::bigint[]) AND st.counselor_id = sqlc.arg(counselor_id)
GROUP BY t.id, sub.id
ORDER BY t.plan_id, t.id;

-- Distinct report days per plan up to and including up_to, and the latest of those days. A plan without any
-- report has no row.
-- name: CountReportedDaysForPlans :many
SELECT r.plan_id, COUNT(DISTINCT r.report_date)::bigint AS reported_days,
       MAX(r.report_date)::date AS last_report_date
FROM daily_reports r
JOIN study_plans p ON p.id = r.plan_id
JOIN students st ON st.id = p.student_id
WHERE r.plan_id = ANY(sqlc.arg(plan_ids)::bigint[]) AND st.counselor_id = sqlc.arg(counselor_id)
  AND r.report_date <= sqlc.arg(up_to)::date
GROUP BY r.plan_id
ORDER BY r.plan_id;

-- For each given subject, the student's latest completed plan that ended before `before` and has a task of
-- that subject (end_date DESC, id DESC), with the raw sums of that plan's test tasks of the subject. A plan
-- holding only study tasks of the subject still counts as the previous plan and yields zero sums (its
-- score is then NULL). A subject without such a plan has no row.
-- name: ListPreviousSubjectSums :many
WITH prev AS (
  SELECT DISTINCT ON (t.subject_id) t.subject_id, p.id AS plan_id
  FROM tasks t
  JOIN study_plans p ON p.id = t.plan_id
  JOIN students st ON st.id = p.student_id
  WHERE p.student_id = sqlc.arg(student_id) AND st.counselor_id = sqlc.arg(counselor_id)
    AND p.status = 'completed' AND p.end_date < sqlc.arg(before)::date
    AND t.subject_id = ANY(sqlc.arg(subject_ids)::bigint[])
  ORDER BY t.subject_id, p.end_date DESC, p.id DESC
)
SELECT prev.subject_id, prev.plan_id,
       COALESCE(SUM(tp.correct_count), 0)::bigint AS correct,
       COALESCE(SUM(tp.wrong_count), 0)::bigint AS wrong,
       COALESCE(SUM(tp.blank_count), 0)::bigint AS blank
FROM prev
LEFT JOIN tasks t ON t.plan_id = prev.plan_id AND t.subject_id = prev.subject_id AND t.task_type = 'test'
LEFT JOIN task_progress tp ON tp.task_id = t.id
GROUP BY prev.subject_id, prev.plan_id
ORDER BY prev.subject_id;

-- Zero rows affected means the plan is not a completed plan of this counselor. ai_status is 'pending' when the
-- notes are still to be written (AI enabled) and 'skipped' when there will be none; the other AI columns stay
-- at their defaults.
-- name: InsertPlanAnalysis :execrows
INSERT INTO plan_analyses (plan_id, overall_completion_pct, adherence_pct, reported_days, plan_days, ai_status)
SELECT p.id, sqlc.arg(overall_completion_pct)::numeric, sqlc.arg(adherence_pct)::numeric,
       sqlc.arg(reported_days)::int, sqlc.arg(plan_days)::int, sqlc.arg(ai_status)::text
FROM study_plans p
JOIN students s ON s.id = p.student_id
WHERE p.id = sqlc.arg(plan_id) AND s.counselor_id = sqlc.arg(counselor_id) AND p.status = 'completed';

-- Zero rows affected means the plan is not a completed plan of this counselor, or the subject is not one of
-- the plan's student's subjects.
-- name: InsertPlanSubjectAnalysis :execrows
INSERT INTO plan_subject_analyses (plan_id, subject_id, completion_pct, score_pct, attempted_total, trend, priority)
SELECT p.id, sub.id, sqlc.arg(completion_pct)::numeric, sqlc.narg(score_pct)::numeric,
       sqlc.arg(attempted_total)::int, sqlc.arg(trend)::text, sqlc.arg(priority)::text
FROM study_plans p
JOIN students s ON s.id = p.student_id
JOIN subjects sub ON sub.id = sqlc.arg(subject_id) AND sub.student_id = p.student_id
WHERE p.id = sqlc.arg(plan_id) AND s.counselor_id = sqlc.arg(counselor_id) AND p.status = 'completed';

-- name: GetPlanAnalysisForCounselor :one
SELECT a.plan_id, a.overall_completion_pct, a.adherence_pct, a.reported_days, a.plan_days,
       a.ai_summary, a.ai_status, a.generated_at, a.regenerated_count, p.planned_end_date
FROM plan_analyses a
JOIN study_plans p ON p.id = a.plan_id
JOIN students s ON s.id = p.student_id
WHERE a.plan_id = sqlc.arg(plan_id) AND s.counselor_id = sqlc.arg(counselor_id);

-- name: ListPlanSubjectAnalysesForCounselor :many
SELECT psa.subject_id, sub.name AS subject_name, sub.baseline_level, psa.completion_pct, psa.score_pct,
       psa.attempted_total, psa.trend, psa.priority, psa.ai_notes
FROM plan_subject_analyses psa
JOIN study_plans p ON p.id = psa.plan_id
JOIN students s ON s.id = p.student_id
JOIN subjects sub ON sub.id = psa.subject_id
WHERE psa.plan_id = sqlc.arg(plan_id) AND s.counselor_id = sqlc.arg(counselor_id)
ORDER BY psa.subject_id;

-- The counselor's dashboard: one row per non-archived student with their active plan, if any (archived
-- students are left out even when a plan is still active). The plan columns are NULL without an active plan.
-- name: ListDashboardStudents :many
SELECT s.id AS student_id, s.name, s.track, s.grade, s.target_rank, s.exam_date,
       p.id AS plan_id, p.start_date, p.end_date
FROM students s
LEFT JOIN study_plans p ON p.student_id = s.id AND p.status = 'active'
WHERE s.counselor_id = sqlc.arg(counselor_id) AND NOT s.is_archived
ORDER BY s.name, s.id;

-- The completed plans of an owned student that have at least one task of the subject, oldest first.
-- name: ListCompletedPlansWithSubject :many
SELECT p.* FROM study_plans p
JOIN students s ON s.id = p.student_id
WHERE p.student_id = sqlc.arg(student_id) AND s.counselor_id = sqlc.arg(counselor_id)
  AND p.status = 'completed'
  AND EXISTS (SELECT 1 FROM tasks t WHERE t.plan_id = p.id AND t.subject_id = sqlc.arg(subject_id))
ORDER BY p.end_date, p.id;

-- The name of a subject of an owned student (archived subjects included). No row: the subject is not
-- that student's, or the student is not the counselor's.
-- name: GetOwnedSubjectOfStudent :one
SELECT sub.name FROM subjects sub
JOIN students s ON s.id = sub.student_id
WHERE sub.id = sqlc.arg(subject_id) AND sub.student_id = sqlc.arg(student_id)
  AND s.counselor_id = sqlc.arg(counselor_id);
