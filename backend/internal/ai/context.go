package ai

import "encoding/json"

// PlanContext is the whole prompt input for the analysis notes and the next-plan suggestion
// (spec §8-2). It deliberately has no student name, access token, PIN, counselor or student id
// field: the student's name never reaches the provider. Numbers are computed by the caller in Go;
// the model only reads them. They must be finite (JSON cannot carry NaN or Inf).
type PlanContext struct {
	Track                string           `json:"track"`
	Grade                string           `json:"grade"`
	TargetRank           *int             `json:"target_rank"`
	DaysToExam           *int             `json:"days_to_exam"`
	OverallCompletionPct float64          `json:"overall_completion_pct"`
	AdherencePct         float64          `json:"adherence_pct"`
	ReportedDays         int              `json:"reported_days"`
	PlanDays             int              `json:"plan_days"`
	Subjects             []SubjectContext `json:"subjects"`
	// Notes are the student's free-text notes, oldest first, already passed through RedactName by
	// the caller. They are never part of the JSON: they go inside the delimited NotesBlock.
	Notes []DatedNote `json:"-"`
}

// SubjectContext is one subject of the analysed plan.
type SubjectContext struct {
	SubjectID      int64        `json:"subject_id"`
	Name           string       `json:"name"`
	BaselineLevel  string       `json:"baseline_level"`
	CompletionPct  float64      `json:"completion_pct"`
	ScorePct       *float64     `json:"score_pct"`
	AttemptedTotal int64        `json:"attempted_total"`
	Trend          string       `json:"trend"`
	Priority       string       `json:"priority"`
	PrevTargets    []UnitTarget `json:"prev_targets"`
}

// UnitTarget is a cumulative target in one unit.
type UnitTarget struct {
	Unit  string  `json:"unit"`
	Total float64 `json:"total"`
}

// DatedNote is one student note with the date it was written (display form, e.g. Jalali).
type DatedNote struct {
	Date string
	Text string
}

// TaskContext is one task of the plan being continued. It carries no title: the next-plan prompt
// never sees task titles.
type TaskContext struct {
	TaskID    int64   `json:"task_id"`
	SubjectID int64   `json:"subject_id"`
	TaskType  string  `json:"task_type"`
	Unit      string  `json:"unit"`
	Target    float64 `json:"target"`
	Weight    int32   `json:"weight"`
}

// SubjectUnit keys the previous cumulative target of a subject in one unit.
type SubjectUnit struct {
	SubjectID int64
	Unit      string
}

// MessageContext is the prompt input for the Copy Message intro and closing. Task titles are
// sent (after RedactName) because the message lists them; no student name is sent.
type MessageContext struct {
	StartJalali string        `json:"start_jalali"`
	EndJalali   string        `json:"end_jalali"`
	Days        int           `json:"days"`
	Tasks       []MessageTask `json:"tasks"`
}

// MessageTask is one task line of the message being introduced.
type MessageTask struct {
	SubjectName string  `json:"subject_name"`
	Title       string  `json:"title"`
	TaskType    string  `json:"task_type"`
	Unit        string  `json:"unit"`
	Target      float64 `json:"target"`
}

// userMessage is the JSON of v followed, when there are notes, by the delimited notes block.
// json.Marshal escapes < and >, so a subject name cannot forge the block delimiters either. v is
// built from the structs above, which only fail to marshal on a NaN or Inf number; that falls
// back to an empty object, so no prompt ever carries a partial context.
func userMessage(v any, notes []DatedNote) string {
	raw, err := json.Marshal(v)
	if err != nil {
		raw = []byte("{}")
	}
	if block := NotesBlock(notes); block != "" {
		return string(raw) + "\n\n" + block
	}
	return string(raw)
}
