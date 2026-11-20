package plans

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

// The roadmap's Phase 2 carry-over: approving can raise exactly these errors and all of them are 409s.
func TestMapPgError(t *testing.T) {
	cases := []struct {
		code, constraint string
		want             error
	}{
		{"23505", "uq_one_active_plan", ErrActivePlanExists},
		{"23505", "uq_one_draft_plan", ErrDraftPlanExists},
		{"23P01", "no_plan_overlap", ErrPlanOverlap},
	}
	for _, c := range cases {
		got := mapPgError(&pgconn.PgError{Code: c.code, ConstraintName: c.constraint})
		if !errors.Is(got, c.want) {
			t.Errorf("%s/%s -> %v, want %v", c.code, c.constraint, got, c.want)
		}
	}
	for _, other := range []error{
		&pgconn.PgError{Code: "23505", ConstraintName: "something_else"},
		&pgconn.PgError{Code: "23514", ConstraintName: "chk_plan_dates"},
		// plan_referenced is scoped to Delete (see TestDelete_ReferencedPlanIsAConflictAndCancelStillWorks): an INSERT
		// or UPDATE of previous_plan_id raises the same constraint and must not read as "referenced".
		&pgconn.PgError{Code: "23503", ConstraintName: "study_plans_previous_plan_same_student_fkey"},
		errors.New("plain"),
	} {
		if got := mapPgError(other); got != nil {
			t.Errorf("%v must stay unmapped, got %v", other, got)
		}
	}
}
