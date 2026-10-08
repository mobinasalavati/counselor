// Package numeric converts between Go floats and PostgreSQL numeric(10,2) values (pgtype.Numeric).
// The sqlc output keeps pgtype.Numeric; this package is the single place that builds and reads it.
package numeric

import (
	"errors"
	"math"
	"strconv"

	"github.com/jackc/pgx/v5/pgtype"
)

// ErrInvalid means the value is not a finite, non-negative number with at most two decimals that fits numeric(10,2).
var ErrInvalid = errors.New("numeric: not a finite non-negative number with at most 2 decimals in range")

const maxCents = 9_999_999_999 // numeric(10,2): 99,999,999.99

// FromFloat validates v and returns it as a numeric. NaN, which PostgreSQL's numeric would accept, is rejected here.
func FromFloat(v float64) (pgtype.Numeric, error) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return pgtype.Numeric{}, ErrInvalid
	}
	cents := math.Round(v * 100)
	if cents < 0 || cents > maxCents || math.Abs(v*100-cents) > 1e-9*math.Max(1, math.Abs(cents)) {
		return pgtype.Numeric{}, ErrInvalid
	}
	var n pgtype.Numeric
	if err := n.Scan(strconv.FormatFloat(cents/100, 'f', 2, 64)); err != nil {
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
