-- Ownership (spec §3-4) is part of every WHERE clause. The student's pin_hash and the
-- failed-attempt counter are never selected by these queries; access_token only by the detail query.

-- A new student is never archived or locked, so the returned row is the whole counselor-facing profile
-- (no second read that could fail after the one-time PIN exists).
-- name: CreateStudent :one
INSERT INTO students (counselor_id, name, track, grade, target_rank, exam_date, access_token, pin_hash)
VALUES (sqlc.arg(counselor_id), sqlc.arg(name), sqlc.arg(track), sqlc.arg(grade),
        sqlc.narg(target_rank), sqlc.narg(exam_date), sqlc.arg(access_token), sqlc.arg(pin_hash))
RETURNING id, name, track, grade, target_rank, exam_date, is_archived, created_at;

-- pin_locked is evaluated by the database clock (like the lock itself, spec §7-3).
-- updated_at is deliberately not selected: ReservePinAttempt bumps it on every PIN attempt.
-- name: GetStudentForCounselor :one
SELECT id, name, track, grade, target_rank, exam_date, access_token, is_archived, created_at,
       pin_locked_until,
       (pin_locked_until IS NOT NULL AND pin_locked_until > now())::boolean AS pin_locked
FROM students
WHERE id = sqlc.arg(id) AND counselor_id = sqlc.arg(counselor_id);

-- name: ListStudentsForCounselor :many
SELECT s.id, s.name, s.track, s.grade, s.target_rank, s.exam_date, s.is_archived, s.created_at,
       s.pin_locked_until,
       (s.pin_locked_until IS NOT NULL AND s.pin_locked_until > now())::boolean AS pin_locked,
       p.id AS active_plan_id, p.start_date AS active_plan_start_date,
       p.end_date AS active_plan_end_date, p.activated_at AS active_plan_activated_at
FROM students s
LEFT JOIN study_plans p ON p.student_id = s.id AND p.status = 'active'
WHERE s.counselor_id = sqlc.arg(counselor_id) AND s.is_archived = sqlc.arg(archived)::boolean
ORDER BY s.name, s.id;

-- A NULL argument leaves the column alone, except target_rank / exam_date, which can be cleared:
-- their set_* flag says "the key was present", and a NULL value then clears the column.
-- name: UpdateStudentForCounselor :one
UPDATE students SET
  name        = COALESCE(sqlc.narg(name)::text, name),
  track       = COALESCE(sqlc.narg(track)::text, track),
  grade       = COALESCE(sqlc.narg(grade)::text, grade),
  target_rank = CASE WHEN sqlc.arg(set_target_rank)::boolean THEN sqlc.narg(target_rank)::int ELSE target_rank END,
  exam_date   = CASE WHEN sqlc.arg(set_exam_date)::boolean THEN sqlc.narg(exam_date)::date ELSE exam_date END
WHERE id = sqlc.arg(id) AND counselor_id = sqlc.arg(counselor_id)
RETURNING id;

-- name: ArchiveStudentForCounselor :execrows
UPDATE students SET is_archived = true
WHERE id = sqlc.arg(id) AND counselor_id = sqlc.arg(counselor_id);

-- name: GetActivePlanForStudent :one
SELECT p.id, p.start_date, p.end_date, p.activated_at
FROM study_plans p
JOIN students s ON s.id = p.student_id
WHERE p.student_id = sqlc.arg(student_id) AND s.counselor_id = sqlc.arg(counselor_id) AND p.status = 'active';

-- Used only to explain an empty result of an ownership-scoped INSERT ... SELECT (not found vs archived).
-- name: GetOwnedStudentState :one
SELECT is_archived FROM students
WHERE id = sqlc.arg(id) AND counselor_id = sqlc.arg(counselor_id);
