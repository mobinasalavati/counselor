// Package students implements student profile and subject management (spec §9 step 1, §10).
package students

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"konkoor/internal/auth"
	"konkoor/internal/store"
)

// AccessPathPrefix is the path under which a student opens their private link (spec §3-3).
const AccessPathPrefix = "/s/"

// CredentialIssuer creates a student's access token, PIN and PIN hash. *auth.Service implements it;
// hashing stays inside package auth.
type CredentialIssuer interface {
	NewStudentCredentials() (auth.StudentCredentials, error)
}

type Service struct {
	pool  *pgxpool.Pool
	q     *store.Queries
	creds CredentialIssuer
}

func New(pool *pgxpool.Pool, creds CredentialIssuer) *Service {
	return &Service{pool: pool, q: store.New(pool), creds: creds}
}
