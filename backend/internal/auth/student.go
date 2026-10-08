package auth

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"konkoor/internal/store"
)

const (
	MaxPinAttempts  = 5                // spec §7-3: lock after 5 failed attempts
	PinLockDuration = 15 * time.Minute // spec §7-3
)

var pinPattern = regexp.MustCompile(`^[0-9]{4}$`)

// ValidPin reports whether s is a 4-digit PIN.
func ValidPin(s string) bool { return pinPattern.MatchString(s) }

type Student struct {
	ID    int64
	Name  string
	Track string
	Grade string
}

// PinLockedError is returned while a student's PIN is locked; Until is when it unlocks.
type PinLockedError struct{ Until time.Time }

func (e *PinLockedError) Error() string {
	return "auth: pin locked until " + e.Until.Format(time.RFC3339)
}

// VerifyStudentPin checks the PIN for an access token and opens a session (returned as a
// raw cookie token). Layer 1 of spec §7-3: the attempt is reserved atomically before the
// bcrypt comparison. Unknown tokens, archived students and wrong PINs all return
// ErrInvalidCredentials after the same bcrypt work.
func (s *Service) VerifyStudentPin(ctx context.Context, accessToken, pin string) (string, error) {
	// A malformed PIN can never be correct, and a token that is oversized or not valid
	// text can never exist (and would make Postgres reject the query), so neither consumes
	// an attempt or reaches the database. They take the same bcrypt time as any failure.
	if !ValidPin(pin) || !plausibleAccessToken(accessToken) {
		_ = secretMatches(s.dummyHash, pin)
		return "", ErrInvalidCredentials
	}
	row, err := s.q.ReservePinAttempt(ctx, store.ReservePinAttemptParams{
		MaxAttempts: MaxPinAttempts,
		LockSeconds: int32(PinLockDuration.Seconds()),
		AccessToken: accessToken,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		// Only a student that exists, is not archived and is still locked (database clock)
		// reveals the lock; everything else is indistinguishable from a wrong PIN.
		lock, lerr := s.q.GetStudentPinLock(ctx, accessToken)
		if errors.Is(lerr, pgx.ErrNoRows) {
			_ = secretMatches(s.dummyHash, pin)
			return "", ErrInvalidCredentials
		}
		if lerr != nil {
			return "", fmt.Errorf("get pin lock: %w", lerr)
		}
		return "", &PinLockedError{Until: lock.Time}
	}
	if err != nil {
		return "", fmt.Errorf("reserve pin attempt: %w", err)
	}
	if !secretMatches(row.PinHash, pin) {
		return "", ErrInvalidCredentials // the attempt stays counted
	}
	token, tokenHash, err := NewToken()
	if err != nil {
		return "", err
	}
	// One transaction, so a failing reset cannot leave an orphan session. The reset runs
	// first: its row lock serialises concurrent sign-ins of the same student (two
	// FOR SHARE locks upgraded to UPDATE locks would deadlock). The session is bound to the
	// credentials that were just verified: if the counselor replaced the PIN or access
	// token (or the student was archived) while bcrypt was running, no row is inserted and
	// the whole transaction, including the reset, is rolled back.
	err = s.inTx(ctx, func(q *store.Queries) error {
		if err := q.ResetPinAttempts(ctx, row.ID); err != nil {
			return fmt.Errorf("reset pin attempts: %w", err)
		}
		n, err := q.CreateStudentSession(ctx, store.CreateStudentSessionParams{
			TokenHash: tokenHash, TtlSeconds: int32(SessionTTL.Seconds()),
			StudentID: row.ID, PinHash: row.PinHash, AccessToken: accessToken,
		})
		if err != nil {
			return fmt.Errorf("create student session: %w", err)
		}
		if n == 0 {
			return ErrInvalidCredentials
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return token, nil
}

// maxAccessTokenLen bounds what is sent to the database; real tokens are 43 characters.
const maxAccessTokenLen = 128

// plausibleAccessToken rejects values that cannot be a stored access token: too long, or
// containing a NUL byte or invalid UTF-8 (which Postgres refuses to accept as text).
func plausibleAccessToken(s string) bool {
	return len(s) <= maxAccessTokenLen && utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}

// StudentBySession resolves a cookie token; unknown, expired and archived-student sessions are ErrNoSession.
func (s *Service) StudentBySession(ctx context.Context, token string) (Student, error) {
	row, err := s.q.GetStudentBySession(ctx, HashToken(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return Student{}, ErrNoSession
	}
	if err != nil {
		return Student{}, fmt.Errorf("look up student session: %w", err)
	}
	return Student{ID: row.ID, Name: row.Name, Track: row.Track, Grade: row.Grade}, nil
}

// LogoutStudent deletes the session. Idempotent.
func (s *Service) LogoutStudent(ctx context.Context, token string) error {
	if err := s.q.DeleteStudentSession(ctx, HashToken(token)); err != nil {
		return fmt.Errorf("delete student session: %w", err)
	}
	return nil
}

// SetStudentPin sets (pin != "") or randomly generates (pin == "") the PIN of a student owned
// by counselorID. It clears any lock and revokes the student's sessions. generated is the
// new PIN when it was generated, so the counselor can be shown it once. A student owned by
// someone else is ErrNotFound (spec §3-3).
func (s *Service) SetStudentPin(ctx context.Context, counselorID, studentID int64, pin string) (generated string, err error) {
	if pin == "" {
		if generated, err = generatePin(); err != nil {
			return "", err
		}
		pin = generated
	} else if !ValidPin(pin) {
		return "", fmt.Errorf("%w: pin must be 4 digits", ErrInvalidInput)
	}
	hash, err := hashSecret(pin, s.cost)
	if err != nil {
		return "", fmt.Errorf("hash pin: %w", err)
	}
	err = s.inTx(ctx, func(q *store.Queries) error {
		n, err := q.SetStudentPinForCounselor(ctx, store.SetStudentPinForCounselorParams{
			PinHash: hash, StudentID: studentID, CounselorID: counselorID,
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		_, err = q.DeleteStudentSessionsForCounselor(ctx, store.DeleteStudentSessionsForCounselorParams{
			StudentID: studentID, CounselorID: counselorID,
		})
		return err
	})
	if err != nil {
		return "", err
	}
	return generated, nil
}

// RegenerateStudentToken replaces the student's access_token and revokes all of their
// sessions in one transaction (spec §7-2.4). Returns the new token.
func (s *Service) RegenerateStudentToken(ctx context.Context, counselorID, studentID int64) (string, error) {
	newToken, err := NewAccessToken()
	if err != nil {
		return "", err
	}
	err = s.inTx(ctx, func(q *store.Queries) error {
		_, err := q.RegenerateStudentAccessTokenForCounselor(ctx, store.RegenerateStudentAccessTokenForCounselorParams{
			AccessToken: newToken, StudentID: studentID, CounselorID: counselorID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		_, err = q.DeleteStudentSessionsForCounselor(ctx, store.DeleteStudentSessionsForCounselorParams{
			StudentID: studentID, CounselorID: counselorID,
		})
		return err
	})
	if err != nil {
		return "", err
	}
	return newToken, nil
}

// generatePin returns a uniformly distributed 4-digit PIN (rand.Int rejects, it does not
// take a modulo, so there is no bias).
func generatePin() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(10000))
	if err != nil {
		return "", fmt.Errorf("generate pin: %w", err)
	}
	return fmt.Sprintf("%04d", n.Int64()), nil
}
