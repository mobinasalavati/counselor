package httpapi

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"konkoor/internal/analytics"
	"konkoor/internal/plans"
	"konkoor/internal/reporting"
	"konkoor/internal/students"
	"konkoor/internal/studystats"
)

// jsonTags returns the sorted JSON names of the struct's fields. A field without a json name (or
// with "-") fails the test: its wire name would silently depend on the Go field name. An embedded struct
// without a json tag is flattened the way encoding/json does, so its fields count as the outer type's.
func jsonTags(t *testing.T, v any) []string {
	t.Helper()
	tags := collectJSONTags(t, reflect.TypeOf(v))
	sort.Strings(tags)
	return tags
}

func collectJSONTags(t *testing.T, typ reflect.Type) []string {
	t.Helper()
	var tags []string
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if f.Anonymous && name == "" && f.Type.Kind() == reflect.Struct {
			tags = append(tags, collectJSONTags(t, f.Type)...)
			continue
		}
		if name == "" || name == "-" {
			t.Fatalf("%s.%s has no json name", typ, f.Name)
		}
		tags = append(tags, name)
	}
	return tags
}

// The PATCH handlers decode into wire structs that mirror the service inputs (so an explicit null on a
// required field can be rejected) and copy them field by field. A field added to the service input but
// not to the wire struct would be unreachable over HTTP; the JSON name sets must stay equal.
func TestPatchWireStructsMirrorTheServiceInputs(t *testing.T) {
	for _, tc := range []struct {
		name      string
		wire, svc any
	}{
		{"student", patchStudentRequest{}, students.UpdateInput{}},
		{"subject", patchSubjectRequest{}, students.SubjectUpdate{}},
		{"plan", patchPlanRequest{}, plans.UpdateInput{}},
	} {
		wire, svc := jsonTags(t, tc.wire), jsonTags(t, tc.svc)
		if !reflect.DeepEqual(wire, svc) {
			t.Errorf("%s: wire json fields %v differ from service input fields %v; update the wire struct and its mapping", tc.name, wire, svc)
		}
	}
}

// PUT /s/me/reports/:date decodes straight into the service inputs (there is no null-sensitive field
// to guard), so these tags are the API. A rename in the service must fail here, not change the wire.
func TestReportingWireStructsAreDecodedDirectly(t *testing.T) {
	for _, tc := range []struct {
		name string
		v    any
		want []string
	}{
		{"UpsertInput", reporting.UpsertInput{}, []string{"entries", "note", "report_revision"}},
		{"EntryInput", reporting.EntryInput{}, []string{"amount", "blank", "correct", "minutes", "task_id", "wrong"}},
	} {
		if got := jsonTags(t, tc.v); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s json fields = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// Phases 7 and 9 read these types by their JSON names (the dashboard and analysis screens, the LLM
// input). A renamed or added field must fail here, not silently change the wire. Names are sorted.
func TestAnalyticsWireNames(t *testing.T) {
	for _, tc := range []struct {
		name string
		v    any
		want []string
	}{
		{"PlanAnalysis", analytics.PlanAnalysis{}, []string{
			"adherence_pct", "ai_status", "ai_summary", "generated_at", "overall_completion_pct", "plan_days", "plan_id",
			"planned_end_date", "regenerated_count", "reported_days", "status_color", "stored", "subjects",
		}},
		{"SubjectAnalysis", analytics.SubjectAnalysis{}, []string{
			"ai_notes", "attempted_total", "baseline_level", "completion_pct", "priority", "score_pct", "subject_id", "subject_name", "trend",
		}},
		{"DashboardCard", analytics.DashboardCard{}, []string{
			"active_plan", "days_to_exam", "exam_date", "grade", "name", "overdue_reports", "student_id", "target_rank", "track", "unsettled_reports",
		}},
		{"ActivePlanStatus", analytics.ActivePlanStatus{}, []string{
			"adherence_pct", "days_to_end", "elapsed_days", "end_date", "expected_pct", "last_report_date", "overall_completion_pct", "plan_days", "plan_id",
			"ready_to_close", "reported_days", "start_date", "status_color",
		}},
		{"HistoryPoint", analytics.HistoryPoint{}, []string{
			"attempted_total", "completion_pct", "end_date", "plan_id", "score_pct", "start_date",
		}},
		{"TaskProgress", plans.TaskProgress{}, []string{
			"attempted", "done_so_far", "id", "plan_id", "progress_pct", "score_pct", "source", "subject_id", "subject_name",
			"target_value", "task_type", "title", "unit", "weight",
		}},
		{"NextPlan", plans.NextPlan{}, []string{
			"already_existed", "ai_status", "tasks", "activated_at", "completed_at", "created_at", "end_date", "id", "planned_end_date",
			"previous_plan_id", "start_date", "status", "student_id",
		}},
		{"Completion", plans.Completion{}, []string{"analysis", "plan"}},
		{"Dashboard", analytics.Dashboard{}, []string{"students", "today"}},
		{"SubjectHistory", analytics.SubjectHistory{}, []string{"points", "subject_id", "subject_name"}},
		{"Report (GET /plans/:id/reports element)", reporting.Report{}, []string{
			"activity_kind", "created_at", "entries", "feedback", "note", "plan_id", "report_date", "revision", "updated_at",
		}},
		{"StudentPlanItem", reporting.StudentPlanItem{}, []string{
			"activated_at", "completed_at", "current", "end_date", "id", "planned_end_date", "start_date", "status",
		}},
		{"StudentPlanDetail", reporting.StudentPlanDetail{}, []string{"plan", "reports", "tasks"}},
		{"Entry", reporting.Entry{}, []string{"amount", "blank", "correct", "minutes", "task_id", "wrong"}},
		{"Plan", plans.Plan{}, []string{
			"activated_at", "completed_at", "created_at", "end_date", "id", "planned_end_date", "previous_plan_id", "start_date", "status", "student_id",
		}},
	} {
		want := append([]string(nil), tc.want...)
		sort.Strings(want)
		if got := jsonTags(t, tc.v); !reflect.DeepEqual(got, want) {
			t.Errorf("%s json fields = %v, want %v", tc.name, got, want)
		}
	}
}

// The student and counselor stats screens read these by their JSON names (plan Task 5 Interfaces). Names
// are sorted.
func TestStatsWireNames(t *testing.T) {
	for _, tc := range []struct {
		name string
		v    any
		want []string
	}{
		{"Stats", studystats.Stats{}, []string{
			"amounts", "avg_minutes", "days", "entries", "from", "plan_days", "questions", "recorded_days", "scale",
			"score_pct", "subjects", "timed_days", "to", "today", "total_minutes",
		}},
		{"Day", studystats.Day{}, []string{"date", "minutes", "questions", "score_pct", "status"}},
		{"SubjectTime", studystats.SubjectTime{}, []string{
			"amounts", "minutes", "questions", "score_pct", "share_pct", "subject_id", "subject_name",
		}},
		{"UnitAmount", studystats.UnitAmount{}, []string{"amount", "unit"}},
		{"DayEntry", studystats.DayEntry{}, []string{
			"amount", "blank", "correct", "minutes", "subject_id", "subject_name", "task_id", "task_type", "title", "unit", "wrong",
		}},
	} {
		if got := jsonTags(t, tc.v); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s json fields = %v, want %v", tc.name, got, tc.want)
		}
	}
}
