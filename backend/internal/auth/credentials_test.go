package auth_test

import (
	"testing"

	"golang.org/x/crypto/bcrypt"

	"konkoor/internal/auth"
)

// Phase 3 review carry-over: students.pin_hash and students.access_token are both NOT NULL and
// hashSecret is unexported, so student creation goes through this helper.
func TestNewStudentCredentials_ShapeAndHash(t *testing.T) {
	svc, _ := newService(t)
	a, err := svc.NewStudentCredentials()
	if err != nil {
		t.Fatal(err)
	}
	b, err := svc.NewStudentCredentials()
	if err != nil {
		t.Fatal(err)
	}
	if !auth.PlausibleToken(a.AccessToken) {
		t.Errorf("access token %q must have the NewAccessToken shape", a.AccessToken)
	}
	if !auth.ValidPin(a.Pin) {
		t.Errorf("pin %q must be 4 digits", a.Pin)
	}
	if bcrypt.CompareHashAndPassword([]byte(a.PinHash), []byte(a.Pin)) != nil {
		t.Error("PinHash must be the bcrypt hash of Pin")
	}
	if a.PinHash == a.Pin {
		t.Error("the PIN must not be stored in clear")
	}
	if a.AccessToken == b.AccessToken {
		t.Error("tokens must be random")
	}
}
