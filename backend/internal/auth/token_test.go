package auth_test

import (
	"bytes"
	"testing"

	"konkoor/internal/auth"
)

func TestNewToken_IsRandomBase64URLAndHashMatches(t *testing.T) {
	a, ha, err := auth.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	b, _, _ := auth.NewToken()
	if len(a) != 43 || len(ha) != 32 || a == b {
		t.Fatalf("token len=%d hashlen=%d equal=%v", len(a), len(ha), a == b)
	}
	if !bytes.Equal(ha, auth.HashToken(a)) {
		t.Fatal("returned hash must equal HashToken(token)")
	}
}

func TestPlausibleToken(t *testing.T) {
	good, _, _ := auth.NewToken()
	if !auth.PlausibleToken(good) {
		t.Fatalf("a freshly issued token must be plausible: %q", good)
	}
	nonCanonicalTail := good[:42] + "B" // trailing bits set: not something NewToken can produce
	if good[42] == 'B' {
		nonCanonicalTail = good[:42] + "C"
	}
	for name, v := range map[string]string{
		"empty":              "",
		"short":              good[:42],
		"long":               good + "A",
		"padded":             good[:42] + "=",
		"standard alphabet":  good[:41] + "+/",
		"space":              good[:42] + " ",
		"nul":                good[:42] + "\x00",
		"non-ascii":          good[:41] + "é",
		"non-canonical tail": nonCanonicalTail,
	} {
		if auth.PlausibleToken(v) {
			t.Errorf("%s: %q must not be plausible", name, v)
		}
	}
}
