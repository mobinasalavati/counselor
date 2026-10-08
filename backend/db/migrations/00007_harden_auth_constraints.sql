-- +goose Up

-- counselors.email is a case-sensitive UNIQUE; the application lowercases on write and
-- lookup, and the database now refuses anything else so the per-email login limit and
-- the uniqueness guarantee cannot be bypassed by changing case. (The UPDATE would fail
-- on a pre-existing case-only duplicate; none can exist before Phase 3 creates accounts.)
UPDATE counselors SET email = lower(email) WHERE email <> lower(email);
ALTER TABLE counselors
  ADD CONSTRAINT counselors_email_lowercase_check CHECK (email = lower(email));

-- The hourly purge job deletes by expiry; without these it scans the whole table.
CREATE INDEX counselor_sessions_expires_at_idx ON counselor_sessions (expires_at);
CREATE INDEX student_sessions_expires_at_idx ON student_sessions (expires_at);

ALTER TABLE students
  ADD CONSTRAINT students_failed_pin_attempts_check CHECK (failed_pin_attempts >= 0);

-- +goose Down
ALTER TABLE students DROP CONSTRAINT students_failed_pin_attempts_check;
DROP INDEX student_sessions_expires_at_idx;
DROP INDEX counselor_sessions_expires_at_idx;
ALTER TABLE counselors DROP CONSTRAINT counselors_email_lowercase_check;
