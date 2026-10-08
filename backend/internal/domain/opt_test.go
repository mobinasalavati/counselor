package domain_test

import (
	"encoding/json"
	"testing"

	"konkoor/internal/domain"
)

type patchBody struct {
	A domain.Opt[int]    `json:"a"`
	B domain.Opt[string] `json:"b"`
}

func TestOpt_DistinguishesAbsentNullAndValue(t *testing.T) {
	var p patchBody
	if err := json.Unmarshal([]byte(`{}`), &p); err != nil || p.A.Set || p.B.Set {
		t.Fatalf("absent keys must stay unset: %+v %v", p, err)
	}
	p = patchBody{}
	if err := json.Unmarshal([]byte(`{"a":null,"b":"x"}`), &p); err != nil {
		t.Fatal(err)
	}
	if !p.A.Set || !p.A.Null || p.A.Value != 0 {
		t.Errorf("A = %+v, want set+null", p.A)
	}
	if !p.B.Set || p.B.Null || p.B.Value != "x" {
		t.Errorf("B = %+v, want set value x", p.B)
	}
}

func TestOpt_WrongTypeIsAnError(t *testing.T) {
	var p patchBody
	if err := json.Unmarshal([]byte(`{"a":"not a number"}`), &p); err == nil {
		t.Fatal("expected a type error")
	}
}
