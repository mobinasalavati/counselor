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

const (
	maxEmailBytes     = 254
	maxEmailLocalPart = 64
)

// NormalizeEmail is applied on every write and lookup (Phase 2 review carry-over).
func NormalizeEmail(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// validEmail trims and lowercases raw and reports whether the result is an acceptable
// address. Non-ASCII bytes are rejected before lowercasing, because some fold to ASCII
// (U+212A Kelvin sign becomes "k") and would alias another account. The check also keeps
// NUL bytes and oversized input away from the database.
func validEmail(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] >= 0x80 {
			return "", false
		}
	}
	email := NormalizeEmail(trimmed)
	at := strings.IndexByte(email, '@')
	if len(email) > maxEmailBytes || at < 1 || at > maxEmailLocalPart || !emailPattern.MatchString(email) {
		return "", false
	}
	return email, true
}

// isEmailTaken reports a unique violation on the email constraint only; any other
// unique violation is an unexpected internal error.
func isEmailTaken(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == uniqueViolation && pgErr.ConstraintName == "counselors_email_key"
}

// CreateCounselor registers an account (there is no public signup; spec §7-1.3).
func (s *Service) CreateCounselor(ctx context.Context, email, name, password string) (Counselor, error) {
	email, emailOK := validEmail(email)
	name = strings.TrimSpace(name)
	switch {
	case !emailOK:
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
	if isEmailTaken(err) {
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
	var row store.GetCounselorForLoginRow
	hash, found := s.dummyHash, false
	// Input that can never be a stored email skips the lookup (the database rejects NUL
	// bytes with an error) but still pays for a bcrypt comparison below.
	if normalized, ok := validEmail(email); ok {
		var err error
		row, err = s.q.GetCounselorForLogin(ctx, normalized)
		switch {
		case err == nil:
			hash, found = row.PasswordHash, true
		case !errors.Is(err, pgx.ErrNoRows):
			return "", Counselor{}, fmt.Errorf("look up counselor: %w", err)
		}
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

// CanonicalEmail returns the normalized form of raw and whether it is an acceptable address.
// The HTTP layer keys its per-email login limiter on it, so only addresses that could be a
// real account consume limiter memory.
func CanonicalEmail(raw string) (string, bool) { return validEmail(raw) }
