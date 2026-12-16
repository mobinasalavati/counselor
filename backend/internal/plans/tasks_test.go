package plans_test

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"konkoor/internal/domain"
	"konkoor/internal/plans"
)

func testTask(subjectID int64) plans.TaskInput {
	return plans.TaskInput{SubjectID: subjectID, Title: "100 tests", TaskType: "test", TargetValue: 100, Unit: "question"}
}

func studyTask(subjectID int64) plans.TaskInput {
	return plans.TaskInput{SubjectID: subjectID, Title: "Chapters 3-7", TaskType: "study", TargetValue: 5, Unit: "chapter", Weight: ptr(2)}
}

func TestCreateTasks_BatchReturnsTasksInOrderWithDefaults(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math")
	draft := e.plan(sid, "draft", "2026-10-10", "2026-10-23")

	got, err := e.svc.CreateTasks(ctx, cid, draft, []plans.TaskInput{testTask(subj), studyTask(subj)})
	if err != nil || len(got) != 2 {
		t.Fatalf("got %+v, %v", got, err)
	}
	a, b := got[0], got[1]
	if a.Title != "100 tests" || a.TargetValue != 100 || a.Weight != 1 || a.Source != "counselor" || a.SubjectName != "Math" || a.PlanID != draft {
		t.Errorf("first = %+v", a)
	}
	if b.Unit != "chapter" || b.Weight != 2 || b.TargetValue != 5 {
		t.Errorf("second = %+v", b)
	}
	d, err := e.svc.Detail(ctx, cid, draft)
	if err != nil || len(d.Tasks) != 2 || d.Tasks[0].ID != a.ID || d.Plan.ID != draft {
		t.Fatalf("detail = %+v, %v", d, err)
	}

	odd := testTask(subj)
	odd.TargetValue = 12.5
	one, err := e.svc.CreateTasks(ctx, cid, draft, []plans.TaskInput{odd})
	if err != nil || one[0].TargetValue != 12.5 {
		t.Fatalf("decimal target = %+v, %v", one, err)
	}
}

func TestCreateTasks_FieldValidation(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math")
	draft := e.plan(sid, "draft", "2026-10-10", "2026-10-23")

	mutate := func(f func(*plans.TaskInput)) []plans.TaskInput {
		in := testTask(subj)
		f(&in)
		return []plans.TaskInput{testTask(subj), in} // index 1 is the bad one
	}
	cases := []struct {
		name, field, code string
		in                []plans.TaskInput
	}{
		{"blank title", "tasks[1].title", "required", mutate(func(t *plans.TaskInput) { t.Title = " " })},
		{"long title", "tasks[1].title", "too_long", mutate(func(t *plans.TaskInput) { t.Title = strings.Repeat("x", 201) })},
		{"bad type", "tasks[1].task_type", "invalid_choice", mutate(func(t *plans.TaskInput) { t.TaskType = "quiz" })},
		{"bad unit", "tasks[1].unit", "invalid_choice", mutate(func(t *plans.TaskInput) { t.Unit = "hour" })},
		{"test with page unit", "tasks[1].unit", "invalid_for_task_type", mutate(func(t *plans.TaskInput) { t.Unit = "page" })},
		{"study with question unit", "tasks[1].unit", "invalid_for_task_type", mutate(func(t *plans.TaskInput) { t.TaskType = "study" })},
		{"persian title one rune too long", "tasks[1].title", "too_long", mutate(func(t *plans.TaskInput) { t.Title = persianTitle(201) })},
		{"NUL in title", "tasks[1].title", "invalid", mutate(func(t *plans.TaskInput) { t.Title = "a\x00b" })},
		{"invalid UTF-8 in title", "tasks[1].title", "invalid", mutate(func(t *plans.TaskInput) { t.Title = "a\xffb" })},
		{"zero target", "tasks[1].target_value", "must_be_positive", mutate(func(t *plans.TaskInput) { t.TargetValue = 0 })},
		{"target that rounds to zero", "tasks[1].target_value", "must_be_positive", mutate(func(t *plans.TaskInput) { t.TargetValue = 1e-8 })},
		{"target below half a cent", "tasks[1].target_value", "invalid", mutate(func(t *plans.TaskInput) { t.TargetValue = 0.004 })},
		{"negative target", "tasks[1].target_value", "invalid", mutate(func(t *plans.TaskInput) { t.TargetValue = -1 })},
		{"three decimals", "tasks[1].target_value", "invalid", mutate(func(t *plans.TaskInput) { t.TargetValue = 0.001 })},
		{"NaN target", "tasks[1].target_value", "invalid", mutate(func(t *plans.TaskInput) { t.TargetValue = math.NaN() })},
		{"huge target", "tasks[1].target_value", "invalid", mutate(func(t *plans.TaskInput) { t.TargetValue = 1e12 })},
		{"zero weight", "tasks[1].weight", "out_of_range", mutate(func(t *plans.TaskInput) { t.Weight = ptr(0) })},
		{"huge weight", "tasks[1].weight", "out_of_range", mutate(func(t *plans.TaskInput) { t.Weight = ptr(101) })},
		{"missing subject", "tasks[1].subject_id", "required", mutate(func(t *plans.TaskInput) { t.SubjectID = 0 })},
		{"empty batch", "body", "empty", nil},
		{"too many", "body", "too_many", make([]plans.TaskInput, 101)},
	}
	for _, c := range cases {
		_, err := e.svc.CreateTasks(ctx, cid, draft, c.in)
		var ve *domain.ValidationError
		if !errors.As(err, &ve) || ve.Fields[c.field] != c.code {
			t.Errorf("%s: err = %v (fields %+v)", c.name, err, ve)
		}
	}
	if n := e.count(`SELECT count(*) FROM tasks`); n != 0 {
		t.Fatalf("%d tasks were created by invalid batches (they must be all-or-nothing)", n)
	}
}

func TestCreateTasks_SubjectMustBelongToTheStudentAndBeLive(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	mine := e.subject(sid, "Math")
	archived := e.subject(sid, "Old")
	e.exec(`UPDATE subjects SET is_archived = true WHERE id = $1`, archived)
	theirs := e.subject(e.student(cid), "Math") // another student's subject, same counselor
	draft := e.plan(sid, "draft", "2026-10-10", "2026-10-23")

	_, err := e.svc.CreateTasks(ctx, cid, draft, []plans.TaskInput{testTask(mine), testTask(theirs), testTask(archived), testTask(999999)})
	var ve *domain.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("err = %v", err)
	}
	if ve.Fields["tasks[1].subject_id"] != "unknown_subject" || ve.Fields["tasks[3].subject_id"] != "unknown_subject" ||
		ve.Fields["tasks[2].subject_id"] != "subject_archived" || ve.Fields["tasks[0].subject_id"] != "" {
		t.Fatalf("fields = %+v (another student's subject must look exactly like a missing one)", ve.Fields)
	}
	if n := e.count(`SELECT count(*) FROM tasks`); n != 0 {
		t.Fatalf("%d tasks inserted by a failed batch", n)
	}
}

func TestTaskEdits_RejectClosedPlans(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	for _, status := range []string{"completed", "cancelled"} {
		sid := e.student(cid)
		subj := e.subject(sid, "Math")
		planID := e.plan(sid, status, "2026-01-01", "2026-01-14")
		taskID := e.task(planID, sid, subj)

		if _, err := e.svc.CreateTasks(ctx, cid, planID, []plans.TaskInput{testTask(subj)}); !errors.Is(err, plans.ErrPlanNotEditable) {
			t.Errorf("%s create: err = %v, want ErrPlanNotEditable", status, err)
		}
		if _, err := e.svc.UpdateTask(ctx, cid, taskID, plans.TaskUpdate{Title: set("renamed")}); !errors.Is(err, plans.ErrPlanNotEditable) {
			t.Errorf("%s update: err = %v, want ErrPlanNotEditable", status, err)
		}
		if err := e.svc.DeleteTask(ctx, cid, taskID); !errors.Is(err, plans.ErrPlanNotEditable) {
			t.Errorf("%s delete: err = %v, want ErrPlanNotEditable", status, err)
		}
		if n := e.count(`SELECT count(*) FROM tasks WHERE plan_id = $1 AND title = 'Tests'`, planID); n != 1 {
			t.Errorf("%s: the task must be untouched", status)
		}
	}
}

func TestTaskEdits_ActivePlanRemainsActiveAndPreservesProgress(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math")
	pid := e.plan(sid, "active", "2026-10-01", "2026-10-31")
	id := e.namedTask(pid, sid, subj, "Reading", "study", 10, "page", 1, "counselor")
	e.progressRow(pid, sid, id, "2026-10-03", ptr(4.0), nil, nil, nil)

	updated, err := e.svc.UpdateTask(ctx, cid, id, plans.TaskUpdate{Title: set("Revised reading"), TargetValue: set(20.0), Weight: set(2)})
	if err != nil || updated.Title != "Revised reading" || updated.TargetValue != 20 || updated.Weight != 2 {
		t.Fatalf("edit active task: %+v, %v", updated, err)
	}
	made, err := e.svc.CreateTasks(ctx, cid, pid, []plans.TaskInput{testTask(subj)})
	if err != nil || len(made) != 1 {
		t.Fatalf("add active task: %+v, %v", made, err)
	}
	if err := e.svc.DeleteTask(ctx, cid, made[0].ID); err != nil {
		t.Fatalf("delete unreported active task: %v", err)
	}
	detail, err := e.svc.Detail(ctx, cid, pid)
	if err != nil || detail.Status != "active" || len(detail.Tasks) != 1 || detail.Tasks[0].DoneSoFar != 4 || detail.Tasks[0].ProgressPct != 20 {
		t.Fatalf("active detail: %+v, %v", detail, err)
	}
}

func TestTaskEdits_ReportedTaskCannotBeDeletedOrReinterpreted(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj, other := e.subject(sid, "Math"), e.subject(sid, "Physics")
	pid := e.plan(sid, "active", "2026-10-01", "2026-10-31")
	id := e.namedTask(pid, sid, subj, "Reading", "study", 10, "page", 1, "counselor")
	e.task(pid, sid, subj)
	// Even zero progress is an existing report and must be retained.
	e.progressRow(pid, sid, id, "2026-10-03", ptr(0.0), nil, nil, nil)
	for _, patch := range []plans.TaskUpdate{
		{Unit: set("chapter")}, {SubjectID: set(other)},
		{TaskType: set("test"), Unit: set("question")},
	} {
		_, err := e.svc.UpdateTask(ctx, cid, id, patch)
		if !errors.Is(err, domain.Conflict("task_has_reports", "")) {
			t.Errorf("reinterpret reported task: %v", err)
		}
	}
	if err := e.svc.DeleteTask(ctx, cid, id); !errors.Is(err, domain.Conflict("task_has_reports", "")) {
		t.Errorf("delete reported task: %v", err)
	}
	if n := e.count(`SELECT count(*) FROM task_progress WHERE task_id = $1`, id); n != 1 {
		t.Fatalf("report was lost: %d", n)
	}
}

func TestDeleteTask_ActivePlanKeepsAtLeastOneTask(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math")
	pid := e.plan(sid, "active", "2026-10-01", "2026-10-31")
	ids := []int64{e.task(pid, sid, subj), e.task(pid, sid, subj)}
	results := make(chan error, 2)
	for _, id := range ids {
		go func() { results <- e.svc.DeleteTask(ctx, cid, id) }()
	}
	a, b := <-results, <-results
	if !((a == nil && errors.Is(b, plans.ErrLastActiveTask)) || (b == nil && errors.Is(a, plans.ErrLastActiveTask))) {
		t.Fatalf("concurrent deletions: %v, %v", a, b)
	}
	if n := e.count(`SELECT count(*) FROM tasks WHERE plan_id = $1`, pid); n != 1 {
		t.Fatalf("active plan has %d tasks", n)
	}
}

func TestTaskEdits_WaitForReportBeforeCheckingProgress(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math")
	pid := e.plan(sid, "active", "2026-10-01", "2026-10-31")
	id := e.namedTask(pid, sid, subj, "Reading", "study", 10, "page", 1, "counselor")
	e.task(pid, sid, subj)
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT id FROM study_plans WHERE id = $1 FOR SHARE`, pid); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- e.svc.DeleteTask(ctx, cid, id) }()
	e.waitForLockWaiter()
	var rid int64
	if err := tx.QueryRow(ctx, `INSERT INTO daily_reports (plan_id, student_id, report_date) VALUES ($1, $2, '2026-10-03') RETURNING id`, pid, sid).Scan(&rid); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO task_progress (plan_id, task_id, daily_report_id, amount) VALUES ($1, $2, $3, 0)`, pid, id, rid); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if !errors.Is(err, domain.Conflict("task_has_reports", "")) {
			t.Fatalf("delete after report: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("delete still blocked after report commit")
	}
}

func TestTaskEdits_ArchivedStudentIsReadOnly(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math")
	pid := e.plan(sid, "active", "2026-10-01", "2026-10-31")
	id := e.task(pid, sid, subj)
	e.exec(`UPDATE students SET is_archived = true WHERE id = $1`, sid)
	if _, err := e.svc.CreateTasks(ctx, cid, pid, []plans.TaskInput{testTask(subj)}); !errors.Is(err, domain.ErrStudentArchived) {
		t.Errorf("create: %v", err)
	}
	if _, err := e.svc.UpdateTask(ctx, cid, id, plans.TaskUpdate{Title: set("changed")}); !errors.Is(err, domain.ErrStudentArchived) {
		t.Errorf("update: %v", err)
	}
	if err := e.svc.DeleteTask(ctx, cid, id); !errors.Is(err, domain.ErrStudentArchived) {
		t.Errorf("delete: %v", err)
	}
}

func TestTaskEdits_AnotherCounselorGetsNotFound(t *testing.T) {
	e := newEnv(t)
	c1, c2 := e.counselor(), e.counselor()
	sid := e.student(c1)
	subj := e.subject(sid, "Math")
	draft := e.plan(sid, "draft", "2026-10-10", "2026-10-23")
	taskID := e.task(draft, sid, subj)

	if _, err := e.svc.CreateTasks(ctx, c2, draft, []plans.TaskInput{testTask(subj)}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("create: %v", err)
	}
	if _, err := e.svc.UpdateTask(ctx, c2, taskID, plans.TaskUpdate{Title: set("Hijack")}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("update: %v", err)
	}
	if err := e.svc.DeleteTask(ctx, c2, taskID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("delete: %v", err)
	}
	if _, err := e.svc.Detail(ctx, c2, draft); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("detail: %v", err)
	}
	if n := e.count(`SELECT count(*) FROM tasks WHERE plan_id = $1 AND title = 'Tests'`, draft); n != 1 {
		t.Error("the intruder changed or deleted the task")
	}
}

func TestUpdateTask_MergesWithCurrentValuesAndRevalidates(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	algebra, physics := e.subject(sid, "Math"), e.subject(sid, "Physics")
	draft := e.plan(sid, "draft", "2026-10-10", "2026-10-23")
	made, err := e.svc.CreateTasks(ctx, cid, draft, []plans.TaskInput{testTask(algebra)})
	if err != nil {
		t.Fatal(err)
	}
	id := made[0].ID

	got, err := e.svc.UpdateTask(ctx, cid, id, plans.TaskUpdate{TargetValue: set(150.5), Weight: set(3), SubjectID: set(physics)})
	if err != nil || got.TargetValue != 150.5 || got.Weight != 3 || got.SubjectName != "Physics" || got.Title != "100 tests" {
		t.Fatalf("update = %+v, %v", got, err)
	}
	var ve *domain.ValidationError
	// Switching to study while the unit is still 'question' is invalid on the merged result.
	if _, err := e.svc.UpdateTask(ctx, cid, id, plans.TaskUpdate{TaskType: set("study")}); !errors.As(err, &ve) || ve.Fields["unit"] != "invalid_for_task_type" {
		t.Errorf("merged validation: %v", err)
	}
	// Changing type and unit together is fine.
	if got, err := e.svc.UpdateTask(ctx, cid, id, plans.TaskUpdate{TaskType: set("study"), Unit: set("page")}); err != nil || got.TaskType != "study" || got.Unit != "page" {
		t.Errorf("type+unit = %+v, %v", got, err)
	}
	if _, err := e.svc.UpdateTask(ctx, cid, id, plans.TaskUpdate{}); !errors.As(err, &ve) || ve.Fields["body"] != "no_fields" {
		t.Errorf("empty patch: %v", err)
	}
	e.exec(`UPDATE subjects SET is_archived = true WHERE id = $1`, algebra)
	if _, err := e.svc.UpdateTask(ctx, cid, id, plans.TaskUpdate{SubjectID: set(algebra)}); !errors.As(err, &ve) || ve.Fields["subject_id"] != "subject_archived" {
		t.Errorf("archived subject: %v", err)
	}
	if _, err := e.svc.UpdateTask(ctx, cid, 999999, plans.TaskUpdate{Title: set("x")}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("missing task: %v", err)
	}
}

func TestDeleteTask_RemovesOnlyThatTask(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math")
	draft := e.plan(sid, "draft", "2026-10-10", "2026-10-23")
	made, _ := e.svc.CreateTasks(ctx, cid, draft, []plans.TaskInput{testTask(subj), studyTask(subj)})

	if err := e.svc.DeleteTask(ctx, cid, made[0].ID); err != nil {
		t.Fatal(err)
	}
	d, _ := e.svc.Detail(ctx, cid, draft)
	if len(d.Tasks) != 1 || d.Tasks[0].ID != made[1].ID {
		t.Fatalf("remaining = %+v", d.Tasks)
	}
	if err := e.svc.DeleteTask(ctx, cid, made[0].ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("second delete: %v", err)
	}
}

// Approval and task edits serialize on the plan; edits may now also follow approval.
func TestCreateTasks_RacingAnApprovalSucceeds(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math")
	draft := e.plan(sid, "draft", "2026-10-10", "2026-10-23")
	e.task(draft, sid, subj)

	var wg sync.WaitGroup
	var approveErr, createErr error
	wg.Add(2)
	go func() { defer wg.Done(); _, approveErr = e.svc.Approve(ctx, cid, draft, false) }()
	go func() {
		defer wg.Done()
		_, createErr = e.svc.CreateTasks(ctx, cid, draft, []plans.TaskInput{testTask(subj)})
	}()
	wg.Wait()

	if approveErr != nil {
		t.Fatalf("approve: %v", approveErr)
	}
	if createErr != nil {
		t.Fatalf("create: %v", createErr)
	}
	want := 2
	if n := e.count(`SELECT count(*) FROM tasks WHERE plan_id = $1`, draft); n != want {
		t.Fatalf("tasks = %d, want %d (create err: %v)", n, want, createErr)
	}
	e.assertLifecycleColumns()
}

func set[T any](v T) domain.Opt[T] { return domain.Opt[T]{Set: true, Value: v} }

func null[T any]() domain.Opt[T] { return domain.Opt[T]{Set: true, Null: true} }

func TestUpdateTask_ExplicitNullOnARequiredFieldIsARequiredError(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math")
	draft := e.plan(sid, "draft", "2026-10-10", "2026-10-23")
	id := e.task(draft, sid, subj)

	cases := map[string]plans.TaskUpdate{
		"subject_id":   {SubjectID: null[int64]()},
		"title":        {Title: null[string]()},
		"task_type":    {TaskType: null[string]()},
		"target_value": {TargetValue: null[float64]()},
		"unit":         {Unit: null[string]()},
		"weight":       {Weight: null[int]()},
	}
	for field, in := range cases {
		_, err := e.svc.UpdateTask(ctx, cid, id, in)
		var ve *domain.ValidationError
		if !errors.As(err, &ve) || ve.Fields[field] != "required" {
			t.Errorf("%s: err = %v (fields %+v)", field, err, ve)
		}
	}
	// An explicit null mixed with a valid change must not apply the valid part.
	_, err := e.svc.UpdateTask(ctx, cid, id, plans.TaskUpdate{Title: set("renamed"), Weight: null[int]()})
	var ve *domain.ValidationError
	if !errors.As(err, &ve) || ve.Fields["weight"] != "required" {
		t.Fatalf("mixed: %v", err)
	}
	if n := e.count(`SELECT count(*) FROM tasks WHERE id = $1 AND title = 'Tests'`, id); n != 1 {
		t.Fatal("a rejected patch changed the task")
	}
}

func TestPlanDetail_TasksIsAnEmptyArrayNotNull(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	draft := e.plan(e.student(cid), "draft", "2026-10-10", "2026-10-23")

	d, err := e.svc.Detail(ctx, cid, draft)
	if err != nil || d.Tasks == nil || len(d.Tasks) != 0 {
		t.Fatalf("detail = %+v, %v", d, err)
	}
	raw, err := json.Marshal(d)
	if err != nil || !strings.Contains(string(raw), `"tasks":[]`) {
		t.Fatalf("json = %s, %v", raw, err)
	}
}

func TestCreateTasks_SourceIsAlwaysCounselor(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math")
	draft := e.plan(sid, "draft", "2026-10-10", "2026-10-23")

	if _, err := e.svc.CreateTasks(ctx, cid, draft, []plans.TaskInput{testTask(subj), studyTask(subj)}); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM tasks WHERE plan_id = $1 AND source = 'counselor'`, draft); n != 2 {
		t.Fatalf("counselor-sourced tasks = %d, want 2", n)
	}
}

func TestCreateTasks_AcceptsExactlyTheBatchLimit(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math")
	draft := e.plan(sid, "draft", "2026-10-10", "2026-10-23")

	in := make([]plans.TaskInput, 100)
	for i := range in {
		in[i] = testTask(subj)
	}
	got, err := e.svc.CreateTasks(ctx, cid, draft, in)
	if err != nil || len(got) != 100 {
		t.Fatalf("got %d tasks, err %v", len(got), err)
	}
}

// Task mutations wait for lifecycle changes, then check the committed status.
func TestTaskMutations_WaitForACancellationLockAndThenSeeTheNewStatus(t *testing.T) {
	ops := map[string]func(e *env, cid, planID, taskID, subj int64) error{
		"create": func(e *env, cid, planID, _, subj int64) error {
			_, err := e.svc.CreateTasks(ctx, cid, planID, []plans.TaskInput{testTask(subj)})
			return err
		},
		"update": func(e *env, cid, _, taskID, _ int64) error {
			_, err := e.svc.UpdateTask(ctx, cid, taskID, plans.TaskUpdate{Title: set("late edit")})
			return err
		},
		"delete": func(e *env, cid, _, taskID, _ int64) error { return e.svc.DeleteTask(ctx, cid, taskID) },
	}
	for name, op := range ops {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			cid := e.counselor()
			sid := e.student(cid)
			subj := e.subject(sid, "Math")
			draft := e.plan(sid, "draft", "2026-10-10", "2026-10-23")
			taskID := e.task(draft, sid, subj)

			tx, err := e.pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(ctx) }()
			if _, err := tx.Exec(ctx, `SELECT id FROM study_plans WHERE id = $1 FOR UPDATE`, draft); err != nil {
				t.Fatal(err)
			}

			done := make(chan error, 1)
			go func() { done <- op(e, cid, draft, taskID, subj) }()
			e.waitForLockWaiter() // the operation is queued behind our FOR UPDATE, as seen from the server
			select {
			case err := <-done:
				t.Fatalf("%s did not wait for the FOR UPDATE lock on the plan (returned %v)", name, err)
			default:
			}

			if _, err := tx.Exec(ctx, `UPDATE study_plans SET status = 'cancelled' WHERE id = $1`, draft); err != nil {
				t.Fatal(err)
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-done:
				var ce *domain.ConflictError
				if !errors.Is(err, plans.ErrPlanNotEditable) || !errors.As(err, &ce) || ce.Details["status"] != "cancelled" {
					t.Fatalf("%s after cancellation: err = %v", name, err)
				}
			case <-time.After(5 * time.Second):
				t.Fatalf("%s is still blocked after the lock holder committed", name)
			}
			if n := e.count(`SELECT count(*) FROM tasks WHERE plan_id = $1 AND title = 'Tests'`, draft); n != 1 {
				t.Fatalf("tasks changed by a refused %s", name)
			}
			e.assertLifecycleColumns()
		})
	}
}

// persianTitle is n runes of a two-byte letter (U+0627), so rune and byte counts differ.
func persianTitle(n int) string { return strings.Repeat(string(rune(0x0627)), n) }

func TestCreateTasks_TitleLimitCountsRunesNotBytes(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math")
	draft := e.plan(sid, "draft", "2026-10-10", "2026-10-23")

	in := testTask(subj)
	in.Title = persianTitle(200)
	got, err := e.svc.CreateTasks(ctx, cid, draft, []plans.TaskInput{in})
	if err != nil || len(got) != 1 || got[0].Title != in.Title {
		t.Fatalf("200 runes: %+v, %v", got, err)
	}
	var ve *domain.ValidationError
	in.Title = persianTitle(201)
	if _, err := e.svc.CreateTasks(ctx, cid, draft, []plans.TaskInput{in}); !errors.As(err, &ve) || ve.Fields["tasks[0].title"] != "too_long" {
		t.Fatalf("201 runes: %v", err)
	}
	// The same limits apply to a patch.
	if _, err := e.svc.UpdateTask(ctx, cid, got[0].ID, plans.TaskUpdate{Title: set(persianTitle(201))}); !errors.As(err, &ve) || ve.Fields["title"] != "too_long" {
		t.Errorf("patch 201 runes: %v", err)
	}
	for name, bad := range map[string]string{"NUL": "a\x00b", "invalid UTF-8": "a\xffb"} {
		if _, err := e.svc.UpdateTask(ctx, cid, got[0].ID, plans.TaskUpdate{Title: set(bad)}); !errors.As(err, &ve) || ve.Fields["title"] != "invalid" {
			t.Errorf("patch %s: %v", name, err)
		}
	}
	if n := e.count(`SELECT count(*) FROM tasks WHERE plan_id = $1`, draft); n != 1 {
		t.Fatalf("tasks = %d, want 1", n)
	}
}

func TestUpdateTask_TargetThatRoundsToZeroIsAFieldErrorNotADatabaseError(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math")
	draft := e.plan(sid, "draft", "2026-10-10", "2026-10-23")
	id := e.task(draft, sid, subj)

	for target, code := range map[float64]string{1e-8: "must_be_positive", 0.004: "invalid", 0: "must_be_positive"} {
		var ve *domain.ValidationError
		if _, err := e.svc.UpdateTask(ctx, cid, id, plans.TaskUpdate{TargetValue: set(target)}); !errors.As(err, &ve) || ve.Fields["target_value"] != code {
			t.Errorf("target %v: err = %v, want field error %s", target, err, code)
		}
	}
	if n := e.count(`SELECT count(*) FROM tasks WHERE id = $1 AND target_value = 10`, id); n != 1 {
		t.Fatal("a rejected patch changed the target")
	}
	// The smallest valid target still works.
	if got, err := e.svc.UpdateTask(ctx, cid, id, plans.TaskUpdate{TargetValue: set(0.01)}); err != nil || got.TargetValue != 0.01 {
		t.Fatalf("0.01: %+v, %v", got, err)
	}
}

func TestUpdateTask_LeavingAnArchivedSubjectUnchangedStillSucceeds(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math")
	draft := e.plan(sid, "draft", "2026-10-10", "2026-10-23")
	id := e.task(draft, sid, subj)
	e.exec(`UPDATE subjects SET is_archived = true WHERE id = $1`, subj)

	got, err := e.svc.UpdateTask(ctx, cid, id, plans.TaskUpdate{Title: set("still editable")})
	if err != nil || got.Title != "still editable" || got.SubjectID != subj {
		t.Fatalf("patch without subject: %+v, %v", got, err)
	}
	// Naming the same (archived) subject again is not a change either.
	if got, err := e.svc.UpdateTask(ctx, cid, id, plans.TaskUpdate{SubjectID: set(subj), Weight: set(4)}); err != nil || got.Weight != 4 {
		t.Fatalf("patch with the unchanged subject: %+v, %v", got, err)
	}
}

// While another transaction holds the task row, a patch must queue behind it (the task is read FOR NO KEY
// UPDATE) and merge with what that transaction committed instead of writing back a stale copy.
func TestUpdateTask_ConcurrentPatchesOfOneTaskDoNotLoseAChange(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math")
	draft := e.plan(sid, "draft", "2026-10-10", "2026-10-23")
	id := e.task(draft, sid, subj)

	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT id FROM tasks WHERE id = $1 FOR UPDATE`, id); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := e.svc.UpdateTask(ctx, cid, id, plans.TaskUpdate{Weight: set(5)})
		done <- err
	}()
	e.waitForLockWaiter()
	if _, err := tx.Exec(ctx, `UPDATE tasks SET title = 'Renamed first' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("patch: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("patch still blocked after the lock holder committed")
	}
	if n := e.count(`SELECT count(*) FROM tasks WHERE id = $1 AND title = 'Renamed first' AND weight = 5`, id); n != 1 {
		t.Fatal("one of the two concurrent changes was lost")
	}
}

// A patch queued behind a delete of the same task must report not found, not an internal error.
func TestUpdateTask_RacingADeleteOfTheSameTaskIsNotFound(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math")
	draft := e.plan(sid, "draft", "2026-10-10", "2026-10-23")
	id := e.task(draft, sid, subj)

	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `DELETE FROM tasks WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := e.svc.UpdateTask(ctx, cid, id, plans.TaskUpdate{Title: set("too late")})
		done <- err
	}()
	e.waitForLockWaiter()
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("patch after the task was deleted: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("patch still blocked after the lock holder committed")
	}
}

// Real concurrency, no choreography: whichever wins, the loser must get a clean outcome.
func TestUpdateAndDeleteTask_RacingNeverReturnAnInternalError(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math")
	draft := e.plan(sid, "draft", "2026-10-10", "2026-10-23")

	for i := 0; i < 15; i++ {
		id := e.task(draft, sid, subj)
		var wg sync.WaitGroup
		var updateErr, deleteErr error
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, updateErr = e.svc.UpdateTask(ctx, cid, id, plans.TaskUpdate{Title: set("racing")})
		}()
		go func() { defer wg.Done(); deleteErr = e.svc.DeleteTask(ctx, cid, id) }()
		wg.Wait()
		if updateErr != nil && !errors.Is(updateErr, domain.ErrNotFound) {
			t.Fatalf("round %d update: %v", i, updateErr)
		}
		if deleteErr != nil {
			t.Fatalf("round %d delete: %v", i, deleteErr)
		}
	}
}

// progressRow inserts one daily report (with its entry) for a task of an active plan, straight into the tables.
func (e *env) progressRow(planID, studentID, taskID int64, date string, amount *float64, correct, wrong, blank *int) {
	e.t.Helper()
	rid := e.insertID(`INSERT INTO daily_reports (plan_id, student_id, report_date) VALUES ($1, $2, $3) RETURNING id`,
		planID, studentID, day(date))
	e.exec(`INSERT INTO task_progress (plan_id, task_id, daily_report_id, amount, correct_count, wrong_count, blank_count)
	        VALUES ($1, $2, $3, $4, $5, $6, $7)`, planID, taskID, rid, amount, correct, wrong, blank)
}

func TestDetail_ShowsLiveProgress(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math")
	active := e.plan(sid, "active", "2026-10-01", "2026-10-31")
	study := e.namedTask(active, sid, subj, "Reading", "study", 5, "chapter", 1, "counselor")
	test := e.namedTask(active, sid, subj, "Tests", "test", 60, "question", 1, "counselor")
	idle := e.namedTask(active, sid, subj, "Idle tests", "test", 10, "question", 1, "counselor")
	e.progressRow(active, sid, study, "2026-10-03", ptr(1.0), nil, nil, nil)
	e.progressRow(active, sid, study, "2026-10-04", ptr(2.0), nil, nil, nil)
	e.progressRow(active, sid, test, "2026-10-05", nil, ptr(12), ptr(6), ptr(3))
	e.progressRow(active, sid, test, "2026-10-06", nil, ptr(8), ptr(3), ptr(3))

	d, err := e.svc.Detail(ctx, cid, active)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Tasks) != 3 || d.Tasks[0].ID != study || d.Tasks[1].ID != test || d.Tasks[2].ID != idle {
		t.Fatalf("tasks = %+v, want study, test, idle in id order", d.Tasks)
	}
	s, ts, id := d.Tasks[0], d.Tasks[1], d.Tasks[2]
	if s.DoneSoFar != 3 || s.ProgressPct != 60 || s.Attempted != nil || s.ScorePct != nil {
		t.Errorf("study = %+v, want done 3, progress 60, attempted nil, score nil", s)
	}
	if ts.DoneSoFar != 35 || ts.ProgressPct != 58.33 || ts.Attempted == nil || *ts.Attempted != 35 ||
		ts.ScorePct == nil || *ts.ScorePct != 48.57 {
		t.Errorf("test = %+v, want done 35, progress 58.33, attempted 35, score 48.57", ts)
	}
	if id.DoneSoFar != 0 || id.ProgressPct != 0 || id.Attempted == nil || *id.Attempted != 0 || id.ScorePct != nil {
		t.Errorf("idle test = %+v, want zero progress, attempted 0, score nil (never 0)", id)
	}
	if ts.Title != "Tests" || ts.SubjectName != "Math" || ts.TargetValue != 60 {
		t.Errorf("embedded task fields lost: %+v", ts.Task)
	}

	raw, err := json.Marshal(d.Tasks[0])
	if err != nil || !strings.Contains(string(raw), `"score_pct":null`) || !strings.Contains(string(raw), `"attempted":null`) ||
		!strings.Contains(string(raw), `"progress_pct":60`) || !strings.Contains(string(raw), `"title":"Reading"`) {
		t.Fatalf("study task json = %s, %v", raw, err)
	}

	// A draft has no reports: every task shows zero progress and no score.
	draft := e.plan(sid, "draft", "2026-11-01", "2026-11-10")
	e.namedTask(draft, sid, subj, "Next tests", "test", 40, "question", 1, "counselor")
	e.namedTask(draft, sid, subj, "Next reading", "study", 4, "page", 1, "counselor")
	dd, err := e.svc.Detail(ctx, cid, draft)
	if err != nil || len(dd.Tasks) != 2 {
		t.Fatalf("draft detail = %+v, %v", dd, err)
	}
	for _, task := range dd.Tasks {
		if task.DoneSoFar != 0 || task.ProgressPct != 0 || task.ScorePct != nil {
			t.Errorf("draft task = %+v, want zero progress and nil score", task)
		}
	}
}

func TestDetail_ProgressIsCappedAtOneHundred(t *testing.T) {
	e := newEnv(t)
	cid := e.counselor()
	sid := e.student(cid)
	subj := e.subject(sid, "Math")
	active := e.plan(sid, "active", "2026-10-01", "2026-10-31")
	study := e.namedTask(active, sid, subj, "Reading", "study", 4, "page", 1, "counselor")
	e.progressRow(active, sid, study, "2026-10-03", ptr(9.0), nil, nil, nil)

	d, err := e.svc.Detail(ctx, cid, active)
	if err != nil || len(d.Tasks) != 1 {
		t.Fatalf("detail = %+v, %v", d, err)
	}
	if d.Tasks[0].DoneSoFar != 9 || d.Tasks[0].ProgressPct != 100 {
		t.Errorf("task = %+v, want raw done 9 and progress capped at 100", d.Tasks[0])
	}
}
