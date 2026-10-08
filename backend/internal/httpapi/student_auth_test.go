package httpapi_test

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func pinBody(pin string) map[string]string { return map[string]string{"pin": pin} }

// tok returns a well-formed access token (43 canonical base64url characters, the shape
// auth.NewAccessToken issues) that starts with label, so tests stay readable.
func tok(label string) string {
	if len(label) > 42 {
		panic("label too long")
	}
	return label + strings.Repeat("x", 42-len(label)) + "A"
}

func verifyURL(token string) string { return "/s/" + token + "/verify-pin" }

func TestVerifyPin_CorrectPinSetsCookieAndMeReturnsOnlyStudentData(t *testing.T) {
	e := newAuthEnv(t)
	cid := e.seedCounselor("a@example.test").ID
	e.seedStudent(cid, tok("one"), "1234")

	rec := e.call(http.MethodPost, verifyURL(tok("one")), pinBody("1234"))

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}
	c := cookieFrom(rec, "st_session")
	if c == nil || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.MaxAge != 2592000 {
		t.Fatalf("cookie wrong: %+v", c)
	}
	me := e.call(http.MethodGet, "/api/v1/s/me", nil, withCookie("st_session", c.Value))
	if me.Code != http.StatusOK {
		t.Fatalf("me: %d %s", me.Code, me.Body.String())
	}
	if me.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("me Cache-Control = %q", me.Header().Get("Cache-Control"))
	}
	body := me.Body.String()
	for _, banned := range []string{"counselor", "access_token", "pin_hash", tok("one")} {
		if strings.Contains(body, banned) {
			t.Errorf("student profile leaks %q: %s", banned, body)
		}
	}
	if !strings.Contains(body, `"name":"Student"`) {
		t.Errorf("body = %s", body)
	}
}

func TestVerifyPin_WrongPinUnknownTokenAndArchivedStudentGiveTheSameResponse(t *testing.T) {
	e := newAuthEnv(t)
	cid := e.seedCounselor("a@example.test").ID
	e.seedStudent(cid, tok("one"), "1234")
	archived := e.seedStudent(cid, tok("gone"), "1234")
	e.pool.Exec(t.Context(), `UPDATE students SET is_archived = true WHERE id = $1`, archived)

	wrong := e.call(http.MethodPost, verifyURL(tok("one")), pinBody("0000"))
	unknown := e.call(http.MethodPost, verifyURL(tok("nope")), pinBody("0000"))
	malformed := e.call(http.MethodPost, verifyURL("not-a-token"), pinBody("0000"))
	gone := e.call(http.MethodPost, verifyURL(tok("gone")), pinBody("1234")) // right PIN, archived

	if wrong.Code != http.StatusUnauthorized {
		t.Fatalf("wrong pin: %d %s", wrong.Code, wrong.Body)
	}
	for name, rec := range map[string]*httptest.ResponseRecorder{"unknown": unknown, "malformed": malformed, "archived": gone} {
		if rec.Code != http.StatusUnauthorized || rec.Body.String() != wrong.Body.String() {
			t.Errorf("%s differs from wrong pin: %d %s vs %s", name, rec.Code, rec.Body, wrong.Body)
		}
	}
	if !strings.Contains(wrong.Body.String(), `"code":"invalid_credentials"`) {
		t.Errorf("body = %s", wrong.Body.String())
	}
	for name, rec := range map[string]*httptest.ResponseRecorder{"wrong": wrong, "unknown": unknown, "malformed": malformed, "archived": gone} {
		if rec.Header().Get("Set-Cookie") != "" || rec.Header().Get("Retry-After") != "" {
			t.Errorf("%s response carries a cookie or Retry-After: %v", name, rec.Header())
		}
	}
}

func TestVerifyPin_MalformedPinIs400AndDoesNotConsumeAnAttempt(t *testing.T) {
	e := newAuthEnv(t)
	cid := e.seedCounselor("a@example.test").ID
	e.seedStudent(cid, tok("one"), "1234")

	for _, body := range []any{pinBody("12"), pinBody("12345"), pinBody("abcd"), map[string]string{}} {
		rec := e.call(http.MethodPost, verifyURL(tok("one")), body)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"code":"validation_failed"`) {
			t.Errorf("%v: %d %s", body, rec.Code, rec.Body.String())
		}
	}
	if rec := e.call(http.MethodPost, verifyURL(tok("one")), nil); rec.Code != http.StatusBadRequest {
		t.Errorf("no body: %d", rec.Code)
	}
	var n int
	e.pool.QueryRow(t.Context(), `SELECT failed_pin_attempts FROM students`).Scan(&n)
	if n != 0 {
		t.Errorf("failed_pin_attempts = %d, want 0", n)
	}
}

func TestVerifyPin_LockoutIsPerStudentNotPerIP(t *testing.T) {
	e := newAuthEnv(t)
	cid := e.seedCounselor("a@example.test").ID
	e.seedStudent(cid, tok("one"), "1234")

	for i := 1; i <= 5; i++ { // five different IPs
		rec := e.call(http.MethodPost, verifyURL(tok("one")), pinBody("0000"), fromIP(fmt.Sprintf("198.51.100.%d", i)))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d", i, rec.Code)
		}
	}
	rec := e.call(http.MethodPost, verifyURL(tok("one")), pinBody("1234"), fromIP("203.0.113.77")) // right PIN, new IP
	if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), `"code":"pin_locked"`) {
		t.Fatalf("locked: %d %s", rec.Code, rec.Body.String())
	}
	if secs, err := strconv.Atoi(rec.Header().Get("Retry-After")); err != nil || secs < 890 || secs > 900 {
		t.Errorf("Retry-After = %q, want about 900", rec.Header().Get("Retry-After"))
	}
	if cookieFrom(rec, "st_session") != nil {
		t.Error("a locked student must not receive a session")
	}
}

func TestVerifyPin_RateLimitPerAccessTokenIgnoresIPAndForwardedFor(t *testing.T) {
	e := newAuthEnv(t)
	for i := 1; i <= 10; i++ {
		rec := e.call(http.MethodPost, verifyURL(tok("some")), pinBody("0000"),
			fromIP(fmt.Sprintf("198.51.100.%d", i)), withHeader("X-Forwarded-For", fmt.Sprintf("10.0.0.%d", i)))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d", i, rec.Code)
		}
	}
	rec := e.call(http.MethodPost, verifyURL(tok("some")), pinBody("0000"), fromIP("203.0.113.1"))
	if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), `"code":"rate_limited"`) {
		t.Fatalf("11th attempt: %d %s", rec.Code, rec.Body.String())
	}
	if secs, err := strconv.Atoi(rec.Header().Get("Retry-After")); err != nil || secs < 1 || secs > 60 {
		t.Errorf("Retry-After = %q", rec.Header().Get("Retry-After"))
	}
	if rec := e.call(http.MethodPost, verifyURL(tok("other")), pinBody("0000")); rec.Code != http.StatusUnauthorized {
		t.Errorf("another token must be unaffected: %d", rec.Code)
	}
	e.clock.Advance(61 * time.Second)
	if rec := e.call(http.MethodPost, verifyURL(tok("some")), pinBody("0000")); rec.Code != http.StatusUnauthorized {
		t.Errorf("after the window: %d", rec.Code)
	}
}

// Junk tokens can never name a student, so they must not get (or fill) per-token budgets:
// they share a per-client budget instead and cannot starve a real student's link.
func TestVerifyPin_MalformedTokensAreLimitedPerClientAndDoNotAffectRealTokens(t *testing.T) {
	e := newAuthEnv(t)
	cid := e.seedCounselor("a@example.test").ID
	e.seedStudent(cid, tok("one"), "1234")

	for i := 1; i <= 10; i++ {
		rec := e.call(http.MethodPost, verifyURL(fmt.Sprintf("junk-%d", i)), pinBody("0000"))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d", i, rec.Code)
		}
	}
	if rec := e.call(http.MethodPost, verifyURL("junk-11"), pinBody("0000")); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("11th junk attempt from one client: %d %s", rec.Code, rec.Body.String())
	}
	// Same client, real token: unaffected by the junk flood.
	if rec := e.call(http.MethodPost, verifyURL(tok("one")), pinBody("1234")); rec.Code != http.StatusNoContent {
		t.Errorf("real token after junk flood: %d %s", rec.Code, rec.Body.String())
	}
	// A different client still gets its own junk budget.
	if rec := e.call(http.MethodPost, verifyURL("junk-x"), pinBody("0000"), fromIP("203.0.113.9")); rec.Code != http.StatusUnauthorized {
		t.Errorf("other client junk: %d", rec.Code)
	}
}

func TestVerifyPin_DoesNotLogTokenOrPin(t *testing.T) {
	e := newAuthEnv(t)
	cid := e.seedCounselor("a@example.test").ID
	secret := tok("SECRET-ACCESS-TOKEN")
	e.seedStudent(cid, secret, "4821")
	e.call(http.MethodPost, verifyURL(secret), pinBody("4821"))
	e.call(http.MethodPost, verifyURL(secret), pinBody("0000"))
	e.call(http.MethodPost, verifyURL("SECRET-JUNK-TOKEN"), pinBody("0000"))

	out := e.logs.String()
	if strings.Contains(out, "SECRET-") {
		t.Fatalf("token reached the log: %s", out)
	}
	sawRoute := false
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		var line map[string]any
		if err := json.Unmarshal(sc.Bytes(), &line); err != nil {
			t.Fatalf("log line: %v", err)
		}
		if line["route"] == "/s/:access_token/verify-pin" {
			sawRoute = true
		}
		for k, v := range line { // request_id and duration_ms are random digits, not user data
			if s := fmt.Sprint(v); k != "request_id" && k != "duration_ms" && strings.Contains(s, "4821") {
				t.Fatalf("pin reached the log in %q: %s", k, sc.Text())
			}
		}
	}
	if !sawRoute {
		t.Fatalf("route template missing from log: %s", out)
	}
}

func TestStudentLogout_RevokesSessionAndCoexistsWithVerifyRoute(t *testing.T) {
	e := newAuthEnv(t)
	cid := e.seedCounselor("a@example.test").ID
	e.seedStudent(cid, tok("one"), "1234")
	c := cookieFrom(e.call(http.MethodPost, verifyURL(tok("one")), pinBody("1234")), "st_session")

	rec := e.call(http.MethodPost, "/s/logout", nil, withCookie("st_session", c.Value))

	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout: %d", rec.Code)
	}
	if cleared := cookieFrom(rec, "st_session"); cleared == nil || cleared.MaxAge >= 0 {
		t.Errorf("cookie should be cleared: %+v", cleared)
	}
	if me := e.call(http.MethodGet, "/api/v1/s/me", nil, withCookie("st_session", c.Value)); me.Code != http.StatusUnauthorized {
		t.Errorf("session still valid: %d", me.Code)
	}
}

func TestStudentLogout_IsIdempotentAndIgnoresJunkCookies(t *testing.T) {
	e := newAuthEnv(t)
	for _, opts := range [][]reqOpt{nil, {withCookie("st_session", "junk")}, {withCookie("st_session", strings.Repeat("z", 5000))}} {
		rec := e.call(http.MethodPost, "/s/logout", nil, opts...)
		if rec.Code != http.StatusNoContent {
			t.Errorf("logout: %d %s", rec.Code, rec.Body.String())
		}
		if cleared := cookieFrom(rec, "st_session"); cleared == nil || cleared.MaxAge >= 0 {
			t.Errorf("cookie should be cleared: %+v", cleared)
		}
	}
}

func TestStudentAndCounselorSessionsAreNotInterchangeable(t *testing.T) {
	e := newAuthEnv(t)
	cid := e.seedCounselor("a@example.test").ID
	e.seedStudent(cid, tok("one"), "1234")
	counselorToken := e.loginCounselor("a@example.test")
	studentToken := cookieFrom(e.call(http.MethodPost, verifyURL(tok("one")), pinBody("1234")), "st_session").Value

	if rec := e.call(http.MethodGet, "/api/v1/s/me", nil, withCookie("cs_session", counselorToken)); rec.Code != http.StatusUnauthorized {
		t.Errorf("counselor cookie on student route: %d", rec.Code)
	}
	if rec := e.call(http.MethodGet, "/api/v1/s/me", nil, withCookie("st_session", counselorToken)); rec.Code != http.StatusUnauthorized {
		t.Errorf("counselor token in the student cookie: %d", rec.Code)
	}
	if rec := e.call(http.MethodGet, "/api/v1/auth/me", nil, withCookie("st_session", studentToken)); rec.Code != http.StatusUnauthorized {
		t.Errorf("student cookie on counselor route: %d", rec.Code)
	}
	if rec := e.call(http.MethodGet, "/api/v1/auth/me", nil, withCookie("cs_session", studentToken)); rec.Code != http.StatusUnauthorized {
		t.Errorf("student token in the counselor cookie: %d", rec.Code)
	}
}

func TestStudentMe_RequiresSessionAndArchivedStudentsLoseAccess(t *testing.T) {
	e := newAuthEnv(t)
	cid := e.seedCounselor("a@example.test").ID
	e.seedStudent(cid, tok("one"), "1234")
	if rec := e.call(http.MethodGet, "/api/v1/s/me", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("no cookie: %d", rec.Code)
	}
	if rec := e.call(http.MethodGet, "/api/v1/s/me", nil, withCookie("st_session", "junk")); rec.Code != http.StatusUnauthorized {
		t.Errorf("junk cookie: %d", rec.Code)
	}
	token := cookieFrom(e.call(http.MethodPost, verifyURL(tok("one")), pinBody("1234")), "st_session").Value
	e.pool.Exec(t.Context(), `UPDATE students SET is_archived = true`)
	if rec := e.call(http.MethodGet, "/api/v1/s/me", nil, withCookie("st_session", token)); rec.Code != http.StatusUnauthorized {
		t.Errorf("archived student: %d", rec.Code)
	}
	if rec := e.call(http.MethodPost, verifyURL(tok("one")), pinBody("1234"), fromIP("203.0.113.5")); rec.Code != http.StatusUnauthorized {
		t.Errorf("archived student verify-pin: %d", rec.Code)
	}
}

func TestStudentSessionLimit_IsPerSessionAndKeyedAwayFromCounselorSessions(t *testing.T) {
	e := newAuthEnv(t)
	cid := e.seedCounselor("a@example.test").ID
	e.seedStudent(cid, tok("one"), "1234")
	student := cookieFrom(e.call(http.MethodPost, verifyURL(tok("one")), pinBody("1234")), "st_session").Value
	counselor := e.loginCounselor("a@example.test")

	for i := 1; i <= 120; i++ {
		if rec := e.call(http.MethodGet, "/api/v1/s/me", nil, withCookie("st_session", student)); rec.Code != http.StatusOK {
			t.Fatalf("request %d: %d", i, rec.Code)
		}
	}
	rec := e.call(http.MethodGet, "/api/v1/s/me", nil, withCookie("st_session", student))
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("121st request: %d", rec.Code)
	}
	if rec := e.call(http.MethodGet, "/api/v1/auth/me", nil, withCookie("cs_session", counselor)); rec.Code != http.StatusOK {
		t.Errorf("counselor session shares the student budget: %d", rec.Code)
	}
}
