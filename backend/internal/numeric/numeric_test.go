package numeric_test

import (
	"math"
	"testing"

	"konkoor/internal/numeric"
)

func TestFromFloat_AcceptsTwoDecimalsInRange(t *testing.T) {
	for _, v := range []float64{0, 0.07, 1, 12.5, 33.33, 0.1 + 0.2, 99999999.99} {
		n, err := numeric.FromFloat(v)
		if err != nil || !n.Valid {
			t.Errorf("%v: %v", v, err)
			continue
		}
		if got := numeric.ToFloat(n); math.Abs(got-math.Round(v*100)/100) > 1e-9 {
			t.Errorf("%v round-tripped to %v", v, got)
		}
	}
}

func TestFromFloat_RejectsEverythingElse(t *testing.T) {
	for _, v := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), -1, -0.01, 0.001, 1.005, 1e8, 100000000, 1e12} {
		if _, err := numeric.FromFloat(v); err == nil {
			t.Errorf("%v should be rejected", v)
		}
	}
}
