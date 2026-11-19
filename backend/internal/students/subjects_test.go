package students_test

import (
	"errors"
	"strings"
	"testing"

	"konkoor/internal/domain"
	"konkoor/internal/students"
)

func math() students.SubjectInput {
	return students.SubjectInput{Name: "Math", BaselineLevel: "weak"}
}

func physics() students.SubjectInput {
	return students.SubjectInput{Name: "Physics", BaselineLevel: "good", Resource: ptr(" Halliday "), Note: ptr("")}
}

func TestCreateSubjects_BatchInsertsInOrderAndTrimsOptionalText(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor("a@example.test")
	s := e.student(cid, "Sara")

	got, err := e.svc.CreateSubjects(ctx, cid, s.Student.ID, []students.SubjectInput{math(), physics()})
	if err != nil || len(got) != 2 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if got[0].Name != "Math" || got[0].Resource != nil || got[1].Name != "Physics" {
		t.Fatalf("subjects = %+v", got)
	}
	if got[1].Resource == nil || *got[1].Resource != "Halliday" || got[1].Note != nil {
		t.Fatalf("physics optional text = %+v", got[1])
	}
	if got[0].StudentID != s.Student.ID || got[0].IsArchived {
		t.Fatalf("subject = %+v", got[0])
	}
}

func TestCreateSubjects_IsAtomic(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor("a@example.test")
	s := e.student(cid, "Sara")
	if _, err := e.svc.CreateSubjects(ctx, cid, s.Student.ID, []students.SubjectInput{math()}); err != nil {
		t.Fatal(err)
	}

	// Physics is new but the batch also repeats Math, which exists: nothing may be inserted.
	_, err := e.svc.CreateSubjects(ctx, cid, s.Student.ID, []students.SubjectInput{physics(), math()})
	if !errors.Is(err, students.ErrSubjectNameTaken) {
		t.Fatalf("err = %v, want ErrSubjectNameTaken", err)
	}
	var ce *domain.ConflictError
	if !errors.As(err, &ce) || ce.Details["index"] != 1 {
		t.Fatalf("details = %+v, want the offending batch index", ce)
	}
	if n := e.count(`SELECT count(*) FROM subjects WHERE student_id = $1`, s.Student.ID); n != 1 {
		t.Fatalf("subjects = %d, want 1 (rolled back)", n)
	}
}

func TestCreateSubjects_ValidationReportsIndexedFields(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor("a@example.test")
	s := e.student(cid, "Sara")
	cases := []struct {
		name  string
		in    []students.SubjectInput
		field string
		code  string
	}{
		{"empty batch", nil, "body", "empty"},
		{"too many", make([]students.SubjectInput, 51), "body", "too_many"},
		{"blank name", []students.SubjectInput{math(), {Name: " ", BaselineLevel: "weak"}}, "subjects[1].name", "required"},
		{"bad level", []students.SubjectInput{{Name: "A", BaselineLevel: "expert"}}, "subjects[0].baseline_level", "invalid_choice"},
		{"duplicate in batch", []students.SubjectInput{math(), math()}, "subjects[1].name", "duplicate"},
		{"long resource", []students.SubjectInput{{Name: "A", BaselineLevel: "weak", Resource: ptr(strings.Repeat("x", 201))}}, "subjects[0].resource", "too_long"},
	}
	for _, c := range cases {
		_, err := e.svc.CreateSubjects(ctx, cid, s.Student.ID, c.in)
		var ve *domain.ValidationError
		if !errors.As(err, &ve) || ve.Fields[c.field] != c.code {
			t.Errorf("%s: err = %v (fields %+v)", c.name, err, ve)
		}
	}
	if n := e.count(`SELECT count(*) FROM subjects`); n != 0 {
		t.Fatalf("%d subjects created by invalid input", n)
	}
}

func TestCreateSubjects_OwnershipAndArchivedStudent(t *testing.T) {
	e := newEnv(t)
	c1, c2 := e.counselor("a@example.test"), e.counselor("b@example.test")
	s := e.student(c1, "Sara")
	if _, err := e.svc.CreateSubjects(ctx, c2, s.Student.ID, []students.SubjectInput{math()}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another counselor: err = %v, want ErrNotFound", err)
	}
	if _, err := e.svc.CreateSubjects(ctx, c1, 999999, []students.SubjectInput{math()}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing student: err = %v", err)
	}
	if _, err := e.svc.Archive(ctx, c1, s.Student.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CreateSubjects(ctx, c1, s.Student.ID, []students.SubjectInput{math()}); !errors.Is(err, domain.ErrStudentArchived) {
		t.Fatalf("archived student: err = %v, want ErrStudentArchived", err)
	}
}

func TestListSubjects_ArchivedFilterAndOwnership(t *testing.T) {
	e := newEnv(t)
	c1, c2 := e.counselor("a@example.test"), e.counselor("b@example.test")
	s := e.student(c1, "Sara")
	made, err := e.svc.CreateSubjects(ctx, c1, s.Student.ID, []students.SubjectInput{math(), physics()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.ArchiveSubject(ctx, c1, made[0].ID); err != nil {
		t.Fatal(err)
	}

	live, err := e.svc.ListSubjects(ctx, c1, s.Student.ID, false)
	if err != nil || len(live) != 1 || live[0].Name != "Physics" {
		t.Fatalf("live = %+v, %v", live, err)
	}
	old, err := e.svc.ListSubjects(ctx, c1, s.Student.ID, true)
	if err != nil || len(old) != 1 || old[0].Name != "Math" || !old[0].IsArchived {
		t.Fatalf("archived = %+v, %v", old, err)
	}
	if _, err := e.svc.ListSubjects(ctx, c2, s.Student.ID, false); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another counselor: err = %v, want ErrNotFound (not an empty list)", err)
	}
	d, _ := e.svc.Get(ctx, c1, s.Student.ID)
	if len(d.Subjects) != 1 || d.Subjects[0].Name != "Physics" {
		t.Fatalf("student detail lists only live subjects: %+v", d.Subjects)
	}
}

func TestUpdateSubject_PatchClearsAndDetectsNameCollision(t *testing.T) {
	e := newEnv(t)
	c1, c2 := e.counselor("a@example.test"), e.counselor("b@example.test")
	s := e.student(c1, "Sara")
	made, _ := e.svc.CreateSubjects(ctx, c1, s.Student.ID, []students.SubjectInput{math(), physics()})
	mathID, physID := made[0].ID, made[1].ID

	got, err := e.svc.UpdateSubject(ctx, c1, physID, students.SubjectUpdate{
		BaselineLevel: ptr("medium"), Resource: domain.Opt[string]{Set: true, Null: true}, Note: domain.Opt[string]{Set: true, Value: " hard "},
	})
	if err != nil || got.BaselineLevel != "medium" || got.Resource != nil || got.Note == nil || *got.Note != "hard" || got.Name != "Physics" {
		t.Fatalf("update = %+v, %v", got, err)
	}
	if _, err := e.svc.UpdateSubject(ctx, c1, physID, students.SubjectUpdate{Name: ptr("Math")}); !errors.Is(err, students.ErrSubjectNameTaken) {
		t.Errorf("rename collision err = %v", err)
	}
	var ve *domain.ValidationError
	if _, err := e.svc.UpdateSubject(ctx, c1, physID, students.SubjectUpdate{}); !errors.As(err, &ve) || ve.Fields["body"] != "no_fields" {
		t.Errorf("empty patch err = %v", err)
	}
	if _, err := e.svc.UpdateSubject(ctx, c1, physID, students.SubjectUpdate{BaselineLevel: ptr("x")}); !errors.As(err, &ve) || ve.Fields["baseline_level"] != "invalid_choice" {
		t.Errorf("bad level err = %v", err)
	}
	if _, err := e.svc.UpdateSubject(ctx, c2, mathID, students.SubjectUpdate{Name: ptr("Hijack")}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("another counselor: err = %v, want ErrNotFound", err)
	}
	if n := e.count(`SELECT count(*) FROM subjects WHERE name = 'Hijack'`); n != 0 {
		t.Error("the foreign update must not apply")
	}
}

func TestArchiveSubject_IsIdempotentAndOwnershipScoped(t *testing.T) {
	e := newEnv(t)
	c1, c2 := e.counselor("a@example.test"), e.counselor("b@example.test")
	s := e.student(c1, "Sara")
	made, _ := e.svc.CreateSubjects(ctx, c1, s.Student.ID, []students.SubjectInput{math()})

	if _, err := e.svc.ArchiveSubject(ctx, c2, made[0].ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another counselor: err = %v", err)
	}
	for i := 0; i < 2; i++ {
		got, err := e.svc.ArchiveSubject(ctx, c1, made[0].ID)
		if err != nil || !got.IsArchived {
			t.Fatalf("archive #%d = %+v, %v", i+1, got, err)
		}
	}
}
