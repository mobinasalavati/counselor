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

// The two-decimal check uses an absolute tolerance of 1e-5 cents, so a large value cannot hide a third decimal.
func TestFromFloat_AbsoluteToleranceRejectsHiddenDecimalsOnLargeValues(t *testing.T) {
	for _, v := range []float64{10000000.004, 99999999.995, 100000.0000049, 12345678.901} {
		if _, err := numeric.FromFloat(v); err == nil {
			t.Errorf("%v should be rejected", v)
		}
	}
}

func TestFromFloat_AcceptsBinaryNoiseAndRoundTrips(t *testing.T) {
	for _, v := range []float64{0.30000000000000004, 12.34, 99999999.99, 56789012.34} {
		n, err := numeric.FromFloat(v)
		if err != nil {
			t.Errorf("%v: %v", v, err)
			continue
		}
		if got := numeric.ToFloat(n); got != math.Round(v*100)/100 {
			t.Errorf("%v round-tripped to %v", v, got)
		}
	}
	if _, err := numeric.FromFloat(-12.34); err == nil {
		t.Error("-12.34 must be rejected: the package only stores non-negative values")
	}
}

func TestFromFloat_NegativeZeroIsPlainZero(t *testing.T) {
	n, err := numeric.FromFloat(math.Copysign(0, -1))
	if err != nil {
		t.Fatal(err)
	}
	v, err := n.Value()
	if err != nil || v != "0.00" {
		t.Fatalf("-0 = %v (%v), want 0.00", v, err)
	}
}

func TestFromRounded(t *testing.T) {
	cases := []struct{ in, want float64 }{
		{86.666, 86.67}, {-33.333, -33.33}, {0, 0}, {100, 100}, {0.005, 0.01}, {50, 50},
	}
	for _, c := range cases {
		n, err := numeric.FromRounded(c.in)
		if err != nil || !n.Valid {
			t.Errorf("%v: %v", c.in, err)
			continue
		}
		if got := numeric.ToFloat(n); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("FromRounded(%v) read back %v, want %v", c.in, got, c.want)
		}
	}
	for _, v := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if _, err := numeric.FromRounded(v); err == nil {
			t.Errorf("%v should be rejected", v)
		}
	}
}
