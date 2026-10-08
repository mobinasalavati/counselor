package store_test

import (
	"strings"
	"testing"
)

// Phase 2 review carry-over: the plan-listing query needs (student_id, start_date), and the
// previous_plan_id foreign key needs an index so deleting a plan does not scan the table.
func TestStudyPlans_ListingIndexesExist(t *testing.T) {
	f := newFx(t)
	var def string
	f.scan(&def, `SELECT indexdef FROM pg_indexes
	              WHERE schemaname = 'public' AND indexname = 'study_plans_student_id_start_date_idx'`)
	if !strings.Contains(def, "(student_id, start_date)") {
		t.Fatalf("indexdef = %q", def)
	}
	f.scan(&def, `SELECT indexdef FROM pg_indexes
	              WHERE schemaname = 'public' AND indexname = 'study_plans_previous_plan_id_idx'`)
	if !strings.Contains(def, "(previous_plan_id)") {
		t.Fatalf("indexdef = %q", def)
	}
}
