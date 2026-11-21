-- Task mutations lock the owning plan row FOR SHARE, so they run concurrently with each other but never
-- interleave with an approval (which locks the same row FOR UPDATE). The service then checks status = 'draft'.

-- name: LockPlanShareForCounselor :one
SELECT p.* FROM study_plans p
JOIN students s ON s.id = p.student_id
WHERE p.id = sqlc.arg(id) AND s.counselor_id = sqlc.arg(counselor_id)
FOR SHARE OF p;

-- name: LockTaskPlanShareForCounselor :one
SELECT p.* FROM tasks t
JOIN study_plans p ON p.id = t.plan_id
JOIN students s ON s.id = p.student_id
WHERE t.id = sqlc.arg(task_id) AND s.counselor_id = sqlc.arg(counselor_id)
FOR SHARE OF p;

-- name: ListSubjectsByIDsForStudent :many
SELECT sb.id, sb.is_archived FROM subjects sb
JOIN students s ON s.id = sb.student_id
WHERE sb.id = ANY(sqlc.arg(ids)::bigint[]) AND sb.student_id = sqlc.arg(student_id) AND s.counselor_id = sqlc.arg(counselor_id);

-- source keeps its column default ('counselor'): clients can never create 'ai' tasks (spec §5-2).
-- name: InsertTask :one
INSERT INTO tasks (plan_id, student_id, subject_id, title, task_type, target_value, unit, weight)
VALUES (sqlc.arg(plan_id), sqlc.arg(student_id), sqlc.arg(subject_id), sqlc.arg(title), sqlc.arg(task_type),
        sqlc.arg(target_value), sqlc.arg(unit), sqlc.arg(weight))
RETURNING id;

-- name: GetTaskInPlan :one
SELECT * FROM tasks
WHERE tasks.id = sqlc.arg(id) AND tasks.plan_id = sqlc.arg(plan_id)
  AND tasks.student_id IN (SELECT s.id FROM students s WHERE s.counselor_id = sqlc.arg(counselor_id));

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

-- name: ListTasksForPlan :many
SELECT t.id, t.plan_id, t.subject_id, sb.name AS subject_name, t.title, t.task_type, t.target_value,
       t.unit, t.weight, t.source
FROM tasks t
JOIN subjects sb ON sb.id = t.subject_id AND sb.student_id = t.student_id
JOIN students s ON s.id = t.student_id
WHERE t.plan_id = sqlc.arg(plan_id) AND s.counselor_id = sqlc.arg(counselor_id)
ORDER BY t.id;
