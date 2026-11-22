package ai_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"konkoor/internal/ai"
)

func intp(v int) *int { return &v }

func f64p(v float64) *float64 { return &v }

func samplePlanContext() ai.PlanContext {
	return ai.PlanContext{
		Track: "تجربی", Grade: "دوازدهم", TargetRank: intp(500), DaysToExam: intp(120),
		OverallCompletionPct: 72.5, AdherencePct: 80, ReportedDays: 6, PlanDays: 7,
		Subjects: []ai.SubjectContext{
			{SubjectID: 11, Name: "زیست", BaselineLevel: "medium", CompletionPct: 70, ScorePct: f64p(55), AttemptedTotal: 120,
				Trend: "up", Priority: "high", PrevTargets: []ai.UnitTarget{{Unit: "question", Total: 100}}},
			{SubjectID: 12, Name: "ریاضی", BaselineLevel: "weak", CompletionPct: 40, AttemptedTotal: 0,
				Trend: "flat", Priority: "medium"},
		},
		Notes: []ai.DatedNote{{Date: "1405-01-02", Text: "امروز خسته بودم"}},
	}
}

// jsonPart decodes the leading JSON value of a prompt user message.
func jsonPart(t *testing.T, user string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.NewDecoder(strings.NewReader(user)).Decode(&m); err != nil {
		t.Fatalf("user message does not start with JSON: %v\n%s", err, user)
	}
	return m
}

func assertStrictSchema(t *testing.T, raw json.RawMessage) {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("schema is not JSON: %v", err)
	}
	var walk func(n any, path string)
	walk = func(n any, path string) {
		switch x := n.(type) {
		case map[string]any:
			if x["type"] == "object" {
				if x["additionalProperties"] != false {
					t.Errorf("%s: additionalProperties must be false", path)
				}
				props, _ := x["properties"].(map[string]any)
				req, _ := x["required"].([]any)
				if len(req) != len(props) {
					t.Errorf("%s: every property must be required (%d props, %d required)", path, len(props), len(req))
				}
			}
			for k, c := range x {
				walk(c, path+"."+k)
			}
		case []any:
			for _, c := range x {
				walk(c, path)
			}
		}
	}
	walk(v, "$")
}

func TestNotesRequest(t *testing.T) {
	req := ai.NotesRequest(samplePlanContext())
	if req.MaxTokens != 400 || req.Purpose != ai.PurposeAnalysisNotes {
		t.Fatalf("MaxTokens=%d Purpose=%s", req.MaxTokens, req.Purpose)
	}
	if req.SchemaName == "" {
		t.Error("empty schema name")
	}
	assertStrictSchema(t, req.Schema)

	if !strings.Contains(req.User, `"track"`) || !strings.Contains(req.User, "<student_notes>") ||
		!strings.Contains(req.User, "امروز خسته بودم") {
		t.Errorf("user message incomplete:\n%s", req.User)
	}
	m := jsonPart(t, req.User)
	if _, ok := m["name"]; ok {
		t.Error("top-level name key present")
	}
	if _, ok := m["notes"]; ok {
		t.Error("notes must only appear inside the delimited block")
	}
	for _, w := range []string{"پزشکی", "روان‌شناختی", "رتبه", "دانش‌آموز"} {
		if !strings.Contains(req.System, w) {
			t.Errorf("system prompt lacks %q", w)
		}
	}
}

func TestNotesRequestWithoutNotesHasNoBlock(t *testing.T) {
	pc := samplePlanContext()
	pc.Notes = nil
	req := ai.NotesRequest(pc)
	if strings.Contains(req.User, "student_notes") {
		t.Errorf("empty notes must produce no block:\n%s", req.User)
	}
}

func TestPromptContextsCarryNoIdentity(t *testing.T) {
	forbidden := []string{"name", "full_name", "student_name", "access_token", "pin", "counselor", "student_id", "email"}
	for _, v := range []any{samplePlanContext(), ai.TaskContext{}, ai.MessageContext{Tasks: []ai.MessageTask{{}}}} {
		raw, _ := json.Marshal(v)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		for _, k := range forbidden {
			if _, ok := m[k]; ok {
				t.Errorf("%T carries %q", v, k)
			}
		}
	}
}

func TestParseNotes(t *testing.T) {
	content := `{"summary":" خلاصه ‮کوتاه","subjects":[
		{"subject_id":11,"note":"زیست خوب است"},
		{"subject_id":11,"note":"تکراری"},
		{"subject_id":99,"note":"ناشناخته"},
		{"subject_id":12,"note":"   "},
		{"subject_id":13,"note":"ادبیات"}]}`
	got, err := ai.ParseNotes(content, []int64{11, 12, 13})
	if err != nil {
		t.Fatal(err)
	}
	if got.Summary != "خلاصه کوتاه" {
		t.Errorf("summary = %q", got.Summary)
	}
	if len(got.BySubject) != 2 || got.BySubject[11] != "زیست خوب است" || got.BySubject[13] != "ادبیات" {
		t.Errorf("BySubject = %v", got.BySubject)
	}
}

func TestParseNotesInvalid(t *testing.T) {
	cases := map[string]string{
		"extra key":        `{"summary":"x","subjects":[],"extra":1}`,
		"extra nested key": `{"summary":"x","subjects":[{"subject_id":1,"note":"a","why":"b"}]}`,
		"empty summary":    `{"summary":"  ","subjects":[]}`,
		"missing summary":  `{"subjects":[]}`,
		"not json":         `خلاصه: همه چیز خوب است`,
		"trailing data":    `{"summary":"x","subjects":[]} {"summary":"y","subjects":[]}`,
		"wrong type":       `{"summary":"x","subjects":[{"subject_id":"1","note":"a"}]}`,
		"empty":            ``,
	}
	for name, c := range cases {
		if _, err := ai.ParseNotes(c, []int64{1}); !errors.Is(err, ai.ErrInvalidOutput) {
			t.Errorf("%s: err = %v, want ErrInvalidOutput", name, err)
		}
	}
}

func TestParseNotesCutsLongSummary(t *testing.T) {
	content := `{"summary":"` + strings.Repeat("ک", 700) + `","subjects":[]}`
	got, err := ai.ParseNotes(content, nil)
	if err != nil {
		t.Fatal(err)
	}
	if n := utf8.RuneCountInString(got.Summary); n != 600 {
		t.Errorf("summary runes = %d, want 600", n)
	}
	if got.BySubject == nil {
		t.Error("BySubject must be non-nil")
	}
}

func TestParseNotesErrorDoesNotQuoteReply(t *testing.T) {
	_, err := ai.ParseNotes(`{"summary":"SECRET-REPLY","bad":1}`, nil)
	if err == nil || strings.Contains(err.Error(), "SECRET-REPLY") {
		t.Errorf("error must not echo the reply: %v", err)
	}
}
