package students_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"

	"konkoor/internal/domain"
	"konkoor/internal/store"
	"konkoor/internal/students"
)

// subjectsOf re-reads a student's subjects through their owner.
func (e *env) subjectsOf(counselorID, studentID int64, archived bool) []students.Subject {
	e.t.Helper()
	got, err := e.svc.ListSubjects(ctx, counselorID, studentID, archived)
	if err != nil {
		e.t.Fatal(err)
	}
	return got
}

// runes spells a string by code point: Arabic/Persian look-alikes and invisible format characters are
// unreadable (and easy to corrupt) in source form.
func runes(rs ...rune) string { return string(rs) }

const (
	zwnj  = rune(0x200c)
	arYeh = rune(0x064a)
	arKaf = rune(0x0643)
	faYeh = rune(0x06cc)
	faKaf = rune(0x06a9)
)

// physicsAr and physicsFa are the same word typed with Arabic and Persian yeh/kaf.
var (
	physicsAr = runes(0x641, arYeh, 0x632, arYeh, arKaf)
	physicsFa = runes(0x641, faYeh, 0x632, faYeh, faKaf)
)

func mathIn() students.SubjectInput {
	return students.SubjectInput{Name: "Math", BaselineLevel: "weak"}
}

func physics() students.SubjectInput {
	return students.SubjectInput{Name: "Physics", BaselineLevel: "good", Resource: ptr(" Halliday "), Note: ptr("")}
}

func TestCreateSubjects_BatchInsertsInOrderAndTrimsOptionalText(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor("a@example.test")
	s := e.student(cid, "Sara")

	got, err := e.svc.CreateSubjects(ctx, cid, s.Student.ID, []students.SubjectInput{mathIn(), physics()})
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
	if _, err := e.svc.CreateSubjects(ctx, cid, s.Student.ID, []students.SubjectInput{mathIn()}); err != nil {
		t.Fatal(err)
	}

	// Physics is new but the batch also repeats Math, which exists: nothing may be inserted.
	_, err := e.svc.CreateSubjects(ctx, cid, s.Student.ID, []students.SubjectInput{physics(), mathIn()})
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
		{"blank name", []students.SubjectInput{mathIn(), {Name: " ", BaselineLevel: "weak"}}, "subjects[1].name", "required"},
		{"bad level", []students.SubjectInput{{Name: "A", BaselineLevel: "expert"}}, "subjects[0].baseline_level", "invalid_choice"},
		{"duplicate in batch", []students.SubjectInput{mathIn(), mathIn()}, "subjects[1].name", "duplicate"},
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
	if _, err := e.svc.CreateSubjects(ctx, c2, s.Student.ID, []students.SubjectInput{mathIn()}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another counselor: err = %v, want ErrNotFound", err)
	}
	if _, err := e.svc.CreateSubjects(ctx, c1, 999999, []students.SubjectInput{mathIn()}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing student: err = %v", err)
	}
	if _, err := e.svc.Archive(ctx, c1, s.Student.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CreateSubjects(ctx, c1, s.Student.ID, []students.SubjectInput{mathIn()}); !errors.Is(err, domain.ErrStudentArchived) {
		t.Fatalf("archived student: err = %v, want ErrStudentArchived", err)
	}
}

func TestListSubjects_ArchivedFilterAndOwnership(t *testing.T) {
	e := newEnv(t)
	c1, c2 := e.counselor("a@example.test"), e.counselor("b@example.test")
	s := e.student(c1, "Sara")
	made, err := e.svc.CreateSubjects(ctx, c1, s.Student.ID, []students.SubjectInput{mathIn(), physics()})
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
	made, _ := e.svc.CreateSubjects(ctx, c1, s.Student.ID, []students.SubjectInput{mathIn(), physics()})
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
	before := e.subjectsOf(c1, s.Student.ID, false)
	if _, err := e.svc.UpdateSubject(ctx, c2, mathID, students.SubjectUpdate{
		Name: ptr("Hijack"), BaselineLevel: ptr("good"), Resource: domain.Opt[string]{Set: true, Value: "stolen"}, Note: domain.Opt[string]{Set: true, Null: true},
	}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("another counselor: err = %v, want ErrNotFound", err)
	}
	if n := e.count(`SELECT count(*) FROM subjects WHERE name = 'Hijack'`); n != 0 {
		t.Error("the foreign update must not apply")
	}
	if after := e.subjectsOf(c1, s.Student.ID, false); !reflect.DeepEqual(before, after) {
		t.Errorf("the foreign update changed the row:\nbefore %+v\nafter  %+v", before, after)
	}
}

func TestArchiveSubject_IsIdempotentAndOwnershipScoped(t *testing.T) {
	e := newEnv(t)
	c1, c2 := e.counselor("a@example.test"), e.counselor("b@example.test")
	s := e.student(c1, "Sara")
	made, _ := e.svc.CreateSubjects(ctx, c1, s.Student.ID, []students.SubjectInput{mathIn()})

	if _, err := e.svc.ArchiveSubject(ctx, c2, made[0].ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another counselor: err = %v", err)
	}
	live := e.subjectsOf(c1, s.Student.ID, false)
	if len(live) != 1 || live[0].ID != made[0].ID || live[0].IsArchived {
		t.Fatalf("the foreign archive changed the row: live = %+v", live)
	}
	if gone := e.subjectsOf(c1, s.Student.ID, true); len(gone) != 0 {
		t.Fatalf("the foreign archive moved the subject to the archive: %+v", gone)
	}
	for i := 0; i < 2; i++ {
		got, err := e.svc.ArchiveSubject(ctx, c1, made[0].ID)
		if err != nil || !got.IsArchived {
			t.Fatalf("archive #%d = %+v, %v", i+1, got, err)
		}
	}
}

func TestCreateSubjects_BatchLimitIs50(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor("a@example.test")
	s := e.student(cid, "Sara")
	batch := func(n int) []students.SubjectInput {
		in := make([]students.SubjectInput, n)
		for i := range in {
			in[i] = students.SubjectInput{Name: fmt.Sprintf("Subject %d", i), BaselineLevel: "medium"}
		}
		return in
	}

	var ve *domain.ValidationError
	if _, err := e.svc.CreateSubjects(ctx, cid, s.Student.ID, batch(51)); !errors.As(err, &ve) || ve.Fields["body"] != "too_many" {
		t.Fatalf("51 valid subjects: err = %v (fields %+v), want body too_many", err, ve)
	}
	if n := e.count(`SELECT count(*) FROM subjects WHERE student_id = $1`, s.Student.ID); n != 0 {
		t.Fatalf("%d subjects created by the refused batch", n)
	}
	got, err := e.svc.CreateSubjects(ctx, cid, s.Student.ID, batch(50))
	if err != nil || len(got) != 50 {
		t.Fatalf("50 subjects: %d, %v", len(got), err)
	}
	if n := e.count(`SELECT count(*) FROM subjects WHERE student_id = $1`, s.Student.ID); n != 50 {
		t.Fatalf("subjects = %d, want 50", n)
	}
}

func TestCreateSubjects_InvalidItemLeavesNoRows(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor("a@example.test")
	s := e.student(cid, "Sara")
	_, err := e.svc.CreateSubjects(ctx, cid, s.Student.ID, []students.SubjectInput{mathIn(), physics(), {Name: "Chemistry", BaselineLevel: "expert"}})
	var ve *domain.ValidationError
	if !errors.As(err, &ve) || ve.Fields["subjects[2].baseline_level"] != "invalid_choice" {
		t.Fatalf("err = %v (fields %+v)", err, ve)
	}
	if n := e.count(`SELECT count(*) FROM subjects WHERE student_id = $1`, s.Student.ID); n != 0 {
		t.Fatalf("subjects = %d, want 0: the valid items of a failed batch must not persist", n)
	}
}

func TestCreateSubjects_NormalizesNamesAndFlagsEquivalentDuplicates(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor("a@example.test")
	s := e.student(cid, "Sara")
	cases := []struct {
		name  string
		in    []students.SubjectInput
		field string
		code  string
	}{
		{"arabic and persian spelling", []students.SubjectInput{{Name: physicsAr, BaselineLevel: "weak"}, {Name: physicsFa, BaselineLevel: "weak"}}, "subjects[1].name", "duplicate"},
		{"case difference and trailing space", []students.SubjectInput{{Name: "Math", BaselineLevel: "weak"}, {Name: "math ", BaselineLevel: "weak"}}, "subjects[1].name", "duplicate"},
		{"edge ZWNJ is not a different name", []students.SubjectInput{{Name: physicsFa, BaselineLevel: "weak"}, {Name: runes(zwnj) + physicsFa + runes(zwnj), BaselineLevel: "weak"}}, "subjects[1].name", "duplicate"},
		{"only a ZWNJ", []students.SubjectInput{{Name: runes(zwnj), BaselineLevel: "weak"}}, "subjects[0].name", "required"},
	}
	for _, c := range cases {
		_, err := e.svc.CreateSubjects(ctx, cid, s.Student.ID, c.in)
		var ve *domain.ValidationError
		if !errors.As(err, &ve) || ve.Fields[c.field] != c.code {
			t.Errorf("%s: err = %v (fields %+v), want %s=%s", c.name, err, ve, c.field, c.code)
		}
	}
	if n := e.count(`SELECT count(*) FROM subjects`); n != 0 {
		t.Fatalf("%d subjects created by invalid input", n)
	}

	got, err := e.svc.CreateSubjects(ctx, cid, s.Student.ID, []students.SubjectInput{
		{Name: "  " + physicsAr + " ", BaselineLevel: "weak"}, {Name: "Applied   Math", BaselineLevel: "weak"},
	})
	if err != nil || len(got) != 2 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if got[0].Name != physicsFa || got[1].Name != "Applied Math" {
		t.Fatalf("stored names = %q, %q; want the normalized spelling with case kept", got[0].Name, got[1].Name)
	}
	// The same word typed the Arabic way must now collide with the stored Persian spelling.
	if _, err := e.svc.CreateSubjects(ctx, cid, s.Student.ID, []students.SubjectInput{{Name: physicsAr, BaselineLevel: "good"}}); !errors.Is(err, students.ErrSubjectNameTaken) {
		t.Fatalf("arabic respelling of an existing subject: err = %v, want ErrSubjectNameTaken", err)
	}
}

func TestUpdateSubject_NormalizesName(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor("a@example.test")
	s := e.student(cid, "Sara")
	made, _ := e.svc.CreateSubjects(ctx, cid, s.Student.ID, []students.SubjectInput{mathIn(), {Name: physicsFa, BaselineLevel: "weak"}})

	got, err := e.svc.UpdateSubject(ctx, cid, made[0].ID, students.SubjectUpdate{Name: ptr(" Applied \t Math ")})
	if err != nil || got.Name != "Applied Math" {
		t.Fatalf("rename = %+v, %v", got, err)
	}
	var ve *domain.ValidationError
	if _, err := e.svc.UpdateSubject(ctx, cid, made[0].ID, students.SubjectUpdate{Name: ptr(runes(zwnj))}); !errors.As(err, &ve) || ve.Fields["name"] != "required" {
		t.Errorf("only a ZWNJ: err = %v, want name required", err)
	}
	if _, err := e.svc.UpdateSubject(ctx, cid, made[0].ID, students.SubjectUpdate{Name: ptr(physicsAr)}); !errors.Is(err, students.ErrSubjectNameTaken) {
		t.Errorf("arabic respelling of another subject: err = %v, want ErrSubjectNameTaken", err)
	}
	if again := e.subjectsOf(cid, s.Student.ID, false); len(again) != 2 {
		t.Fatalf("subjects = %+v", again)
	}
}

func TestCreateSubjects_NameOfArchivedSubjectIsStillTaken(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor("a@example.test")
	s := e.student(cid, "Sara")
	made, _ := e.svc.CreateSubjects(ctx, cid, s.Student.ID, []students.SubjectInput{mathIn(), physics()})
	if _, err := e.svc.ArchiveSubject(ctx, cid, made[0].ID); err != nil {
		t.Fatal(err)
	}

	// Pins the current behavior only: UNIQUE (student_id, name) also covers archived rows. Whether an
	// archived name may be reused is a product decision for Task 8, not something this test endorses.
	if _, err := e.svc.CreateSubjects(ctx, cid, s.Student.ID, []students.SubjectInput{mathIn()}); !errors.Is(err, students.ErrSubjectNameTaken) {
		t.Fatalf("create over an archived name: err = %v, want ErrSubjectNameTaken", err)
	}
	if _, err := e.svc.UpdateSubject(ctx, cid, made[1].ID, students.SubjectUpdate{Name: ptr("Math")}); !errors.Is(err, students.ErrSubjectNameTaken) {
		t.Fatalf("rename onto an archived name: err = %v, want ErrSubjectNameTaken", err)
	}
}

func TestListSubjects_EmptyIsAnEmptyJSONArray(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor("a@example.test")
	s := e.student(cid, "Sara")
	for _, archived := range []bool{false, true} {
		got, err := e.svc.ListSubjects(ctx, cid, s.Student.ID, archived)
		if err != nil || got == nil || len(got) != 0 {
			t.Fatalf("archived=%v: got %#v, %v; want a non-nil empty slice", archived, got, err)
		}
		if b, _ := json.Marshal(got); string(b) != "[]" {
			t.Fatalf("archived=%v: JSON = %s, want []", archived, b)
		}
	}
}

func TestCreateSubjects_ConcurrentSameNameHasOneWinner(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor("a@example.test")
	s := e.student(cid, "Sara")

	const racers = 2
	errs := make([]error, racers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < racers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			_, errs[i] = e.svc.CreateSubjects(ctx, cid, s.Student.ID, []students.SubjectInput{mathIn()})
		}(i)
	}
	close(start)
	wg.Wait()

	wins, taken := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			wins++
		case errors.Is(err, students.ErrSubjectNameTaken):
			taken++
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}
	if wins != 1 || taken != 1 {
		t.Fatalf("wins = %d, name-taken = %d, want 1 and 1 (errs %v)", wins, taken, errs)
	}
	if n := e.count(`SELECT count(*) FROM subjects WHERE student_id = $1`, s.Student.ID); n != 1 {
		t.Fatalf("subjects = %d, want exactly 1", n)
	}
}

// CreateSubjectForCounselor checks "student is not archived" in the same statement that inserts. That check
// is only race-free if the student row is share-locked until commit; the insert's own foreign-key lock
// (FOR KEY SHARE) is too weak, because archiving is a FOR NO KEY UPDATE and would not wait for it.
func TestCreateSubjectForCounselor_KeepsStudentRowLockedUntilCommit(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor("a@example.test")
	s := e.student(cid, "Sara")

	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := store.New(tx).CreateSubjectForCounselor(ctx, store.CreateSubjectForCounselorParams{
		Name: "Math", BaselineLevel: "weak", StudentID: s.Student.ID, CounselorID: cid,
	}); err != nil {
		t.Fatal(err)
	}

	_, err = e.pool.Exec(ctx, `SELECT 1 FROM students WHERE id = $1 FOR NO KEY UPDATE NOWAIT`, s.Student.ID)
	if code, _, ok := domain.PgError(err); !ok || code != "55P03" {
		t.Fatalf("archiving the student while a subject insert is uncommitted: err = %v, want lock_not_available (55P03)", err)
	}
}
