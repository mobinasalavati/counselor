-- Reserves one PIN attempt BEFORE the bcrypt comparison, in a single row-locked UPDATE.
-- Concurrent guesses therefore serialise: attempt #5 sets the 15-minute lock and every
-- later attempt matches zero rows. An expired lock restarts the count at 1.
-- Zero rows means: unknown token, archived student, or currently locked.
-- name: ReservePinAttempt :one
UPDATE students SET
  failed_pin_attempts = CASE WHEN pin_locked_until IS NULL THEN failed_pin_attempts + 1 ELSE 1 END,
  pin_locked_until = CASE
    WHEN (CASE WHEN pin_locked_until IS NULL THEN failed_pin_attempts + 1 ELSE 1 END) >= sqlc.arg(max_attempts)::int
    THEN now() + sqlc.arg(lock_seconds)::int * interval '1 second'
    ELSE NULL
  END
WHERE access_token = sqlc.arg(access_token)
  AND is_archived = false
  AND (pin_locked_until IS NULL OR pin_locked_until <= now())
RETURNING id, pin_hash;

-- Only a lock that is still active (database clock) is returned; no row means not locked.
-- name: GetStudentPinLock :one
SELECT pin_locked_until FROM students
WHERE access_token = sqlc.arg(access_token) AND is_archived = false AND pin_locked_until > now();

-- name: ResetPinAttempts :exec
UPDATE students SET failed_pin_attempts = 0, pin_locked_until = NULL WHERE id = sqlc.arg(id);

-- The session is only created while the credentials that were just verified are still the
-- current ones. FOR SHARE makes this wait for a concurrent PIN change / token regeneration /
-- archive (which row-lock the student) and then re-check, so a session can never be created
-- after the credential it was verified against has been replaced. Zero rows affected means
-- the credentials changed in between.
-- name: CreateStudentSession :execrows
INSERT INTO student_sessions (token_hash, student_id, expires_at)
SELECT sqlc.arg(token_hash)::bytea, s.id, now() + sqlc.arg(ttl_seconds)::int * interval '1 second'
FROM students s
WHERE s.id = sqlc.arg(student_id)
  AND s.pin_hash = sqlc.arg(pin_hash)
  AND s.access_token = sqlc.arg(access_token)
  AND s.is_archived = false
FOR SHARE OF s;

-- name: GetStudentBySession :one
SELECT st.id, st.name, st.track, st.grade
FROM student_sessions s
JOIN students st ON st.id = s.student_id
WHERE s.token_hash = sqlc.arg(token_hash) AND s.expires_at > now() AND st.is_archived = false;

-- name: DeleteStudentSession :exec
DELETE FROM student_sessions WHERE token_hash = sqlc.arg(token_hash);

-- name: DeleteExpiredStudentSessions :execrows
DELETE FROM student_sessions WHERE expires_at <= now();

-- Ownership (spec §3-4) is part of the WHERE clause; zero rows affected means 404.
-- name: SetStudentPinForCounselor :execrows
UPDATE students
SET pin_hash = sqlc.arg(pin_hash), failed_pin_attempts = 0, pin_locked_until = NULL
WHERE id = sqlc.arg(student_id) AND counselor_id = sqlc.arg(counselor_id);

-- Regenerating the link also clears the failed-attempt counter and lock, like a PIN change: it is
-- the counselor's recovery action after an attack, and the new link must not open locked.
-- name: RegenerateStudentAccessTokenForCounselor :one
UPDATE students
SET access_token = sqlc.arg(access_token), failed_pin_attempts = 0, pin_locked_until = NULL
WHERE id = sqlc.arg(student_id) AND counselor_id = sqlc.arg(counselor_id)
RETURNING access_token;

-- name: DeleteStudentSessionsForCounselor :execrows
DELETE FROM student_sessions ss
USING students s
WHERE ss.student_id = s.id AND s.id = sqlc.arg(student_id) AND s.counselor_id = sqlc.arg(counselor_id);
