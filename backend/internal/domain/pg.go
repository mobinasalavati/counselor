package domain

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

// SQLSTATE codes the services translate into conflicts.
const (
	PgUniqueViolation     = "23505"
	PgForeignKeyViolation = "23503"
	PgExclusionViolation  = "23P01"
)

// PgError extracts the SQLSTATE and constraint name from err (wrapped errors included).
func PgError(err error) (code, constraint string, ok bool) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code, pgErr.ConstraintName, true
	}
	return "", "", false
}
