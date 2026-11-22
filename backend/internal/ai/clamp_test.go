package ai_test

import (
	"math"
	"testing"

	"konkoor/internal/ai"
)

func TestClampTarget(t *testing.T) {
	cases := []struct {
		name            string
		unit            string
		prev, suggested float64
		want            float64
	}{
		{"new subject gets the floor to ceiling window", "question", 0, 37, 10},
		{"capped at 1.5 x previous", "question", 100, 400, 150},
		{"capped at the absolute maximum", "question", 400, 1000, 500},
		{"raised to the floor", "question", 100, 3, 10},
		{"chapter floor", "chapter", 0, 3, 1},
		{"rounds half away from zero", "page", 40, 12.5, 13},
		{"session maximum", "session", 30, 100, 30},
		{"negative becomes the lower bound", "page", 40, -7, 5},
		{"item", "item", 10, 12, 12},
		{"negative previous is treated as zero", "question", -50, 80, 10},
	}
	for _, c := range cases {
		got, ok := ai.ClampTarget(c.unit, c.prev, c.suggested)
		if !ok || got != c.want {
			t.Errorf("%s: ClampTarget(%q,%v,%v) = %v,%v; want %v,true", c.name, c.unit, c.prev, c.suggested, got, ok, c.want)
		}
	}
}

func TestClampTargetRejectsNonFiniteAndUnknownUnit(t *testing.T) {
	for _, s := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if _, ok := ai.ClampTarget("question", 100, s); ok {
			t.Errorf("suggested %v accepted", s)
		}
	}
	if _, ok := ai.ClampTarget("hour", 10, 5); ok {
		t.Error("unknown unit accepted")
	}
	if _, ok := ai.ClampTarget("question", math.NaN(), 50); !ok {
		t.Error("a non-finite previous target must fall back to zero, not reject the task")
	}
}

func TestUnitBoundsMatchSpec(t *testing.T) {
	min := map[string]float64{"question": 10, "page": 5, "chapter": 1, "session": 1, "item": 1}
	max := map[string]float64{"question": 500, "page": 300, "chapter": 20, "session": 30, "item": 20}
	for u, v := range min {
		if ai.UnitMinTarget[u] != v {
			t.Errorf("UnitMinTarget[%s] = %v", u, ai.UnitMinTarget[u])
		}
	}
	for u, v := range max {
		if ai.UnitMaxTarget[u] != v {
			t.Errorf("UnitMaxTarget[%s] = %v", u, ai.UnitMaxTarget[u])
		}
	}
	if len(ai.UnitMinTarget) != 5 || len(ai.UnitMaxTarget) != 5 {
		t.Error("unexpected extra units")
	}
}
