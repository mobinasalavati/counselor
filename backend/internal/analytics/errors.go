package analytics

import "konkoor/internal/domain"

// ErrPlanNotCompleted answers 409 for a plan whose analysis is requested before it was closed. Callers
// attach the plan's current status with With(map[string]any{"status": ...}).
var ErrPlanNotCompleted = domain.Conflict("plan_not_completed", "این برنامه هنوز بسته نشده است")
