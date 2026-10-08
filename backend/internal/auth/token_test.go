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
