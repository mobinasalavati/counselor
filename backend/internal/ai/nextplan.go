package ai

import (
	"bytes"
	"encoding/json"
)

const nextPlanMaxTokens = 2000

// nextPlanInput is the next-plan user message: the plan context, the tasks to size and the length
// of the new plan. The context's own plan_days is the analysed plan's length, hence the
// distinct next_plan_days key.
type nextPlanInput struct {
	PlanContext
	NextPlanDays int           `json:"next_plan_days"`
	Tasks        []TaskContext `json:"tasks"`
}

// NextPlanRequest builds the next-plan request. Tasks are listed by id, subject, type, unit and
// previous target only: never by title.
func NextPlanRequest(pc PlanContext, tasks []TaskContext, planDays int) Request {
	return Request{
		Purpose:    PurposeNextPlan,
		System:     nextPlanSystem,
		User:       userMessage(nextPlanInput{PlanContext: pc.finite(), NextPlanDays: planDays, Tasks: finiteTasks(tasks)}, pc.Notes),
		MaxTokens:  nextPlanMaxTokens,
		SchemaName: nextPlanSchemaName,
		Schema:     []byte(nextPlanSchema),
	}
}

type targetsReply struct {
	Targets []struct {
		TaskID int64           `json:"task_id"`
		Target json.RawMessage `json:"target"`
	} `json:"targets"`
}

// ParseTargets validates a next-plan reply and returns the clamped target per task id. Strict
// JSON (no unknown fields, one value) is required; after that a task is dropped, without failing
// the others, when its id is unknown, it repeats an earlier entry, its target is not a number, or
// its unit has no bounds. prev is the previous cumulative target per subject and unit. No valid
// task gives an empty map and no error.
func ParseTargets(content string, tasks []TaskContext, prev map[SubjectUnit]float64) (map[int64]float64, error) {
	var r targetsReply
	if err := decodeStrict(content, &r); err != nil {
		return nil, err
	}
	known := make(map[int64]TaskContext, len(tasks))
	for _, t := range tasks {
		known[t.TaskID] = t
	}
	out := map[int64]float64{}
	for _, e := range r.Targets {
		task, ok := known[e.TaskID]
		if !ok {
			continue
		}
		if _, dup := out[e.TaskID]; dup {
			continue
		}
		var suggested float64
		// A JSON null would decode to 0 without error; it is not a number.
		if bytes.Equal(bytes.TrimSpace(e.Target), []byte("null")) || json.Unmarshal(e.Target, &suggested) != nil {
			continue
		}
		if v, ok := ClampTarget(task.Unit, prev[SubjectUnit{SubjectID: task.SubjectID, Unit: task.Unit}], suggested); ok {
			out[e.TaskID] = v
		}
	}
	return out, nil
}
