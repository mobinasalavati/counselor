package domain_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"konkoor/internal/domain"
)

func TestFieldErrors_ErrIsNilWhenEmptyAndFirstCodeWins(t *testing.T) {
	fe := domain.FieldErrors{}
	if fe.Err() != nil {
		t.Fatal("empty FieldErrors must yield a nil error")
	}
	fe.Add("name", "required")
	fe.Add("name", "too_long")
	var ve *domain.ValidationError
	if !errors.As(fe.Err(), &ve) || ve.Fields["name"] != "required" {
		t.Fatalf("err = %v", fe.Err())
	}
}

func TestConflict_IsMatchesByCodeEvenWhenDetailsAreAttached(t *testing.T) {
	base := domain.Conflict("subject_name_taken", "msg")
	withDetails := base.With(map[string]any{"index": 2})
	if !errors.Is(withDetails, base) {
		t.Fatal("a conflict with details must still match its sentinel")
	}
	if errors.Is(withDetails, domain.Conflict("other", "msg")) {
		t.Fatal("different codes must not match")
	}
	if withDetails.Details["index"] != 2 || base.Details != nil {
		t.Fatalf("With must copy: base=%v with=%v", base.Details, withDetails.Details)
	}
}

func TestPgError_ExtractsCodeAndConstraintThroughWrapping(t *testing.T) {
	err := fmt.Errorf("insert: %w", &pgconn.PgError{Code: "23505", ConstraintName: "uq_one_active_plan"})
	code, constraint, ok := domain.PgError(err)
	if !ok || code != domain.PgUniqueViolation || constraint != "uq_one_active_plan" {
		t.Fatalf("got %q %q %v", code, constraint, ok)
	}
	if _, _, ok := domain.PgError(errors.New("plain")); ok {
		t.Fatal("a non-PostgreSQL error must report ok=false")
	}
}

func TestNewFieldErrors_IsUsable(t *testing.T) {
	fe := domain.NewFieldErrors()
	fe.Add("name", "required")
	if fe.Err() == nil {
		t.Fatal("expected an error after Add")
	}
}
