// Package students implements student profile and subject management (spec §9 step 1, §10).
package students

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"time"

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
	loc   *time.Location
	now   func() time.Time
}

type ClockOptions struct {
	Location *time.Location
	Now      func() time.Time
}

func New(pool *pgxpool.Pool, creds CredentialIssuer, options ...ClockOptions) *Service {
	loc := time.FixedZone("Asia/Tehran", 12600)
	now := time.Now
	if len(options) > 0 {
		if options[0].Location != nil {
			loc = options[0].Location
		}
		if options[0].Now != nil {
			now = options[0].Now
		}
	}
	return &Service{pool: pool, q: store.New(pool), creds: creds, loc: loc, now: now}
}
