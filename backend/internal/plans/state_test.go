package plans_test

import (
	"testing"

	"konkoor/internal/plans"
)

func TestCanTransition_FollowsTheSpecDiagram(t *testing.T) {
	allowed := map[[2]string]bool{
		{plans.StatusDraft, plans.StatusActive}:     true, // approve
		{plans.StatusDraft, plans.StatusCancelled}:  true, // cancel
		{plans.StatusActive, plans.StatusCompleted}: true, // complete (endpoint arrives in Phase 6)
		{plans.StatusActive, plans.StatusCancelled}: true, // cancel
	}
	all := []string{plans.StatusDraft, plans.StatusActive, plans.StatusCompleted, plans.StatusCancelled}
	for _, from := range all {
		for _, to := range all {
			if got := plans.CanTransition(from, to); got != allowed[[2]string{from, to}] {
				t.Errorf("CanTransition(%s, %s) = %v", from, to, got)
			}
		}
	}
	if plans.CanTransition("bogus", plans.StatusActive) {
		t.Error("an unknown status has no transitions")
	}
}
