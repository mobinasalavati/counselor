package auth_test

import (
	"errors"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"konkoor/internal/auth"
	"konkoor/internal/store"
)

func TestVerifyStudentPin_CorrectPinOpensSession(t *testing.T) {
	svc, pool := newService(t)
	cid := seedCounselor(t, svc, "a@example.test").ID
	sid := insertStudent(t, pool, cid, "tok-1", "1234")

	token, err := svc.VerifyStudentPin(ctx, "tok-1", "1234")
	if err != nil {
		t.Fatal(err)
	}
	st, err := svc.StudentBySession(ctx, token)
	if err != nil || st.ID != sid {
		t.Fatalf("session student = %+v, %v", st, err)
	}
}

func TestVerifyStudentPin_FifthFailureLocksForFifteenMinutes(t *testing.T) {
	svc, pool := newService(t)
	cid := seedCounselor(t, svc, "a@example.test").ID
	insertStudent(t, pool, cid, "tok-1", "1234")

	for i := 1; i <= auth.MaxPinAttempts; i++ {
		if _, err := svc.VerifyStudentPin(ctx, "tok-1", "0000"); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Fatalf("attempt %d err = %v", i, err)
		}
	}
	_, err := svc.VerifyStudentPin(ctx, "tok-1", "1234") // correct PIN, but locked
	var locked *auth.PinLockedError
	if !errors.As(err, &locked) {
		t.Fatalf("err = %v, want *PinLockedError", err)
	}
	if d := time.Until(locked.Until); d < 14*time.Minute || d > 15*time.Minute+5*time.Second {
		t.Errorf("lock remaining = %v, want about 15m", d)
	}
	if n := count(t, pool, `SELECT count(*) FROM student_sessions`); n != 0 {
		t.Errorf("locked student got %d sessions", n)
	}
}

func TestVerifyStudentPin_ExpiredLockRestartsCounting(t *testing.T) {
	svc, pool := newService(t)
	cid := seedCounselor(t, svc, "a@example.test").ID
	insertStudent(t, pool, cid, "tok-1", "1234")
	pool.Exec(ctx, `UPDATE students SET failed_pin_attempts = 5, pin_locked_until = now() - interval '1 minute'`)

	if _, err := svc.VerifyStudentPin(ctx, "tok-1", "0000"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("err = %v", err)
	}
	if n := count(t, pool, `SELECT failed_pin_attempts FROM students WHERE pin_locked_until IS NULL`); n != 1 {
		t.Fatalf("failed_pin_attempts after expired lock = %d, want 1 (restart) with no lock", n)
	}
	if _, err := svc.VerifyStudentPin(ctx, "tok-1", "1234"); err != nil {
		t.Fatalf("correct PIN after expiry: %v", err)
	}
}

func TestVerifyStudentPin_SuccessResetsFailureCount(t *testing.T) {
	svc, pool := newService(t)
	cid := seedCounselor(t, svc, "a@example.test").ID
	insertStudent(t, pool, cid, "tok-1", "1234")
	for i := 0; i < 3; i++ {
		svc.VerifyStudentPin(ctx, "tok-1", "0000")
	}
	if _, err := svc.VerifyStudentPin(ctx, "tok-1", "1234"); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT failed_pin_attempts FROM students`); n != 0 {
		t.Fatalf("failed_pin_attempts = %d, want 0", n)
	}
}

func TestVerifyStudentPin_ConcurrentGuessesAreBudgeted(t *testing.T) {
	svc, pool := newService(t)
	cid := seedCounselor(t, svc, "a@example.test").ID
	insertStudent(t, pool, cid, "tok-1", "1234")

	const workers = 30
	results := make(chan error, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.VerifyStudentPin(ctx, "tok-1", "0000")
			results <- err
		}()
	}
	wg.Wait()
	close(results)

	var wrong, locked int
	for err := range results {
		var pl *auth.PinLockedError
		switch {
		case errors.As(err, &pl):
			locked++
		case errors.Is(err, auth.ErrInvalidCredentials):
			wrong++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if wrong != auth.MaxPinAttempts || locked != workers-auth.MaxPinAttempts {
		t.Fatalf("wrong=%d locked=%d, want exactly %d guesses evaluated", wrong, locked, auth.MaxPinAttempts)
	}
}

// The correct PIN fired in parallel with wrong guesses must never open more than the
// budgeted attempts' worth of evaluation: once the lock is set no guess is evaluated at all,
// even the correct one.
func TestVerifyStudentPin_ConcurrentCorrectPinAfterLockIsRejected(t *testing.T) {
	svc, pool := newService(t)
	cid := seedCounselor(t, svc, "a@example.test").ID
	insertStudent(t, pool, cid, "tok-1", "1234")
	for i := 0; i < auth.MaxPinAttempts; i++ {
		svc.VerifyStudentPin(ctx, "tok-1", "0000")
	}

	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.VerifyStudentPin(ctx, "tok-1", "1234")
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		var pl *auth.PinLockedError
		if !errors.As(err, &pl) {
			t.Fatalf("err = %v, want *PinLockedError", err)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM student_sessions`); n != 0 {
		t.Fatalf("locked student got %d sessions", n)
	}
}

func TestVerifyStudentPin_UnknownTokenArchivedStudentAndMalformedPin(t *testing.T) {
	svc, pool := newService(t)
	cid := seedCounselor(t, svc, "a@example.test").ID
	insertStudent(t, pool, cid, "tok-1", "1234")
	insertStudent(t, pool, cid, "tok-archived", "1234")
	pool.Exec(ctx, `UPDATE students SET is_archived = true WHERE access_token = 'tok-archived'`)

	for name, in := range map[string][2]string{
		"unknown token": {"nope", "1234"},
		"archived":      {"tok-archived", "1234"},
		"malformed pin": {"tok-1", "12"},
	} {
		if _, err := svc.VerifyStudentPin(ctx, in[0], in[1]); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("%s: err = %v, want ErrInvalidCredentials", name, err)
		}
	}
	if n := count(t, pool, `SELECT failed_pin_attempts FROM students WHERE access_token = 'tok-1'`); n != 0 {
		t.Errorf("a malformed PIN must not consume an attempt, got %d", n)
	}
	if n := count(t, pool, `SELECT failed_pin_attempts FROM students WHERE access_token = 'tok-archived'`); n != 0 {
		t.Errorf("an archived student must not be touched, got %d attempts", n)
	}
}

// Only a valid token reveals the lock; an archived student who happens to be locked must look
// exactly like an unknown token.
func TestVerifyStudentPin_ArchivedLockedStudentDoesNotLeakLock(t *testing.T) {
	svc, pool := newService(t)
	cid := seedCounselor(t, svc, "a@example.test").ID
	insertStudent(t, pool, cid, "tok-1", "1234")
	pool.Exec(ctx, `UPDATE students SET is_archived = true, failed_pin_attempts = 5, pin_locked_until = now() + interval '10 minutes'`)

	_, err := svc.VerifyStudentPin(ctx, "tok-1", "1234")
	var pl *auth.PinLockedError
	if errors.As(err, &pl) || !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("err = %v, want plain ErrInvalidCredentials", err)
	}
}

func TestVerifyStudentPin_SessionNotCreatedForReplacedCredentials(t *testing.T) {
	svc, pool := newService(t)
	cid := seedCounselor(t, svc, "a@example.test").ID
	sid := insertStudent(t, pool, cid, "tok-1", "1234")

	var pinHash string
	if err := pool.QueryRow(ctx, `SELECT pin_hash FROM students WHERE id = $1`, sid).Scan(&pinHash); err != nil {
		t.Fatal(err)
	}
	q := store.New(pool)
	create := func(hash, token string) int64 {
		n, err := q.CreateStudentSession(ctx, store.CreateStudentSessionParams{
			TokenHash: auth.HashToken("s-" + hash), TtlSeconds: 60, StudentID: sid, PinHash: hash, AccessToken: token,
		})
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := create(pinHash, "tok-1"); n != 1 {
		t.Fatalf("current credentials: rows = %d, want 1", n)
	}
	if _, err := svc.SetStudentPin(ctx, cid, sid, "4321"); err != nil { // replaces the PIN hash
		t.Fatal(err)
	}
	if n := create(pinHash, "tok-1"); n != 0 {
		t.Errorf("stale pin hash: rows = %d, want 0", n)
	}
	var fresh string
	pool.QueryRow(ctx, `SELECT pin_hash FROM students WHERE id = $1`, sid).Scan(&fresh)
	if _, err := svc.RegenerateStudentToken(ctx, cid, sid); err != nil {
		t.Fatal(err)
	}
	if n := create(fresh, "tok-1"); n != 0 {
		t.Errorf("stale access token: rows = %d, want 0", n)
	}
	pool.Exec(ctx, `UPDATE students SET is_archived = true`)
	var token string
	pool.QueryRow(ctx, `SELECT access_token FROM students WHERE id = $1`, sid).Scan(&token)
	if n := create(fresh, token); n != 0 {
		t.Errorf("archived student: rows = %d, want 0", n)
	}
}

func TestStudentBySession_ExpiredAndArchived(t *testing.T) {
	svc, pool := newService(t)
	cid := seedCounselor(t, svc, "a@example.test").ID
	insertStudent(t, pool, cid, "tok-1", "1234")
	token, _ := svc.VerifyStudentPin(ctx, "tok-1", "1234")

	pool.Exec(ctx, `UPDATE students SET is_archived = true`)
	if _, err := svc.StudentBySession(ctx, token); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("archived: err = %v", err)
	}
	pool.Exec(ctx, `UPDATE students SET is_archived = false`)
	if _, err := svc.StudentBySession(ctx, token); err != nil {
		t.Fatalf("unarchived: %v", err)
	}
	pool.Exec(ctx, `UPDATE student_sessions SET expires_at = now() - interval '1 second'`)
	if _, err := svc.StudentBySession(ctx, token); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("expired: err = %v", err)
	}
}

func TestLogoutStudent_RevokesSession(t *testing.T) {
	svc, pool := newService(t)
	cid := seedCounselor(t, svc, "a@example.test").ID
	insertStudent(t, pool, cid, "tok-1", "1234")
	token, _ := svc.VerifyStudentPin(ctx, "tok-1", "1234")
	if err := svc.LogoutStudent(ctx, token); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.StudentBySession(ctx, token); !errors.Is(err, auth.ErrNoSession) {
		t.Fatalf("err = %v", err)
	}
}

func TestSetStudentPin_GeneratedPinWorksAndRevokesSessionsAndLock(t *testing.T) {
	svc, pool := newService(t)
	cid := seedCounselor(t, svc, "a@example.test").ID
	insertStudent(t, pool, cid, "tok-1", "1234")
	oldSession, _ := svc.VerifyStudentPin(ctx, "tok-1", "1234")
	pool.Exec(ctx, `UPDATE students SET failed_pin_attempts = 5, pin_locked_until = now() + interval '10 minutes'`)

	pin, err := svc.SetStudentPin(ctx, cid, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^[0-9]{4}$`).MatchString(pin) {
		t.Fatalf("generated pin = %q", pin)
	}
	if _, err := svc.StudentBySession(ctx, oldSession); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("old session must be revoked, err = %v", err)
	}
	if _, err := svc.VerifyStudentPin(ctx, "tok-1", pin); err != nil {
		t.Fatalf("new pin should work and the lock must be cleared: %v", err)
	}
}

func TestSetStudentPin_SuppliedPinValidated(t *testing.T) {
	svc, pool := newService(t)
	cid := seedCounselor(t, svc, "a@example.test").ID
	insertStudent(t, pool, cid, "tok-1", "1234")

	if _, err := svc.SetStudentPin(ctx, cid, 1, "12a4"); !errors.Is(err, auth.ErrInvalidInput) {
		t.Fatalf("err = %v, want ErrInvalidInput", err)
	}
	if generated, err := svc.SetStudentPin(ctx, cid, 1, "4321"); err != nil || generated != "" {
		t.Fatalf("supplied pin: generated=%q err=%v", generated, err)
	}
	if _, err := svc.VerifyStudentPin(ctx, "tok-1", "4321"); err != nil {
		t.Fatal(err)
	}
}

func TestSetStudentPin_OtherCounselorsStudentIsNotFoundAndUnchanged(t *testing.T) {
	svc, pool := newService(t)
	owner := seedCounselor(t, svc, "a@example.test").ID
	other := seedCounselor(t, svc, "b@example.test").ID
	sid := insertStudent(t, pool, owner, "tok-1", "1234")
	session, _ := svc.VerifyStudentPin(ctx, "tok-1", "1234")

	if _, err := svc.SetStudentPin(ctx, other, sid, "9999"); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	if _, err := svc.VerifyStudentPin(ctx, "tok-1", "1234"); err != nil {
		t.Fatalf("original pin must still work: %v", err)
	}
	if _, err := svc.StudentBySession(ctx, session); err != nil {
		t.Fatalf("a rejected set-pin must not revoke sessions: %v", err)
	}
}

func TestRegenerateStudentToken(t *testing.T) {
	svc, pool := newService(t)
	owner := seedCounselor(t, svc, "a@example.test").ID
	other := seedCounselor(t, svc, "b@example.test").ID
	sid := insertStudent(t, pool, owner, "tok-1", "1234")
	session, _ := svc.VerifyStudentPin(ctx, "tok-1", "1234")

	if _, err := svc.RegenerateStudentToken(ctx, other, sid); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("other counselor err = %v, want ErrNotFound", err)
	}
	if _, err := svc.StudentBySession(ctx, session); err != nil {
		t.Fatalf("a rejected regenerate must not revoke sessions: %v", err)
	}

	newToken, err := svc.RegenerateStudentToken(ctx, owner, sid)
	if err != nil {
		t.Fatal(err)
	}
	if len(newToken) != 43 || newToken == "tok-1" {
		t.Fatalf("new token = %q", newToken)
	}
	if _, err := svc.StudentBySession(ctx, session); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("sessions must be revoked, err = %v", err)
	}
	if _, err := svc.VerifyStudentPin(ctx, "tok-1", "1234"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Errorf("old link must stop working, err = %v", err)
	}
	if _, err := svc.VerifyStudentPin(ctx, newToken, "1234"); err != nil {
		t.Errorf("new link must work: %v", err)
	}
}

func TestVerifyStudentPin_ImpossibleAccessTokensAreInvalidCredentialsWithoutTouchingStudents(t *testing.T) {
	svc, pool := newService(t)
	cid := seedCounselor(t, svc, "a@example.test").ID
	insertStudent(t, pool, cid, "tok-1", "1234")

	for name, tok := range map[string]string{
		"NUL byte":     "tok-1\x00x",
		"invalid utf8": "tok-\xff\xfe",
		"1000 chars":   strings.Repeat("a", 1000),
	} {
		if _, err := svc.VerifyStudentPin(ctx, tok, "1234"); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Errorf("%s: err = %v, want ErrInvalidCredentials", name, err)
		}
	}
	if n := count(t, pool, `SELECT failed_pin_attempts FROM students`); n != 0 {
		t.Errorf("failed_pin_attempts = %d, want 0", n)
	}
	if _, err := svc.VerifyStudentPin(ctx, "tok-1", "1234"); err != nil {
		t.Fatalf("real token must still work: %v", err)
	}
}

// A link regenerated after an attack must not open locked: the counselor's regeneration is the
// recovery action, so it clears the failed-attempt counter and the lock like a PIN change does.
func TestRegenerateStudentToken_ClearsFailedAttemptsAndLock(t *testing.T) {
	svc, pool := newService(t)
	owner := seedCounselor(t, svc, "a@example.test").ID
	sid := insertStudent(t, pool, owner, "tok-1", "1234")
	for i := 0; i < auth.MaxPinAttempts; i++ {
		if _, err := svc.VerifyStudentPin(ctx, "tok-1", "0000"); !errors.Is(err, auth.ErrInvalidCredentials) {
			t.Fatalf("attempt %d: %v", i, err)
		}
	}
	var locked *auth.PinLockedError
	if _, err := svc.VerifyStudentPin(ctx, "tok-1", "1234"); !errors.As(err, &locked) {
		t.Fatalf("setup: student should be locked, err = %v", err)
	}

	newToken, err := svc.RegenerateStudentToken(ctx, owner, sid)
	if err != nil {
		t.Fatal(err)
	}

	if n := count(t, pool, `SELECT count(*) FROM students WHERE failed_pin_attempts = 0 AND pin_locked_until IS NULL`); n != 1 {
		t.Errorf("failed attempts and lock must be cleared, rows = %d", n)
	}
	if _, err := svc.VerifyStudentPin(ctx, newToken, "1234"); err != nil {
		t.Fatalf("the new link must not open locked: %v", err)
	}
}
