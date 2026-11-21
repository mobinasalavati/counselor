// Package numeric converts between Go floats and PostgreSQL numeric(10,2) values (pgtype.Numeric).
// The sqlc output keeps pgtype.Numeric; this package is the single place that builds and reads it.
package numeric

import (
	"errors"
	"fmt"
	"math"

	"github.com/jackc/pgx/v5/pgtype"
)

// ErrInvalid means the value is not a finite, non-negative number with at most two decimals that fits numeric(10,2).
var ErrInvalid = errors.New("numeric: not a finite non-negative number with at most 2 decimals in range")

const (
	maxCents = 9_999_999_999 // numeric(10,2): 99,999,999.99

	// centsTolerance is the absolute slack, in cents, allowed between v*100 and the nearest whole cent.
	// It only has to absorb binary floating-point noise (at most a few 1e-6 cents at 1e8), so it is far
	// smaller than any real third decimal: 10000000.004 is 0.4 cents off and is rejected.
	centsTolerance = 1e-5
)

// FromFloat validates v and returns it as a numeric. NaN, which PostgreSQL's numeric would accept, is rejected here.
func FromFloat(v float64) (pgtype.Numeric, error) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return pgtype.Numeric{}, ErrInvalid
	}
	scaled := v * 100
	rounded := math.Round(scaled)
	if rounded < 0 || rounded > maxCents || math.Abs(scaled-rounded) > centsTolerance {
		return pgtype.Numeric{}, ErrInvalid
	}
	cents := int64(rounded) // never negative (-0 converts to 0), so the text below is never "-0.00"
	var n pgtype.Numeric
	if err := n.Scan(fmt.Sprintf("%d.%02d", cents/100, cents%100)); err != nil {
		return pgtype.Numeric{}, err
	}
	return n, nil
}

// FromRounded builds a numeric from a computed value (an analytics result), rounding it half away from zero to
// two decimals. Unlike FromFloat it accepts negatives (a test score can be below zero) and does not demand
// that v already has two decimals. NaN, infinities and magnitudes beyond numeric(10,2) are rejected.
func FromRounded(v float64) (pgtype.Numeric, error) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return pgtype.Numeric{}, ErrInvalid
	}
	rounded := math.Round(v * 100)
	if math.Abs(rounded) > maxCents {
		return pgtype.Numeric{}, ErrInvalid
	}
	cents := int64(rounded)
	sign := ""
	if cents < 0 {
		sign, cents = "-", -cents
	}
	var n pgtype.Numeric
	if err := n.Scan(fmt.Sprintf("%s%d.%02d", sign, cents/100, cents%100)); err != nil {
		return pgtype.Numeric{}, err
	}
	return n, nil
}

// ToFloat reads a numeric back; NULL or NaN read as 0 (never produced by this codebase).
func ToFloat(n pgtype.Numeric) float64 {
	f, err := n.Float64Value()
	if err != nil || !f.Valid || math.IsNaN(f.Float64) {
		return 0
	}
	return f.Float64
}
