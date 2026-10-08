-- name: CreateCounselor :one
INSERT INTO counselors (email, password_hash, name)
VALUES (sqlc.arg(email), sqlc.arg(password_hash), sqlc.arg(name))
RETURNING id, email, name;

-- name: GetCounselorForLogin :one
SELECT id, email, name, password_hash FROM counselors WHERE email = sqlc.arg(email);

-- name: CreateCounselorSession :exec
INSERT INTO counselor_sessions (token_hash, counselor_id, expires_at)
VALUES (sqlc.arg(token_hash), sqlc.arg(counselor_id), now() + sqlc.arg(ttl_seconds)::int * interval '1 second');

-- Expiry is evaluated by the database clock so session lifetime never depends on app clock skew.
-- name: GetCounselorBySession :one
SELECT c.id, c.email, c.name
FROM counselor_sessions s
JOIN counselors c ON c.id = s.counselor_id
WHERE s.token_hash = sqlc.arg(token_hash) AND s.expires_at > now();

-- name: DeleteCounselorSession :exec
DELETE FROM counselor_sessions WHERE token_hash = sqlc.arg(token_hash);

-- name: DeleteExpiredCounselorSessions :execrows
DELETE FROM counselor_sessions WHERE expires_at <= now();
