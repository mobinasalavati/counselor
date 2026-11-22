package ai

import "math"

// Absolute target bounds per unit (spec §8-4).
var (
	UnitMinTarget = map[string]float64{"question": 10, "page": 5, "chapter": 1, "session": 1, "item": 1}
	UnitMaxTarget = map[string]float64{"question": 500, "page": 300, "chapter": 20, "session": 30, "item": 20}
)

// ClampTarget bounds a model-suggested target (spec §8-4): it rounds suggested, keeps it between
// the unit floor and max(prev x 1.5, floor), then caps it at the unit maximum. prev is the
// previous cumulative target (a negative or non-finite prev counts as 0). It returns false for
// an unknown unit or a non-finite suggestion.
func ClampTarget(unit string, prev, suggested float64) (float64, bool) {
	lower, ok := UnitMinTarget[unit]
	if !ok || math.IsNaN(suggested) || math.IsInf(suggested, 0) {
		return 0, false
	}
	if math.IsNaN(prev) || math.IsInf(prev, 0) || prev < 0 {
		prev = 0
	}
	upper := math.Max(prev*1.5, lower)
	v := min(max(math.Round(suggested), lower), upper)
	return min(v, UnitMaxTarget[unit]), true
}
