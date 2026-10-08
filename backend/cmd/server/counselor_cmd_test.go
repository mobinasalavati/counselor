package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"konkoor/internal/auth"
	"konkoor/internal/testdb"
)

func TestRunCreateCounselor(t *testing.T) {
	ctx := context.Background()
	pool := testdb.New(t)
	svc, err := auth.New(pool, auth.Options{BcryptCost: bcrypt.MinCost})
	if err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	err = runCreateCounselor(ctx, svc, []string{"Boss@Example.test", "Mina"}, strings.NewReader("correct horse battery\r\n"), &out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "boss@example.test") || strings.Contains(out.String(), "correct horse") {
		t.Errorf("output = %q (must show the email, never the password)", out.String())
	}
	if _, _, err := svc.LoginCounselor(ctx, "boss@example.test", "correct horse battery"); err != nil {
		t.Errorf("the created account must be able to log in: %v", err)
	}

	for name, tc := range map[string]struct {
		args  []string
		stdin string
	}{
		"missing name":   {[]string{"x@example.test"}, "correct horse battery\n"},
		"empty password": {[]string{"x@example.test", "X"}, "\n"},
		"short password": {[]string{"x@example.test", "X"}, "short\n"},
		"no stdin":       {[]string{"x@example.test", "X"}, ""},
	} {
		if err := runCreateCounselor(ctx, svc, tc.args, strings.NewReader(tc.stdin), &out); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}
