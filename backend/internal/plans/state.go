package plans

const (
	StatusDraft     = "draft"
	StatusActive    = "active"
	StatusCompleted = "completed"
	StatusCancelled = "cancelled"
)

// transitions is the spec §9 state diagram. Deleting a draft is not a transition (the row disappears).
var transitions = map[string]map[string]bool{
	StatusDraft:  {StatusActive: true, StatusCancelled: true},
	StatusActive: {StatusCompleted: true, StatusCancelled: true},
}

// CanTransition reports whether a plan may move from one status to another. completed and cancelled are terminal.
func CanTransition(from, to string) bool { return transitions[from][to] }
