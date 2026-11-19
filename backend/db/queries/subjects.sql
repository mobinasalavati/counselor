-- Subjects live at student level and are archived, never deleted (spec §5-2).
-- Ownership is part of each statement; there are no UPDATE aliases because sqlc needs plain table names there.

-- name: CreateSubjectForCounselor :one
-- Share-locks the student row so a concurrent archive waits for the insert, and the is_archived check
-- is not stale by the time the row lands.
INSERT INTO subjects (student_id, name, baseline_level, resource, note)
SELECT s.id, sqlc.arg(name)::text, sqlc.arg(baseline_level)::text, sqlc.narg(resource)::text, sqlc.narg(note)::text
FROM students s
WHERE s.id = sqlc.arg(student_id) AND s.counselor_id = sqlc.arg(counselor_id) AND s.is_archived = false
FOR SHARE OF s
RETURNING *;

-- name: ListSubjectsForStudent :many
SELECT sb.* FROM subjects sb
JOIN students s ON s.id = sb.student_id
WHERE sb.student_id = sqlc.arg(student_id) AND s.counselor_id = sqlc.arg(counselor_id)
  AND sb.is_archived = sqlc.arg(archived)::boolean
ORDER BY sb.name, sb.id;

-- name: UpdateSubjectForCounselor :one
UPDATE subjects SET
  name           = COALESCE(sqlc.narg(name)::text, name),
  baseline_level = COALESCE(sqlc.narg(baseline_level)::text, baseline_level),
  resource       = CASE WHEN sqlc.arg(set_resource)::boolean THEN sqlc.narg(resource)::text ELSE resource END,
  note           = CASE WHEN sqlc.arg(set_note)::boolean THEN sqlc.narg(note)::text ELSE note END
WHERE subjects.id = sqlc.arg(id)
  AND subjects.student_id IN (SELECT s.id FROM students s WHERE s.counselor_id = sqlc.arg(counselor_id))
RETURNING *;

-- name: ArchiveSubjectForCounselor :one
UPDATE subjects SET is_archived = true
WHERE subjects.id = sqlc.arg(id)
  AND subjects.student_id IN (SELECT s.id FROM students s WHERE s.counselor_id = sqlc.arg(counselor_id))
RETURNING *;
