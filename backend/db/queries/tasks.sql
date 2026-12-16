-- Task mutations serialize on the plan row, also excluding report writes (FOR SHARE) and lifecycle changes.
-- This keeps report-preservation checks and the active plan's minimum task count valid until commit.

-- name: LockPlanForTaskMutation :one
SELECT p.* FROM study_plans p
JOIN students s ON s.id = p.student_id
WHERE p.id = sqlc.arg(id) AND s.counselor_id = sqlc.arg(counselor_id)
FOR UPDATE OF p;

-- name: LockTaskPlanForMutation :one
SELECT p.* FROM tasks t
JOIN study_plans p ON p.id = t.plan_id
JOIN students s ON s.id = p.student_id
WHERE t.id = sqlc.arg(task_id) AND s.counselor_id = sqlc.arg(counselor_id)
FOR UPDATE OF p;

-- FOR SHARE OF sb keeps the subject rows unarchivable until commit, so a task cannot land on a subject that a
-- concurrent archive (a single UPDATE, which then waits for this transaction) is retiring. It is taken after the
-- plan row lock and archiving takes no plan lock, so there is no lock-order cycle.
-- name: ListSubjectsByIDsForStudent :many
SELECT sb.id, sb.is_archived FROM subjects sb
JOIN students s ON s.id = sb.student_id
WHERE sb.id = ANY(sqlc.arg(ids)::bigint[]) AND sb.student_id = sqlc.arg(student_id) AND s.counselor_id = sqlc.arg(counselor_id)
ORDER BY sb.id
FOR SHARE OF sb;

-- source keeps its column default ('counselor'): clients can never create 'ai' tasks (spec §5-2).
-- name: InsertTask :one
INSERT INTO tasks (plan_id, student_id, subject_id, title, task_type, target_value, unit, weight)
VALUES (sqlc.arg(plan_id), sqlc.arg(student_id), sqlc.arg(subject_id), sqlc.arg(title), sqlc.arg(task_type),
        sqlc.arg(target_value), sqlc.arg(unit), sqlc.arg(weight))
RETURNING id;

-- Copies a plan's tasks whose subject is not archived into another plan of the same student, in task id
-- order. task_ids/targets are parallel arrays of the AI-suggested (already clamped) targets: a task listed
-- there gets that target and source 'ai'; every other copied task keeps its target and 'counselor'. The
-- caller holds the subjects FOR SHARE (ListSubjectsByIDsForStudent), so the archived filter cannot go stale
-- before commit.
-- name: CopyTasksToPlanWithTargets :execrows
INSERT INTO tasks (plan_id, student_id, subject_id, title, task_type, target_value, unit, weight, source)
SELECT sqlc.arg(to_plan_id)::bigint, t.student_id, t.subject_id, t.title, t.task_type,
       COALESCE(s.target, t.target_value), t.unit, t.weight,
       CASE WHEN s.task_id IS NULL THEN 'counselor' ELSE 'ai' END
FROM tasks t
JOIN subjects sub ON sub.id = t.subject_id AND sub.is_archived = false
JOIN students st ON st.id = t.student_id
LEFT JOIN (
  SELECT a.task_id, b.target
  FROM unnest(sqlc.arg(task_ids)::bigint[]) WITH ORDINALITY AS a(task_id, n)
  JOIN unnest(sqlc.arg(targets)::numeric[]) WITH ORDINALITY AS b(target, n) ON b.n = a.n
) AS s ON s.task_id = t.id
WHERE t.plan_id = sqlc.arg(from_plan_id) AND t.student_id = sqlc.arg(student_id) AND st.counselor_id = sqlc.arg(counselor_id)
ORDER BY t.id;

-- FOR NO KEY UPDATE: the row is read to be merged with a patch and written back whole, so concurrent patches
-- of one task (and a patch racing a delete) must queue here instead of overwriting each other. It is taken after
-- the plan row lock, and nothing locks a task and then its plan, so there is no cycle.
-- name: GetTaskInPlan :one
SELECT * FROM tasks
WHERE tasks.id = sqlc.arg(id) AND tasks.plan_id = sqlc.arg(plan_id)
  AND tasks.student_id IN (SELECT s.id FROM students s WHERE s.counselor_id = sqlc.arg(counselor_id))
FOR NO KEY UPDATE OF tasks;

-- name: UpdateTaskFields :execrows
UPDATE tasks SET
  subject_id   = sqlc.arg(subject_id),
  title        = sqlc.arg(title),
  task_type    = sqlc.arg(task_type),
  target_value = sqlc.arg(target_value),
  unit         = sqlc.arg(unit),
  weight       = sqlc.arg(weight)
WHERE tasks.id = sqlc.arg(id) AND tasks.plan_id = sqlc.arg(plan_id)
  AND tasks.student_id IN (SELECT s.id FROM students s WHERE s.counselor_id = sqlc.arg(counselor_id));

-- name: DeleteTaskInPlan :execrows
DELETE FROM tasks
WHERE tasks.id = sqlc.arg(id) AND tasks.plan_id = sqlc.arg(plan_id)
  AND tasks.student_id IN (SELECT s.id FROM students s WHERE s.counselor_id = sqlc.arg(counselor_id));

-- The caller holds the plan FOR UPDATE, excluding student report writes before checking this.
-- name: TaskHasReports :one
SELECT EXISTS (
  SELECT 1 FROM task_progress WHERE task_id = sqlc.arg(task_id) AND plan_id = sqlc.arg(plan_id)
);

-- name: ListTasksForPlan :many
SELECT t.id, t.plan_id, t.subject_id, sb.name AS subject_name, t.title, t.task_type, t.target_value,
       t.unit, t.weight, t.source
FROM tasks t
JOIN subjects sb ON sb.id = t.subject_id AND sb.student_id = t.student_id
JOIN students s ON s.id = t.student_id
WHERE t.plan_id = sqlc.arg(plan_id) AND s.counselor_id = sqlc.arg(counselor_id)
ORDER BY t.id;

-- ListTasksForPlan plus what has been reported against each task: the four totals are zero for a task with no
-- progress (the LEFT JOIN row is NULL, COALESCE makes it 0). The service decides which total applies to the
-- task's type. Ownership is in the WHERE (students.counselor_id), like ListTasksForPlan.
-- name: ListTasksWithTotalsForCounselor :many
SELECT t.id, t.plan_id, t.subject_id, sb.name AS subject_name, t.title, t.task_type, t.target_value,
       t.unit, t.weight, t.source,
       COALESCE(SUM(tp.amount), 0)::numeric AS amount_total,
       COALESCE(SUM(tp.correct_count), 0)::bigint AS correct_total,
       COALESCE(SUM(tp.wrong_count), 0)::bigint AS wrong_total,
       COALESCE(SUM(tp.blank_count), 0)::bigint AS blank_total
FROM tasks t
JOIN subjects sb ON sb.id = t.subject_id AND sb.student_id = t.student_id
JOIN students s ON s.id = t.student_id
LEFT JOIN task_progress tp ON tp.task_id = t.id
WHERE t.plan_id = sqlc.arg(plan_id) AND s.counselor_id = sqlc.arg(counselor_id)
GROUP BY t.id, sb.name
ORDER BY t.id;
