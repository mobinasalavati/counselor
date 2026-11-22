package ai_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"konkoor/internal/ai"
)

func sampleTasks() []ai.TaskContext {
	return []ai.TaskContext{
		{TaskID: 101, SubjectID: 11, TaskType: "test", Unit: "question", Target: 100, Weight: 2},
		{TaskID: 102, SubjectID: 12, TaskType: "study", Unit: "page", Target: 40, Weight: 1},
	}
}

func TestNextPlanRequest(t *testing.T) {
	req := ai.NextPlanRequest(samplePlanContext(), sampleTasks(), 7)
	if req.MaxTokens != 2000 || req.Purpose != ai.PurposeNextPlan {
		t.Fatalf("MaxTokens=%d Purpose=%s", req.MaxTokens, req.Purpose)
	}
	assertStrictSchema(t, req.Schema)

	m := jsonPart(t, req.User)
	if _, ok := m["name"]; ok {
		t.Error("top-level name key present")
	}
	if m["next_plan_days"] != float64(7) {
		t.Errorf("next_plan_days = %v", m["next_plan_days"])
	}
	tasks, _ := m["tasks"].([]any)
	if len(tasks) != 2 {
		t.Fatalf("tasks = %v", m["tasks"])
	}
	first := tasks[0].(map[string]any)
	for _, k := range []string{"task_id", "subject_id", "task_type", "unit", "target"} {
		if _, ok := first[k]; !ok {
			t.Errorf("task lacks %q: %v", k, first)
		}
	}
	if first["task_id"] != float64(101) || first["unit"] != "question" || first["target"] != float64(100) {
		t.Errorf("task = %v", first)
	}
	if _, ok := first["title"]; ok {
		t.Error("task titles must not be sent")
	}
	if !strings.Contains(req.User, "<student_notes>") {
		t.Error("notes block missing")
	}
	if !strings.Contains(req.System, "plan_days") && !strings.Contains(req.System, "next_plan_days") {
		t.Error("system prompt must tell the model what to size targets for")
	}
}

func TestParseTargetsClampsAndFilters(t *testing.T) {
	prev := map[ai.SubjectUnit]float64{
		{SubjectID: 11, Unit: "question"}: 100,
		// subject 12 / page has no previous target: falls to the floor window.
	}
	content := `{"targets":[
		{"task_id":101,"target":400},
		{"task_id":102,"target":37.4},
		{"task_id":999,"target":5},
		{"task_id":101,"target":20}]}`
	got, err := ai.ParseTargets(content, sampleTasks(), prev)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[101] != 150 || got[102] != 5 {
		t.Errorf("got %v, want map[101:150 102:5]", got)
	}
}

func TestParseTargetsDropsOnlyTheBadTask(t *testing.T) {
	for name, bad := range map[string]string{
		"string": `"NaN"`, "text": `"زیاد"`, "null": `null`, "object": `{}`, "huge": `1e999`,
	} {
		content := `{"targets":[{"task_id":101,"target":` + bad + `},{"task_id":102,"target":10}]}`
		got, err := ai.ParseTargets(content, sampleTasks(), map[ai.SubjectUnit]float64{{SubjectID: 12, Unit: "page"}: 10})
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if _, ok := got[101]; ok || got[102] != 10 || len(got) != 1 {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

func TestParseTargetsUnknownUnitDropsTask(t *testing.T) {
	tasks := []ai.TaskContext{{TaskID: 1, SubjectID: 1, Unit: "hour"}}
	got, err := ai.ParseTargets(`{"targets":[{"task_id":1,"target":5}]}`, tasks, nil)
	if err != nil || len(got) != 0 {
		t.Errorf("got %v, %v", got, err)
	}
}

func TestParseTargetsZeroValidIsEmptyNotError(t *testing.T) {
	for _, c := range []string{`{"targets":[]}`, `{"targets":[{"task_id":999,"target":5}]}`, `{}`} {
		got, err := ai.ParseTargets(c, sampleTasks(), nil)
		if err != nil || got == nil || len(got) != 0 {
			t.Errorf("%s: got %v, %v", c, got, err)
		}
	}
}

func TestParseTargetsInvalid(t *testing.T) {
	cases := map[string]string{
		"not json":      `هدف‌ها: ۱۰۰`,
		"extra key":     `{"targets":[],"x":1}`,
		"extra nested":  `{"targets":[{"task_id":101,"target":5,"why":"x"}]}`,
		"trailing data": `{"targets":[]} extra`,
		"bad task id":   `{"targets":[{"task_id":"101","target":5}]}`,
		"empty":         ``,
	}
	for name, c := range cases {
		if _, err := ai.ParseTargets(c, sampleTasks(), nil); !errors.Is(err, ai.ErrInvalidOutput) {
			t.Errorf("%s: err = %v, want ErrInvalidOutput", name, err)
		}
	}
}

func TestNextPlanSchemaIsValidJSON(t *testing.T) {
	var v map[string]any
	if err := json.Unmarshal(ai.NextPlanRequest(ai.PlanContext{}, nil, 7).Schema, &v); err != nil {
		t.Fatal(err)
	}
}
