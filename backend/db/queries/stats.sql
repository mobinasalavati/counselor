-- Study statistics (spec 2026-11-23 §6-4). Only active and completed plans count: cancelled plans may overlap
-- real ones and would double-count dates. Every statement is scoped by the student id.

-- name: ListRealPlansForStudentInRange :many
SELECT p.id, p.start_date, p.end_date, p.planned_end_date FROM study_plans p
WHERE p.student_id = sqlc.arg(student_id) AND p.status IN ('active', 'completed')
  AND p.start_date <= sqlc.arg(to_date)::date AND p.end_date >= sqlc.arg(from_date)::date
ORDER BY p.start_date, p.id;

-- name: ListTaskTargetsForPlans :many
SELECT t.plan_id, t.id, t.subject_id, t.task_type, t.unit, t.target_value, t.weight FROM tasks t
WHERE t.plan_id = ANY(sqlc.arg(plan_ids)::bigint[]) AND t.student_id = sqlc.arg(student_id)
ORDER BY t.plan_id, t.id;

-- name: ListRealReportsForStudentInRange :many
SELECT r.id, r.plan_id, r.report_date, r.activity_kind FROM daily_reports r
JOIN study_plans p ON p.id = r.plan_id AND p.student_id = r.student_id
WHERE r.student_id = sqlc.arg(student_id) AND p.status IN ('active', 'completed')
  AND r.report_date BETWEEN sqlc.arg(from_date)::date AND sqlc.arg(to_date)::date
ORDER BY r.report_date, r.id;

-- name: ListStatsProgressForReports :many
SELECT tp.daily_report_id, tp.task_id, t.subject_id, sub.name AS subject_name, t.title, t.task_type, t.unit,
       tp.amount, tp.correct_count, tp.wrong_count, tp.blank_count, tp.minutes
FROM task_progress tp
JOIN daily_reports r ON r.id = tp.daily_report_id
JOIN tasks t ON t.id = tp.task_id
JOIN subjects sub ON sub.id = t.subject_id
WHERE tp.daily_report_id = ANY(sqlc.arg(report_ids)::bigint[]) AND r.student_id = sqlc.arg(student_id)
ORDER BY tp.daily_report_id, tp.task_id;
