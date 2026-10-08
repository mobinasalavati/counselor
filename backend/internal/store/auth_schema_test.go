package store_test

import "testing"

func TestCounselors_EmailMustBeLowercase(t *testing.T) {
	f := newFx(t)
	err := f.exec(`INSERT INTO counselors (email, password_hash, name) VALUES ('Mixed@Example.test', 'h', 'A')`)
	requireViolation(t, err, checkViolation, "counselors_email_lowercase_check")
	f.must(`INSERT INTO counselors (email, password_hash, name) VALUES ('mixed@example.test', 'h', 'A')`)
}

func TestStudents_FailedPinAttemptsCannotBeNegative(t *testing.T) {
	f := newFx(t)
	s := f.student(f.counselor())
	err := f.exec(`UPDATE students SET failed_pin_attempts = -1 WHERE id = $1`, s)
	requireViolation(t, err, checkViolation, "students_failed_pin_attempts_check")
}

func TestSessions_ExpiryPurgeIndexesExist(t *testing.T) {
	f := newFx(t)
	n := f.count(`SELECT count(*) FROM pg_indexes WHERE schemaname = 'public'
	              AND indexname IN ('counselor_sessions_expires_at_idx', 'student_sessions_expires_at_idx')`)
	if n != 2 {
		t.Fatalf("expiry indexes found = %d, want 2", n)
	}
}
