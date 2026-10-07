package store_test

import "testing"

func TestCounselors_EmailMustBeUnique(t *testing.T) {
	f := newFx(t)
	f.must(`INSERT INTO counselors (email, password_hash, name) VALUES ('a@example.test', 'h', 'A')`)
	err := f.exec(`INSERT INTO counselors (email, password_hash, name) VALUES ('a@example.test', 'h', 'B')`)
	requireViolation(t, err, uniqueViolation, "counselors_email_key")
}

func TestCounselors_NameIsRequired(t *testing.T) {
	f := newFx(t)
	err := f.exec(`INSERT INTO counselors (email, password_hash, name) VALUES ('a@example.test', 'h', NULL)`)
	requireNotNull(t, err, "name")
}

func TestCounselorSessions_RequireCounselorAndCascadeOnDelete(t *testing.T) {
	f := newFx(t)
	err := f.exec(`INSERT INTO counselor_sessions (token_hash, counselor_id, expires_at)
	               VALUES (decode('aa01','hex'), 999999, now() + interval '1 day')`)
	requireViolation(t, err, fkViolation, "counselor_sessions_counselor_id_fkey")

	c := f.counselor()
	f.must(`INSERT INTO counselor_sessions (token_hash, counselor_id, expires_at)
	        VALUES (decode('aa01','hex'), $1, now() + interval '1 day')`, c)
	err = f.exec(`INSERT INTO counselor_sessions (token_hash, counselor_id, expires_at)
	              VALUES (decode('aa01','hex'), $1, now() + interval '1 day')`, c)
	requireViolation(t, err, uniqueViolation, "counselor_sessions_pkey")

	f.must(`DELETE FROM counselors WHERE id = $1`, c)
	if n := f.count(`SELECT count(*) FROM counselor_sessions`); n != 0 {
		t.Fatalf("sessions after counselor delete = %d, want 0 (ON DELETE CASCADE)", n)
	}
}

func TestStudents_AccessTokenMustBeUnique(t *testing.T) {
	f := newFx(t)
	c := f.counselor()
	f.must(`INSERT INTO students (counselor_id, name, track, grade, access_token, pin_hash)
	        VALUES ($1, 'S1', 'math', '12', 'same-token', 'p')`, c)
	err := f.exec(`INSERT INTO students (counselor_id, name, track, grade, access_token, pin_hash)
	               VALUES ($1, 'S2', 'math', '12', 'same-token', 'p')`, c)
	requireViolation(t, err, uniqueViolation, "students_access_token_key")
}

func TestStudents_RequireCounselorAndBlockCounselorDelete(t *testing.T) {
	f := newFx(t)
	err := f.exec(`INSERT INTO students (counselor_id, name, track, grade, access_token, pin_hash)
	               VALUES (999999, 'S', 'math', '12', 'tok', 'p')`)
	requireViolation(t, err, fkViolation, "students_counselor_id_fkey")

	c := f.counselor()
	f.student(c)
	err = f.exec(`DELETE FROM counselors WHERE id = $1`, c)
	requireViolation(t, err, fkViolation, "students_counselor_id_fkey") // no cascade: students are never silently lost
}

func TestStudents_DefaultsAreSafe(t *testing.T) {
	f := newFx(t)
	s := f.student(f.counselor())
	if n := f.count(`SELECT count(*) FROM students WHERE id = $1 AND failed_pin_attempts = 0
	                 AND pin_locked_until IS NULL AND is_archived = false`, s); n != 1 {
		t.Fatalf("new student must start with 0 failed attempts, no lock, not archived")
	}
}

func TestStudentSessions_RequireStudentAndCascadeOnDelete(t *testing.T) {
	f := newFx(t)
	err := f.exec(`INSERT INTO student_sessions (token_hash, student_id, expires_at)
	               VALUES (decode('bb01','hex'), 999999, now() + interval '1 day')`)
	requireViolation(t, err, fkViolation, "student_sessions_student_id_fkey")

	s := f.student(f.counselor())
	f.must(`INSERT INTO student_sessions (token_hash, student_id, expires_at)
	        VALUES (decode('bb01','hex'), $1, now() + interval '1 day')`, s)
	f.must(`DELETE FROM students WHERE id = $1`, s)
	if n := f.count(`SELECT count(*) FROM student_sessions`); n != 0 {
		t.Fatalf("sessions after student delete = %d, want 0 (ON DELETE CASCADE)", n)
	}
}

func TestSubjects_NameUniquePerStudent(t *testing.T) {
	f := newFx(t)
	c := f.counselor()
	a, b := f.student(c), f.student(c)
	f.subject(a, "math")
	f.subject(b, "math") // control: same name for another student is fine
	err := f.exec(`INSERT INTO subjects (student_id, name, baseline_level) VALUES ($1, 'math', 'good')`, a)
	requireViolation(t, err, uniqueViolation, "subjects_student_id_name_key")
}

func TestSubjects_BaselineLevelMustBeKnown(t *testing.T) {
	f := newFx(t)
	s := f.student(f.counselor())
	for _, ok := range []string{"weak", "medium", "good"} {
		f.must(`INSERT INTO subjects (student_id, name, baseline_level) VALUES ($1, $2, $2)`, s, ok)
	}
	err := f.exec(`INSERT INTO subjects (student_id, name, baseline_level) VALUES ($1, 'x', 'expert')`, s)
	requireViolation(t, err, checkViolation, "subjects_baseline_level_check")
}

func TestSubjects_AreArchivedNotCascadeDeletedWithStudent(t *testing.T) {
	f := newFx(t)
	s := f.student(f.counselor())
	f.subject(s, "math")
	err := f.exec(`DELETE FROM students WHERE id = $1`, s)
	requireViolation(t, err, fkViolation, "subjects_student_id_fkey")
}

func TestUpdatedAt_IdentityTables(t *testing.T) {
	f := newFx(t)
	c := f.counselor()
	s := f.student(c)
	sub := f.subject(s, "math")
	f.requireUpdatedAtTouched("counselors", c, "name = 'Renamed'")
	f.requireUpdatedAtTouched("students", s, "name = 'Renamed'")
	f.requireUpdatedAtTouched("subjects", sub, "note = 'edited'")
}
