package auth_test

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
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

func TestStudentCredentials_RedactedInFormattingAndLogs(t *testing.T) {
	svc, _ := newService(t)
	c, err := svc.NewStudentCredentials()
	if err != nil {
		t.Fatal(err)
	}
	if cost, err := bcrypt.Cost([]byte(c.PinHash)); err != nil || cost != bcrypt.MinCost {
		t.Errorf("PinHash cost = %d (%v), want the service's configured cost %d", cost, err, bcrypt.MinCost)
	}
	for _, out := range []string{
		fmt.Sprintf("%v", c), fmt.Sprintf("%+v", c), fmt.Sprintf("%#v", c), fmt.Sprintf("%s", c),
		fmt.Sprintf("%v", &c), fmt.Sprintf("%+v", &c),
	} {
		if strings.Contains(out, c.Pin) || strings.Contains(out, c.AccessToken) {
			t.Errorf("formatted credentials leak a secret: %s", out)
		}
	}
	var buf bytes.Buffer
	slog.New(slog.NewTextHandler(&buf, nil)).Info("created", "cred", c)
	slog.New(slog.NewJSONHandler(&buf, nil)).Info("created", "cred", c)
	if out := buf.String(); strings.Contains(out, c.Pin) || strings.Contains(out, c.AccessToken) {
		t.Errorf("slog output leaks a secret: %s", out)
	}
}
