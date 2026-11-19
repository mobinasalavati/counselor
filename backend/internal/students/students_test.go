package students_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"konkoor/internal/auth"
	"konkoor/internal/domain"
	"konkoor/internal/students"
)

func TestCreate_IssuesCredentialsOnceAndHidesSecretsFromTheView(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor("a@example.test")

	got, err := e.svc.Create(ctx, cid, students.CreateInput{
		Name: " Sara ", Track: "math", Grade: "12", TargetRank: ptr(500), ExamDate: ptr("2027-06-20"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Student.Name != "Sara" || *got.Student.TargetRank != 500 || *got.Student.ExamDate != "2027-06-20" {
		t.Fatalf("student = %+v", got.Student)
	}
	if !auth.PlausibleToken(got.AccessToken) || got.AccessPath != "/s/"+got.AccessToken || !auth.ValidPin(got.Pin) {
		t.Fatalf("credentials = %+v", got)
	}
	var hash, token string
	if err := e.pool.QueryRow(ctx, `SELECT pin_hash, access_token FROM students WHERE id = $1`, got.Student.ID).Scan(&hash, &token); err != nil {
		t.Fatal(err)
	}
	if token != got.AccessToken || bcrypt.CompareHashAndPassword([]byte(hash), []byte(got.Pin)) != nil {
		t.Fatal("the stored token and the bcrypt hash of the returned PIN must match the response")
	}
	// The credentials work end to end.
	if _, err := e.auth.VerifyStudentPin(ctx, got.AccessToken, got.Pin); err != nil {
		t.Fatalf("returned pin must sign in: %v", err)
	}
	// The student view is safe to serialise: no secrets, no updated_at (bumped by every PIN attempt).
	b, _ := json.Marshal(got.Student)
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	for _, banned := range []string{"pin", "pin_hash", "access_token", "updated_at", "failed_pin_attempts"} {
		if _, present := m[banned]; present {
			t.Errorf("student JSON must not contain %q: %s", banned, b)
		}
	}
}

func TestCreate_ValidationFailuresCreateNothing(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor("a@example.test")
	cases := []struct {
		name        string
		in          students.CreateInput
		field, code string
	}{
		{"blank name", students.CreateInput{Name: "  ", Track: "math", Grade: "12"}, "name", "required"},
		{"long name", students.CreateInput{Name: strings.Repeat("ا", 101), Track: "math", Grade: "12"}, "name", "too_long"},
		{"nul byte", students.CreateInput{Name: "a\x00b", Track: "math", Grade: "12"}, "name", "invalid"},
		{"missing track", students.CreateInput{Name: "A", Grade: "12"}, "track", "required"},
		{"missing grade", students.CreateInput{Name: "A", Track: "math"}, "grade", "required"},
		{"rank zero", students.CreateInput{Name: "A", Track: "math", Grade: "12", TargetRank: ptr(0)}, "target_rank", "out_of_range"},
		{"rank huge", students.CreateInput{Name: "A", Track: "math", Grade: "12", TargetRank: ptr(10_000_001)}, "target_rank", "out_of_range"},
		{"bad exam date", students.CreateInput{Name: "A", Track: "math", Grade: "12", ExamDate: ptr("2027-13-01")}, "exam_date", "invalid_date"},
		{"short exam date", students.CreateInput{Name: "A", Track: "math", Grade: "12", ExamDate: ptr("2027-6-1")}, "exam_date", "invalid_date"},
	}
	for _, c := range cases {
		_, err := e.svc.Create(ctx, cid, c.in)
		var ve *domain.ValidationError
		if !errors.As(err, &ve) || ve.Fields[c.field] != c.code {
			t.Errorf("%s: err = %v", c.name, err)
		}
	}
	if n := e.count(`SELECT count(*) FROM students`); n != 0 {
		t.Fatalf("%d students were created by invalid input", n)
	}
}

func TestList_IsScopedByCounselorAndArchivedFlagAndShowsActivePlan(t *testing.T) {
	e := newEnv(t)
	c1, c2 := e.counselor("a@example.test"), e.counselor("b@example.test")
	zahra, ali, other := e.student(c1, "Zahra"), e.student(c1, "Ali"), e.student(c2, "Other")
	if _, err := e.svc.Archive(ctx, c1, ali.Student.ID); err != nil {
		t.Fatal(err)
	}
	e.exec(`INSERT INTO study_plans (student_id, start_date, end_date, status, activated_at)
	        VALUES ($1, $2, $3, 'active', now())`, zahra.Student.ID, day("2026-10-01"), day("2026-10-14"))

	active, err := e.svc.List(ctx, c1, false)
	if err != nil || len(active) != 1 || active[0].Name != "Zahra" {
		t.Fatalf("active = %+v, %v", active, err)
	}
	if p := active[0].ActivePlan; p == nil || p.StartDate != "2026-10-01" || p.EndDate != "2026-10-14" {
		t.Fatalf("active plan summary = %+v", active[0].ActivePlan)
	}
	archived, err := e.svc.List(ctx, c1, true)
	if err != nil || len(archived) != 1 || archived[0].Name != "Ali" || archived[0].ActivePlan != nil {
		t.Fatalf("archived = %+v, %v", archived, err)
	}
	theirs, err := e.svc.List(ctx, c2, false)
	if err != nil || len(theirs) != 1 || theirs[0].ID != other.Student.ID {
		t.Fatalf("other counselor sees %+v, %v", theirs, err)
	}
	empty, err := e.svc.List(ctx, e.counselor("c@example.test"), false)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("a counselor with no students must get an empty, non-nil slice: %#v %v", empty, err)
	}
}

func TestGet_ReturnsAccessLinkSubjectsAndPlanAndIsOwnershipScoped(t *testing.T) {
	e := newEnv(t)
	c1, c2 := e.counselor("a@example.test"), e.counselor("b@example.test")
	s := e.student(c1, "Sara")
	e.exec(`INSERT INTO subjects (student_id, name, baseline_level) VALUES ($1, 'Math', 'weak')`, s.Student.ID)

	d, err := e.svc.Get(ctx, c1, s.Student.ID)
	if err != nil {
		t.Fatal(err)
	}
	if d.AccessToken != s.AccessToken || d.AccessPath != "/s/"+s.AccessToken || len(d.Subjects) != 1 || d.ActivePlan != nil {
		t.Fatalf("detail = %+v", d)
	}
	if _, err := e.svc.Get(ctx, c2, s.Student.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another counselor: err = %v, want ErrNotFound", err)
	}
	if _, err := e.svc.Get(ctx, c1, 999999); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing id: err = %v", err)
	}
}

func TestGet_ShowsPinLockWhileActive(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor("a@example.test")
	s := e.student(cid, "Sara")
	if d, _ := e.svc.Get(ctx, cid, s.Student.ID); d.PinLockedUntil != nil {
		t.Fatal("a fresh student is not locked")
	}
	wrong := "0000"
	if s.Pin == wrong {
		wrong = "1111"
	}
	for i := 0; i < auth.MaxPinAttempts; i++ {
		_, _ = e.auth.VerifyStudentPin(ctx, s.AccessToken, wrong)
	}
	d, err := e.svc.Get(ctx, cid, s.Student.ID)
	if err != nil || d.PinLockedUntil == nil {
		t.Fatalf("lock must be visible after %d failures: %+v %v", auth.MaxPinAttempts, d.Student, err)
	}
}

func TestUpdate_PatchesFieldsAndClearsNullableOnes(t *testing.T) {
	e := newEnv(t)
	c1, c2 := e.counselor("a@example.test"), e.counselor("b@example.test")
	s, err := e.svc.Create(ctx, c1, students.CreateInput{Name: "Sara", Track: "math", Grade: "12", TargetRank: ptr(500), ExamDate: ptr("2027-06-20")})
	if err != nil {
		t.Fatal(err)
	}
	id := s.Student.ID

	got, err := e.svc.Update(ctx, c1, id, students.UpdateInput{Name: ptr(" Sara K "), TargetRank: domain.Opt[int]{Set: true, Value: 300}})
	if err != nil || got.Name != "Sara K" || *got.TargetRank != 300 || *got.ExamDate != "2027-06-20" || got.Track != "math" {
		t.Fatalf("partial update = %+v, %v", got, err)
	}
	got, err = e.svc.Update(ctx, c1, id, students.UpdateInput{
		TargetRank: domain.Opt[int]{Set: true, Null: true}, ExamDate: domain.Opt[string]{Set: true, Null: true},
	})
	if err != nil || got.TargetRank != nil || got.ExamDate != nil {
		t.Fatalf("clearing = %+v, %v", got, err)
	}

	var ve *domain.ValidationError
	if _, err := e.svc.Update(ctx, c1, id, students.UpdateInput{}); !errors.As(err, &ve) || ve.Fields["body"] != "no_fields" {
		t.Errorf("empty patch err = %v", err)
	}
	if _, err := e.svc.Update(ctx, c1, id, students.UpdateInput{Name: ptr("  ")}); !errors.As(err, &ve) || ve.Fields["name"] != "required" {
		t.Errorf("blank name err = %v", err)
	}
	if _, err := e.svc.Update(ctx, c1, id, students.UpdateInput{ExamDate: domain.Opt[string]{Set: true, Value: "nope"}}); !errors.As(err, &ve) || ve.Fields["exam_date"] != "invalid_date" {
		t.Errorf("bad date err = %v", err)
	}
	if _, err := e.svc.Update(ctx, c2, id, students.UpdateInput{Name: ptr("Hijack")}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("another counselor: err = %v, want ErrNotFound", err)
	}
	if d, _ := e.svc.Get(ctx, c1, id); d.Name != "Sara K" {
		t.Errorf("the other counselor's update must not apply, name = %q", d.Name)
	}
}

func TestArchive_IsIdempotentRevokesSessionsAndBlocksSignIn(t *testing.T) {
	e := newEnv(t)
	c1, c2 := e.counselor("a@example.test"), e.counselor("b@example.test")
	s := e.student(c1, "Sara")
	session, err := e.auth.VerifyStudentPin(ctx, s.AccessToken, s.Pin)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := e.svc.Archive(ctx, c2, s.Student.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another counselor: err = %v", err)
	}
	if n := e.count(`SELECT count(*) FROM student_sessions`); n != 1 {
		t.Fatalf("a foreign archive attempt must not touch sessions, have %d", n)
	}
	for i := 0; i < 2; i++ { // second call proves idempotence
		got, err := e.svc.Archive(ctx, c1, s.Student.ID)
		if err != nil || !got.IsArchived {
			t.Fatalf("archive #%d = %+v, %v", i+1, got, err)
		}
	}
	if n := e.count(`SELECT count(*) FROM student_sessions`); n != 0 {
		t.Errorf("sessions left after archive: %d", n)
	}
	if _, err := e.auth.StudentBySession(ctx, session); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("old session err = %v", err)
	}
	if _, err := e.auth.VerifyStudentPin(ctx, s.AccessToken, s.Pin); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Errorf("archived student sign-in err = %v", err)
	}
}
