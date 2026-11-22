package ai_test

import (
	"math"
	"strings"
	"testing"

	"konkoor/internal/ai"
)

func nonFinitePlanContext() ai.PlanContext {
	pc := samplePlanContext()
	pc.OverallCompletionPct = math.NaN()
	pc.AdherencePct = math.Inf(1)
	pc.Subjects[0].CompletionPct = math.NaN() // e.g. 0/0 for a subject with no tasks
	pc.Subjects[0].ScorePct = f64p(math.Inf(-1))
	pc.Subjects[0].PrevTargets[0].Total = math.NaN()
	pc.Subjects[1].ScorePct = f64p(math.NaN())
	return pc
}

func assertNonFiniteSanitized(t *testing.T, user string) {
	t.Helper()
	m := jsonPart(t, user)
	if len(m) == 0 || m["track"] != "تجربی" {
		t.Fatalf("the context was dropped:\n%s", user)
	}
	if m["overall_completion_pct"] != float64(0) || m["adherence_pct"] != float64(0) {
		t.Errorf("plan numbers: %v %v", m["overall_completion_pct"], m["adherence_pct"])
	}
	subjects, _ := m["subjects"].([]any)
	if len(subjects) != 2 {
		t.Fatalf("subjects = %v", m["subjects"])
	}
	s0 := subjects[0].(map[string]any)
	if s0["completion_pct"] != float64(0) || s0["score_pct"] != nil || s0["name"] != "زیست" {
		t.Errorf("subject 0 = %v", s0)
	}
	if prev := s0["prev_targets"].([]any)[0].(map[string]any); prev["total"] != float64(0) || prev["unit"] != "question" {
		t.Errorf("prev target = %v", prev)
	}
	if subjects[1].(map[string]any)["score_pct"] != nil {
		t.Errorf("subject 1 score_pct = %v", subjects[1].(map[string]any)["score_pct"])
	}
}

func TestNotesRequestSanitizesNonFiniteNumbers(t *testing.T) {
	pc := nonFinitePlanContext()
	assertNonFiniteSanitized(t, ai.NotesRequest(pc).User)
	if !math.IsNaN(pc.OverallCompletionPct) || !math.IsNaN(*pc.Subjects[1].ScorePct) {
		t.Error("the caller's context was modified")
	}
}

func TestNextPlanRequestSanitizesNonFiniteNumbers(t *testing.T) {
	tasks := sampleTasks()
	tasks[0].Target = math.NaN()
	tasks[1].Target = math.Inf(1)
	user := ai.NextPlanRequest(nonFinitePlanContext(), tasks, 7).User
	assertNonFiniteSanitized(t, user)
	got, _ := jsonPart(t, user)["tasks"].([]any)
	if len(got) != 2 || got[0].(map[string]any)["target"] != float64(0) || got[1].(map[string]any)["target"] != float64(0) {
		t.Errorf("tasks = %v", got)
	}
	if !math.IsNaN(tasks[0].Target) {
		t.Error("the caller's tasks were modified")
	}
}

func TestCopyMessageRequestSanitizesNonFiniteNumbers(t *testing.T) {
	mc := ai.MessageContext{StartJalali: "۱۴۰۵/۰۱/۰۱", EndJalali: "۱۴۰۵/۰۱/۰۷", Days: 7,
		Tasks: []ai.MessageTask{{SubjectName: "زیست", Title: "فصل اول", Unit: "question", Target: math.NaN()}}}
	user := ai.CopyMessageRequest(mc).User
	m := jsonPart(t, user)
	tasks, _ := m["tasks"].([]any)
	if m["start_jalali"] != "۱۴۰۵/۰۱/۰۱" || len(tasks) != 1 || tasks[0].(map[string]any)["target"] != float64(0) {
		t.Errorf("message context = %s", user)
	}
}

func TestRequestsNeverCarryAnEmptyContext(t *testing.T) {
	for name, user := range map[string]string{
		"notes":    ai.NotesRequest(ai.PlanContext{}).User,
		"nextplan": ai.NextPlanRequest(ai.PlanContext{}, nil, 7).User,
		"copy":     ai.CopyMessageRequest(ai.MessageContext{}).User,
	} {
		if strings.HasPrefix(user, "{}") || len(jsonPart(t, user)) == 0 {
			t.Errorf("%s: empty context: %s", name, user)
		}
	}
}
