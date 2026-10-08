package auth

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestIsEmailTaken_OnlyForTheEmailConstraint(t *testing.T) {
	email := &pgconn.PgError{Code: "23505", ConstraintName: "counselors_email_key"}
	other := &pgconn.PgError{Code: "23505", ConstraintName: "counselors_pkey"}
	if !isEmailTaken(email) {
		t.Error("email constraint must map to taken")
	}
	if isEmailTaken(other) {
		t.Error("a different unique constraint must not map to ErrEmailTaken")
	}
	if isEmailTaken(errors.New("boom")) || isEmailTaken(nil) {
		t.Error("non-pg errors are not 'taken'")
	}
}
