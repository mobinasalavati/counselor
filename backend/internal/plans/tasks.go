package plans

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"konkoor/internal/analytics"
	"konkoor/internal/domain"
	"konkoor/internal/numeric"
	"konkoor/internal/store"
	"konkoor/internal/txn"
)

const (
	maxTaskTitleRunes = 200
	maxTaskBatch      = 100
	maxTaskWeight     = 100
)

// Task is the API view of a task with its subject's name and the plan-relative target.
type Task struct {
	ID          int64   `json:"id"`
	PlanID      int64   `json:"plan_id"`
	SubjectID   int64   `json:"subject_id"`
	SubjectName string  `json:"subject_name"`
	Title       string  `json:"title"`
	TaskType    string  `json:"task_type"`
	TargetValue float64 `json:"target_value"`
	Unit        string  `json:"unit"`
	Weight      int32   `json:"weight"`
	Source      string  `json:"source"`
}

// TaskProgress is a task of GET /plans/:id with what has been reported against it so far (spec section 6-1).
// DoneSoFar is the raw sum (study: amounts; test: attempted) and ProgressPct is min(done/target, 1) * 100
// rounded to 2 decimals. Attempted and ScorePct are nil for a study task; ScorePct is also nil (never 0) for a
// test task with no attempted question, and it is not clamped. Both are always present in the JSON.
type TaskProgress struct {
	Task
	DoneSoFar   float64  `json:"done_so_far"`
	ProgressPct float64  `json:"progress_pct"`
	Attempted   *int64   `json:"attempted"`
	ScorePct    *float64 `json:"score_pct"`
}

// PlanDetail is GET /plans/:id: the plan with its tasks and their live progress.
type PlanDetail struct {
	Plan
	Tasks []TaskProgress `json:"tasks"`
}

// TaskInput is one item of a batch create. There is deliberately no source: tasks made through the API
// are always 'counselor' (the column default).
type TaskInput struct {
	SubjectID   int64   `json:"subject_id"`
	Title       string  `json:"title"`
	TaskType    string  `json:"task_type"`
	TargetValue float64 `json:"target_value"`
	Unit        string  `json:"unit"`
	Weight      *int    `json:"weight"` // default 1
}

// TaskUpdate carries only the fields to change; the rest keep their current values. None of the task
// columns is nullable, so an explicit JSON null is a "required" field error, not a way to clear a value.
type TaskUpdate struct {
	SubjectID   domain.Opt[int64]   `json:"subject_id"`
	Title       domain.Opt[string]  `json:"title"`
	TaskType    domain.Opt[string]  `json:"task_type"`
	TargetValue domain.Opt[float64] `json:"target_value"`
	Unit        domain.Opt[string]  `json:"unit"`
	Weight      domain.Opt[int]     `json:"weight"`
}

func (u TaskUpdate) empty() bool {
	return !u.SubjectID.Set && !u.Title.Set && !u.TaskType.Set && !u.TargetValue.Set && !u.Unit.Set && !u.Weight.Set
}

// nullFields records "required" for every field sent as an explicit JSON null.
func (u TaskUpdate) nullFields(fe domain.FieldErrors) {
	for _, f := range []struct {
		name string
		null bool
	}{
		{"subject_id", u.SubjectID.Set && u.SubjectID.Null},
		{"title", u.Title.Set && u.Title.Null},
		{"task_type", u.TaskType.Set && u.TaskType.Null},
		{"target_value", u.TargetValue.Set && u.TargetValue.Null},
		{"unit", u.Unit.Set && u.Unit.Null},
		{"weight", u.Weight.Set && u.Weight.Null},
	} {
		if f.null {
			fe.Add(f.name, "required")
		}
	}
}

// pick returns the patched value when the field is set to a value, otherwise the current one.
func pick[T any](o domain.Opt[T], current T) T {
	if o.Set && !o.Null {
		return o.Value
	}
	return current
}

func taskView(r store.ListTasksForPlanRow) Task {
	return Task{
		ID: r.ID, PlanID: r.PlanID, SubjectID: r.SubjectID, SubjectName: r.SubjectName, Title: r.Title,
		TaskType: r.TaskType, TargetValue: numeric.ToFloat(r.TargetValue), Unit: r.Unit, Weight: r.Weight, Source: r.Source,
	}
}

func taskProgressView(r store.ListTasksWithTotalsForCounselorRow) TaskProgress {
	target := numeric.ToFloat(r.TargetValue)
	facts := analytics.TaskFacts{
		TaskID: r.ID, SubjectID: r.SubjectID, TaskType: r.TaskType, Target: target, Weight: r.Weight,
		AmountTotal: numeric.ToFloat(r.AmountTotal), Correct: r.CorrectTotal, Wrong: r.WrongTotal, Blank: r.BlankTotal,
	}
	tp := TaskProgress{
		Task: Task{
			ID: r.ID, PlanID: r.PlanID, SubjectID: r.SubjectID, SubjectName: r.SubjectName, Title: r.Title,
			TaskType: r.TaskType, TargetValue: target, Unit: r.Unit, Weight: r.Weight, Source: r.Source,
		},
		DoneSoFar:   facts.DoneSoFar(),
		ProgressPct: analytics.Round2(analytics.ProgressPct(facts)),
	}
	if r.TaskType == "test" {
		attempted := facts.Attempted()
		tp.Attempted = &attempted
		tp.ScorePct = analytics.ScorePct(r.CorrectTotal, r.WrongTotal, attempted)
	}
	return tp
}

type cleanedTask struct {
	subjectID int64
	title     string
	taskType  string
	unit      string
	target    pgtype.Numeric
	weight    int32
}

func validUnit(u string) bool {
	switch u {
	case "question", "page", "session", "chapter", "item":
		return true
	}
	return false
}

// cleanTask mirrors the table CHECKs (chk_unit_matches_type, target_value > 0, weight > 0) so the
// counselor gets a per-field 400 instead of a database error. Problems are recorded in fe under prefix.
func cleanTask(prefix string, subjectID int64, title, taskType string, target float64, unit string, weight int, fe domain.FieldErrors) cleanedTask {
	c := cleanedTask{subjectID: subjectID}
	if subjectID <= 0 {
		fe.Add(prefix+"subject_id", "required")
	}
	t, code := domain.CleanText(title, maxTaskTitleRunes, true)
	if code != "" {
		fe.Add(prefix+"title", code)
	}
	c.title = t
	typeOK := taskType == "study" || taskType == "test"
	if typeOK {
		c.taskType = taskType
	} else {
		fe.Add(prefix+"task_type", "invalid_choice")
	}
	unitOK := validUnit(unit)
	if unitOK {
		c.unit = unit
	} else {
		fe.Add(prefix+"unit", "invalid_choice")
	}
	if typeOK && unitOK && (taskType == "test") != (unit == "question") {
		fe.Add(prefix+"unit", "invalid_for_task_type")
	}
	n, err := numeric.FromFloat(target)
	switch {
	case err != nil:
		fe.Add(prefix+"target_value", "invalid")
	case target < 0.005: // FromFloat accepts noise like 1e-8, which stores as 0.00 and would trip the CHECK
		fe.Add(prefix+"target_value", "must_be_positive")
	default:
		c.target = n
	}
	if weight < 1 || weight > maxTaskWeight {
		fe.Add(prefix+"weight", "out_of_range")
	} else {
		c.weight = int32(weight)
	}
	return c
}

// subjectProblem explains why subjectID cannot be used by a plan of this student: "unknown_subject"
// covers both a missing subject and another student's (indistinguishable on purpose), "subject_archived"
// a retired one. "" means usable.
func subjectProblem(known map[int64]bool, subjectID int64) string {
	archived, found := known[subjectID]
	switch {
	case !found:
		return "unknown_subject"
	case archived:
		return "subject_archived"
	}
	return ""
}

func loadSubjects(ctx context.Context, q *store.Queries, counselorID, studentID int64, ids []int64) (map[int64]bool, error) {
	rows, err := q.ListSubjectsByIDsForStudent(ctx, store.ListSubjectsByIDsForStudentParams{Ids: ids, StudentID: studentID, CounselorID: counselorID})
	if err != nil {
		return nil, fmt.Errorf("load subjects: %w", err)
	}
	known := make(map[int64]bool, len(rows))
	for _, r := range rows {
		known[r.ID] = r.IsArchived
	}
	return known, nil
}

// Task edits hold the plan FOR UPDATE before inspecting its status or reports. This serializes them
// with lifecycle changes, other task edits and report writes, which hold the same plan FOR SHARE.
func lockEditablePlan(ctx context.Context, q *store.Queries, counselorID, planID int64) (store.StudyPlan, error) {
	p, err := lockPlan(ctx, q, counselorID, planID)
	return requireEditablePlan(ctx, q, counselorID, p, err)
}

func lockEditablePlanOfTask(ctx context.Context, q *store.Queries, counselorID, taskID int64) (store.StudyPlan, error) {
	p, err := q.GetTaskPlanForCounselor(ctx, store.GetTaskPlanForCounselorParams{TaskID: taskID, CounselorID: counselorID})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.StudyPlan{}, domain.ErrNotFound
	}
	if err != nil {
		return store.StudyPlan{}, err
	}
	return lockEditablePlan(ctx, q, counselorID, p.ID)
}

func requireEditablePlan(ctx context.Context, q *store.Queries, counselorID int64, p store.StudyPlan, err error) (store.StudyPlan, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return store.StudyPlan{}, domain.ErrNotFound
	}
	if err != nil {
		return store.StudyPlan{}, fmt.Errorf("lock plan: %w", err)
	}
	if p.Status != StatusDraft && p.Status != StatusActive {
		return store.StudyPlan{}, ErrPlanNotEditable.With(map[string]any{"status": p.Status})
	}
	archived, err := q.GetOwnedStudentState(ctx, store.GetOwnedStudentStateParams{ID: p.StudentID, CounselorID: counselorID})
	if err != nil {
		return store.StudyPlan{}, fmt.Errorf("get student state: %w", err)
	}
	if archived {
		return store.StudyPlan{}, domain.ErrStudentArchived
	}
	return p, nil
}

// CreateTasks inserts the whole batch into a draft or active plan in one transaction.
func (s *Service) CreateTasks(ctx context.Context, counselorID, planID int64, in []TaskInput) ([]Task, error) {
	if len(in) == 0 {
		return nil, &domain.ValidationError{Fields: map[string]string{"body": "empty"}}
	}
	if len(in) > maxTaskBatch {
		return nil, &domain.ValidationError{Fields: map[string]string{"body": "too_many"}}
	}
	fe := domain.FieldErrors{}
	cleaned := make([]cleanedTask, len(in))
	subjectIDs := make([]int64, 0, len(in))
	for i, t := range in {
		weight := 1
		if t.Weight != nil {
			weight = *t.Weight
		}
		cleaned[i] = cleanTask(fmt.Sprintf("tasks[%d].", i), t.SubjectID, t.Title, t.TaskType, t.TargetValue, t.Unit, weight, fe)
		subjectIDs = append(subjectIDs, t.SubjectID)
	}
	if err := fe.Err(); err != nil {
		return nil, err
	}

	out := make([]Task, 0, len(in))
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		p, err := lockEditablePlan(ctx, q, counselorID, planID)
		if err != nil {
			return err
		}
		known, err := loadSubjects(ctx, q, counselorID, p.StudentID, subjectIDs)
		if err != nil {
			return err
		}
		sfe := domain.FieldErrors{}
		for i, c := range cleaned {
			if problem := subjectProblem(known, c.subjectID); problem != "" {
				sfe.Add(fmt.Sprintf("tasks[%d].subject_id", i), problem)
			}
		}
		if err := sfe.Err(); err != nil {
			return err
		}
		created := make(map[int64]bool, len(cleaned))
		for _, c := range cleaned {
			id, err := q.InsertTask(ctx, store.InsertTaskParams{
				PlanID: p.ID, StudentID: p.StudentID, SubjectID: c.subjectID, Title: c.title, TaskType: c.taskType,
				TargetValue: c.target, Unit: c.unit, Weight: c.weight,
			})
			if err != nil {
				return fmt.Errorf("insert task: %w", err)
			}
			created[id] = true
		}
		rows, err := q.ListTasksForPlan(ctx, store.ListTasksForPlanParams{PlanID: p.ID, CounselorID: counselorID})
		if err != nil {
			return fmt.Errorf("list tasks: %w", err)
		}
		for _, r := range rows { // ordered by id, which is insertion order
			if created[r.ID] {
				out = append(out, taskView(r))
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// UpdateTask edits a draft or active task. Reported tasks retain their subject, type and unit so that
// existing progress remains meaningful; their title, target and weight may still change.
func (s *Service) UpdateTask(ctx context.Context, counselorID, taskID int64, in TaskUpdate) (Task, error) {
	if in.empty() {
		return Task{}, &domain.ValidationError{Fields: map[string]string{"body": "no_fields"}}
	}
	nullFE := domain.FieldErrors{}
	in.nullFields(nullFE)
	if err := nullFE.Err(); err != nil {
		return Task{}, err
	}
	var out Task
	err := txn.Run(ctx, s.pool, func(q *store.Queries) error {
		p, err := lockEditablePlanOfTask(ctx, q, counselorID, taskID)
		if err != nil {
			return err
		}
		cur, err := q.GetTaskInPlan(ctx, store.GetTaskInPlanParams{ID: taskID, PlanID: p.ID, CounselorID: counselorID})
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("get task: %w", err)
		}

		subjectID := pick(in.SubjectID, cur.SubjectID)
		fe := domain.FieldErrors{}
		c := cleanTask("", subjectID, pick(in.Title, cur.Title), pick(in.TaskType, cur.TaskType),
			pick(in.TargetValue, numeric.ToFloat(cur.TargetValue)), pick(in.Unit, cur.Unit), pick(in.Weight, int(cur.Weight)), fe)
		if subjectID != cur.SubjectID && subjectID > 0 {
			known, err := loadSubjects(ctx, q, counselorID, p.StudentID, []int64{subjectID})
			if err != nil {
				return err
			}
			if problem := subjectProblem(known, subjectID); problem != "" {
				fe.Add("subject_id", problem)
			}
		}
		if err := fe.Err(); err != nil {
			return err
		}
		if c.subjectID != cur.SubjectID || c.taskType != cur.TaskType || c.unit != cur.Unit {
			hasReports, err := q.TaskHasReports(ctx, store.TaskHasReportsParams{TaskID: taskID, PlanID: p.ID})
			if err != nil {
				return fmt.Errorf("check task reports: %w", err)
			}
			if hasReports {
				return ErrTaskHasReports
			}
		}
		n, err := q.UpdateTaskFields(ctx, store.UpdateTaskFieldsParams{
			SubjectID: c.subjectID, Title: c.title, TaskType: c.taskType, TargetValue: c.target, Unit: c.unit, Weight: c.weight,
			ID: taskID, PlanID: p.ID, CounselorID: counselorID,
		})
		if err != nil {
			return fmt.Errorf("update task: %w", err)
		}
		if n == 0 {
			return domain.ErrNotFound // unreachable while GetTaskInPlan holds the row; kept so a miss is never a 500
		}
		rows, err := q.ListTasksForPlan(ctx, store.ListTasksForPlanParams{PlanID: p.ID, CounselorID: counselorID})
		if err != nil {
			return fmt.Errorf("list tasks: %w", err)
		}
		for _, r := range rows {
			if r.ID == taskID {
				out = taskView(r)
			}
		}
		return nil
	})
	if err != nil {
		return Task{}, err
	}
	return out, nil
}

// DeleteTask removes an unreported task, keeping at least one task on an active plan.
func (s *Service) DeleteTask(ctx context.Context, counselorID, taskID int64) error {
	return txn.Run(ctx, s.pool, func(q *store.Queries) error {
		p, err := lockEditablePlanOfTask(ctx, q, counselorID, taskID)
		if err != nil {
			return err
		}
		hasReports, err := q.TaskHasReports(ctx, store.TaskHasReportsParams{TaskID: taskID, PlanID: p.ID})
		if err != nil {
			return fmt.Errorf("check task reports: %w", err)
		}
		if hasReports {
			return ErrTaskHasReports
		}
		if p.Status == StatusActive {
			count, err := q.CountTasksForPlan(ctx, store.CountTasksForPlanParams{PlanID: p.ID, CounselorID: counselorID})
			if err != nil {
				return fmt.Errorf("count plan tasks: %w", err)
			}
			if count <= 1 {
				return ErrLastActiveTask
			}
		}
		n, err := q.DeleteTaskInPlan(ctx, store.DeleteTaskInPlanParams{ID: taskID, PlanID: p.ID, CounselorID: counselorID})
		if err != nil {
			return fmt.Errorf("delete task: %w", err)
		}
		if n == 0 {
			return domain.ErrNotFound // removed by a concurrent request after the lock query
		}
		return nil
	})
}

// Detail is the plan with its tasks and their live progress (spec section 10 GET /plans/:id). Tasks is never
// nil.
func (s *Service) Detail(ctx context.Context, counselorID, id int64) (PlanDetail, error) {
	p, err := s.Get(ctx, counselorID, id)
	if err != nil {
		return PlanDetail{}, err
	}
	rows, err := s.q.ListTasksWithTotalsForCounselor(ctx, store.ListTasksWithTotalsForCounselorParams{PlanID: id, CounselorID: counselorID})
	if err != nil {
		return PlanDetail{}, fmt.Errorf("list tasks: %w", err)
	}
	tasks := make([]TaskProgress, 0, len(rows))
	for _, r := range rows {
		tasks = append(tasks, taskProgressView(r))
	}
	return PlanDetail{Plan: p, Tasks: tasks}, nil
}
