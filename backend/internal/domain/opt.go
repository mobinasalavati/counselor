package domain

import "encoding/json"

// Opt is a tri-state PATCH field: absent (Set=false), JSON null (Set && Null) or a value.
// encoding/json only calls UnmarshalJSON for keys that are present, which is what makes
// "absent" distinguishable from "null".
//
// Opt is request-only: it has no MarshalJSON, so do not use it in response bodies.
type Opt[T any] struct {
	Set   bool
	Null  bool
	Value T
}

// UnmarshalJSON is idempotent: decoding into a reused value never keeps state from an earlier decode.
func (o *Opt[T]) UnmarshalJSON(b []byte) error {
	o.Set = true
	o.Null = false
	if string(b) == "null" {
		o.Null = true
		var zero T
		o.Value = zero
		return nil
	}
	return json.Unmarshal(b, &o.Value)
}
