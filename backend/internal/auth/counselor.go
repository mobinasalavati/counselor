package auth

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"konkoor/internal/store"
)

type Counselor struct {
	ID    int64
	Email string
	Name  string
}

// ASCII only: the database CHECK is email = lower(email), and Go's and PostgreSQL's
// lowercasing of non-ASCII letters can disagree.
var emailPattern = regexp.MustCompile(`^[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}$`)

// NormalizeEmail is applied on every write and lookup (Phase 2 review carry-over).
func NormalizeEmail(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// CreateCounselor registers an account (there is no public signup; spec §7-1.3).
func (s *Service) CreateCounselor(ctx context.Context, email, name, password string) (Counselor, error) {
	email = NormalizeEmail(email)
	name = strings.TrimSpace(name)
	switch {
	case len(email) > 254 || !emailPattern.MatchString(email):
		return Counselor{}, fmt.Errorf("%w: email", ErrInvalidInput)
	case name == "":
		return Counselor{}, fmt.Errorf("%w: name", ErrInvalidInput)
	case len(password) < MinPasswordBytes || len(password) > MaxPasswordBytes:
		return Counselor{}, fmt.Errorf("%w: password must be %d-%d bytes", ErrInvalidInput, MinPasswordBytes, MaxPasswordBytes)
	}
	hash, err := hashSecret(password, s.cost)
	if err != nil {
		return Counselor{}, fmt.Errorf("hash password: %w", err)
	}
	row, err := s.q.CreateCounselor(ctx, store.CreateCounselorParams{Email: email, PasswordHash: hash, Name: name})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return Counselor{}, ErrEmailTaken
	}
	if err != nil {
		return Counselor{}, fmt.Errorf("create counselor: %w", err)
	}
	return Counselor{ID: row.ID, Email: row.Email, Name: row.Name}, nil
}

// LoginCounselor verifies the password and opens a session. It returns the raw token for
// the cookie. bcrypt always runs (against a dummy hash for unknown emails).
func (s *Service) LoginCounselor(ctx context.Context, email, password string) (string, Counselor, error) {
	row, err := s.q.GetCounselorForLogin(ctx, NormalizeEmail(email))
	hash, found := s.dummyHash, err == nil
	switch {
	case found:
		hash = row.PasswordHash
	case !errors.Is(err, pgx.ErrNoRows):
		return "", Counselor{}, fmt.Errorf("look up counselor: %w", err)
	}
	if matched := secretMatches(hash, password); !found || !matched {
		return "", Counselor{}, ErrInvalidCredentials
	}
	token, tokenHash, err := NewToken()
	if err != nil {
		return "", Counselor{}, err
	}
	err = s.q.CreateCounselorSession(ctx, store.CreateCounselorSessionParams{
		TokenHash: tokenHash, CounselorID: row.ID, TtlSeconds: int32(SessionTTL.Seconds()),
	})
	if err != nil {
		return "", Counselor{}, fmt.Errorf("create session: %w", err)
	}
	return token, Counselor{ID: row.ID, Email: row.Email, Name: row.Name}, nil
}

// CounselorBySession resolves a cookie token; unknown and expired tokens are ErrNoSession.
func (s *Service) CounselorBySession(ctx context.Context, token string) (Counselor, error) {
	row, err := s.q.GetCounselorBySession(ctx, HashToken(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return Counselor{}, ErrNoSession
	}
	if err != nil {
		return Counselor{}, fmt.Errorf("look up session: %w", err)
	}
	return Counselor{ID: row.ID, Email: row.Email, Name: row.Name}, nil
}

// LogoutCounselor deletes the session (spec §7-1: DELETE = immediate revocation). Idempotent.
func (s *Service) LogoutCounselor(ctx context.Context, token string) error {
	if err := s.q.DeleteCounselorSession(ctx, HashToken(token)); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}
