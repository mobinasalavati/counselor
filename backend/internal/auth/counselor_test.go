package auth_test

import (
	"errors"
	"strings"
	"testing"

	"konkoor/internal/auth"
)

func TestCreateCounselor_LowercasesEmailAndHashesPassword(t *testing.T) {
	svc, pool := newService(t)
	c, err := svc.CreateCounselor(ctx, "  Mixed@Example.TEST ", "Mina", "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if c.Email != "mixed@example.test" {
		t.Errorf("email = %q", c.Email)
	}
	var stored string
	if err := pool.QueryRow(ctx, `SELECT password_hash FROM counselors WHERE id = $1`, c.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored == "correct horse battery" || !strings.HasPrefix(stored, "$2") {
		t.Errorf("password must be stored as a bcrypt hash, got %q", stored)
	}
}

func TestCreateCounselor_DuplicateEmailInAnyCaseIsRejected(t *testing.T) {
	svc, _ := newService(t)
	seedCounselor(t, svc, "a@example.test")
	_, err := svc.CreateCounselor(ctx, "A@EXAMPLE.test", "Other", "correct horse battery")
	if !errors.Is(err, auth.ErrEmailTaken) {
		t.Fatalf("err = %v, want ErrEmailTaken", err)
	}
}

func TestCreateCounselor_Validation(t *testing.T) {
	svc, _ := newService(t)
	cases := map[string][3]string{
		"not an email":       {"not-an-email", "N", "correct horse battery"},
		"non-ascii email":    {"übér@example.test", "N", "correct horse battery"},
		"short password":     {"a@example.test", "N", "short"},
		"password over 72 B": {"a@example.test", "N", strings.Repeat("x", 73)},
		"blank name":         {"a@example.test", "  ", "correct horse battery"},
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := svc.CreateCounselor(ctx, in[0], in[1], in[2]); !errors.Is(err, auth.ErrInvalidInput) {
				t.Fatalf("err = %v, want ErrInvalidInput", err)
			}
		})
	}
}

func TestLoginCounselor_SuccessStoresOnlyTokenHash(t *testing.T) {
	svc, pool := newService(t)
	seedCounselor(t, svc, "a@example.test")

	token, c, err := svc.LoginCounselor(ctx, " A@Example.test ", "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if c.Email != "a@example.test" || token == "" {
		t.Fatalf("got %+v / %q", c, token)
	}
	if n := count(t, pool, `SELECT count(*) FROM counselor_sessions WHERE token_hash = $1`, auth.HashToken(token)); n != 1 {
		t.Errorf("sessions keyed by SHA-256(token) = %d, want 1", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM counselor_sessions WHERE token_hash = convert_to($1, 'UTF8')`, token); n != 0 {
		t.Error("the raw token must never be stored")
	}
}

func TestLoginCounselor_WrongPasswordAndUnknownEmailAreIndistinguishable(t *testing.T) {
	svc, pool := newService(t)
	seedCounselor(t, svc, "a@example.test")

	_, _, err1 := svc.LoginCounselor(ctx, "a@example.test", "wrong password!!")
	_, _, err2 := svc.LoginCounselor(ctx, "nobody@example.test", "correct horse battery")
	if !errors.Is(err1, auth.ErrInvalidCredentials) || !errors.Is(err2, auth.ErrInvalidCredentials) {
		t.Fatalf("errors = %v / %v", err1, err2)
	}
	if n := count(t, pool, `SELECT count(*) FROM counselor_sessions`); n != 0 {
		t.Errorf("failed logins created %d sessions", n)
	}
}

// bcrypt only looks at the first 72 bytes; without an explicit length check, anything that
// merely starts with the real password would log in.
func TestLoginCounselor_PasswordLongerThan72BytesNeverMatchesItsPrefix(t *testing.T) {
	svc, pool := newService(t)
	prefix := strings.Repeat("p", auth.MaxPasswordBytes)
	if _, err := svc.CreateCounselor(ctx, "a@example.test", "N", prefix); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.LoginCounselor(ctx, "a@example.test", prefix); err != nil {
		t.Fatalf("exact 72-byte password must log in: %v", err)
	}
	_, _, err := svc.LoginCounselor(ctx, "a@example.test", prefix+"extra")
	if !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("err = %v, want ErrInvalidCredentials", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM counselor_sessions`); n != 1 {
		t.Errorf("sessions = %d, want 1 (only the exact-password login)", n)
	}
}

func TestCounselorBySession_ValidExpiredAndUnknown(t *testing.T) {
	svc, pool := newService(t)
	seedCounselor(t, svc, "a@example.test")
	token, _, err := svc.LoginCounselor(ctx, "a@example.test", "correct horse battery")
	if err != nil {
		t.Fatal(err)
	}

	if c, err := svc.CounselorBySession(ctx, token); err != nil || c.Email != "a@example.test" {
		t.Fatalf("valid session: %+v %v", c, err)
	}
	if _, err := svc.CounselorBySession(ctx, "garbage"); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("unknown token err = %v", err)
	}
	if _, err := svc.CounselorBySession(ctx, ""); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("empty token err = %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE counselor_sessions SET expires_at = now() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CounselorBySession(ctx, token); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("expired session err = %v", err)
	}
}

func TestLogoutCounselor_RevokesSession(t *testing.T) {
	svc, _ := newService(t)
	seedCounselor(t, svc, "a@example.test")
	token, _, _ := svc.LoginCounselor(ctx, "a@example.test", "correct horse battery")

	if err := svc.LogoutCounselor(ctx, token); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CounselorBySession(ctx, token); !errors.Is(err, auth.ErrNoSession) {
		t.Fatalf("err = %v, want ErrNoSession after logout", err)
	}
	if err := svc.LogoutCounselor(ctx, token); err != nil {
		t.Errorf("logout must be idempotent, got %v", err)
	}
}

func TestLoginCounselor_HostileEmailsAreInvalidCredentialsNotErrors(t *testing.T) {
	svc, pool := newService(t)
	seedCounselor(t, svc, "ka@example.test")
	cases := map[string]string{
		"NUL byte":           "a\x00@example.test",
		"300 chars":          strings.Repeat("a", 300) + "@example.test",
		"local part over 64": strings.Repeat("a", 65) + "@example.test",
		"kelvin sign folds":  "Ka@example.test", // lowercases to "ka@example.test"
		"dotless/dotted I":   "İ@example.test",
		"empty":              "",
		"not an email":       "nope",
	}
	for name, email := range cases {
		t.Run(name, func(t *testing.T) {
			_, _, err := svc.LoginCounselor(ctx, email, "correct horse battery")
			if !errors.Is(err, auth.ErrInvalidCredentials) {
				t.Fatalf("err = %v, want ErrInvalidCredentials", err)
			}
		})
	}
	if n := count(t, pool, `SELECT count(*) FROM counselor_sessions`); n != 0 {
		t.Errorf("hostile logins created %d sessions", n)
	}
}

func TestCreateCounselor_RejectsFoldingAndOverlongEmails(t *testing.T) {
	svc, _ := newService(t)
	cases := map[string]string{
		"kelvin sign folds to k": "Ka@example.test",
		"U+0130 folds to i":      "İ@example.test",
		"NUL byte":               "a\x00@example.test",
		"local part 65 bytes":    strings.Repeat("a", 65) + "@example.test",
		"total over 254":         strings.Repeat("a", 60) + "@" + strings.Repeat("b.", 100) + "test",
	}
	for name, email := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := svc.CreateCounselor(ctx, email, "N", "correct horse battery"); !errors.Is(err, auth.ErrInvalidInput) {
				t.Fatalf("err = %v, want ErrInvalidInput", err)
			}
		})
	}
	if _, err := svc.CreateCounselor(ctx, strings.Repeat("a", 64)+"@example.test", "N", "correct horse battery"); err != nil {
		t.Errorf("64-byte local part must be accepted: %v", err)
	}
}
