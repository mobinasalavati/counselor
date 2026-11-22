package httpapi_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"konkoor/internal/httpapi"
)

func loginBody(email, password string) map[string]string {
	return map[string]string{"email": email, "password": password}
}

func TestLogin_SuccessSetsHardenedCookieAndHidesSecrets(t *testing.T) {
	e := newAuthEnv(t)
	e.seedCounselor("a@example.test")

	rec := e.call(http.MethodPost, "/api/v1/auth/login", loginBody("a@example.test", testPassword))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	c := cookieFrom(rec, "cs_session")
	if c == nil || c.Value == "" {
		t.Fatal("cs_session cookie missing")
	}
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.MaxAge != 2592000 {
		t.Errorf("cookie attributes wrong: %+v", c)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}
	if body := rec.Body.String(); strings.Contains(body, "password") || !strings.Contains(body, `"email":"a@example.test"`) {
		t.Errorf("body = %s", body)
	}
}

func TestLogin_EmailIsCaseInsensitive(t *testing.T) {
	e := newAuthEnv(t)
	e.seedCounselor("a@example.test")
	rec := e.call(http.MethodPost, "/api/v1/auth/login", loginBody("  A@Example.TEST ", testPassword))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestLogin_BadCredentialsAreIndistinguishableAndSetNoCookie(t *testing.T) {
	e := newAuthEnv(t)
	e.seedCounselor("a@example.test")

	wrong := e.call(http.MethodPost, "/api/v1/auth/login", loginBody("a@example.test", "wrong password!!"))
	unknown := e.call(http.MethodPost, "/api/v1/auth/login", loginBody("nobody@example.test", testPassword), fromIP("198.51.100.8"))

	for _, rec := range []string{wrong.Body.String(), unknown.Body.String()} {
		if !strings.Contains(rec, `"code":"invalid_credentials"`) {
			t.Fatalf("body = %s", rec)
		}
	}
	if wrong.Code != http.StatusUnauthorized || unknown.Code != http.StatusUnauthorized || wrong.Body.String() != unknown.Body.String() {
		t.Errorf("responses differ: %d %s vs %d %s", wrong.Code, wrong.Body, unknown.Code, unknown.Body)
	}
	if len(wrong.Result().Cookies()) != 0 {
		t.Error("failed login must not set cookies")
	}
}

func TestLogin_ValidationFailures(t *testing.T) {
	e := newAuthEnv(t)
	for name, body := range map[string]any{
		"missing password": map[string]string{"email": "a@example.test"},
		"missing email":    map[string]string{"password": "x"},
		"not an object":    []int{1},
	} {
		rec := e.call(http.MethodPost, "/api/v1/auth/login", body)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"code":"validation_failed"`) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
		e.clock.Advance(time.Minute) // stay clear of the per-IP limit
	}
}

func TestLogin_DoesNotLogCredentialsOrSessionTokens(t *testing.T) {
	e := newAuthEnv(t)
	e.seedCounselor("a@example.test")

	ok := e.call(http.MethodPost, "/api/v1/auth/login", loginBody("a@example.test", testPassword))
	token := cookieFrom(ok, "cs_session").Value
	e.call(http.MethodPost, "/api/v1/auth/login", loginBody("a@example.test", "wrong password!!"), fromIP("198.51.100.8"))
	e.call(http.MethodGet, "/api/v1/auth/me", nil, withCookie("cs_session", token))
	e.call(http.MethodPost, "/api/v1/auth/logout", nil, withCookie("cs_session", token))
	// The 500 path logs the underlying error; it must not carry request data either.
	e.pool.Close()
	if rec := e.call(http.MethodPost, "/api/v1/auth/login", loginBody("a@example.test", testPassword), fromIP("198.51.100.9")); rec.Code != http.StatusInternalServerError {
		t.Fatalf("closed pool should yield 500, got %d", rec.Code)
	}

	out := e.logs.String()
	if !strings.Contains(out, `"route":"/api/v1/auth/login"`) || !strings.Contains(out, `"msg":"request failed"`) {
		t.Fatalf("expected access-log and error-log lines, got: %s", out)
	}
	for _, secret := range []string{testPassword, "wrong password!!", "a@example.test", token} {
		if strings.Contains(out, secret) {
			t.Fatalf("log leaked %q: %s", secret, out)
		}
	}
}

func TestMe_ReportsAIEnabled(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		e := newAuthEnvWith(t, func(d *httpapi.Deps, _ *fakeClock) { d.AIEnabled = enabled })
		e.seedCounselor("a@example.test")
		token := e.loginCounselor("a@example.test")

		rec := e.call(http.MethodGet, "/api/v1/auth/me", nil, withCookie("cs_session", token))
		if rec.Code != http.StatusOK {
			t.Fatalf("ai_enabled=%v: status = %d: %s", enabled, rec.Code, rec.Body.String())
		}
		var me map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &me); err != nil {
			t.Fatal(err)
		}
		if got, ok := me["ai_enabled"].(bool); !ok || got != enabled {
			t.Errorf("me ai_enabled = %v (%T), want %v: %s", me["ai_enabled"], me["ai_enabled"], enabled, rec.Body.String())
		}
		for _, k := range []string{"id", "email", "name"} {
			if _, ok := me[k]; !ok {
				t.Errorf("me lacks %q: %s", k, rec.Body.String())
			}
		}
		// The login response keeps its shape: the flag is a property of /auth/me only.
		login := e.call(http.MethodPost, "/api/v1/auth/login", loginBody("a@example.test", testPassword), fromIP("198.51.100.9"))
		if strings.Contains(login.Body.String(), "ai_enabled") {
			t.Errorf("login must not carry ai_enabled: %s", login.Body.String())
		}
	}
}

func TestMe_RequiresValidSession(t *testing.T) {
	e := newAuthEnv(t)
	e.seedCounselor("a@example.test")
	token := e.loginCounselor("a@example.test")

	ok := e.call(http.MethodGet, "/api/v1/auth/me", nil, withCookie("cs_session", token))
	if ok.Code != http.StatusOK || !strings.Contains(ok.Body.String(), `"email":"a@example.test"`) {
		t.Fatalf("me: %d %s", ok.Code, ok.Body.String())
	}
	if rec := e.call(http.MethodGet, "/api/v1/auth/me", nil); rec.Code != http.StatusUnauthorized ||
		!strings.Contains(rec.Body.String(), `"code":"unauthenticated"`) {
		t.Errorf("no cookie: %d %s", rec.Code, rec.Body.String())
	}
	if rec := e.call(http.MethodGet, "/api/v1/auth/me", nil, withCookie("cs_session", "garbage")); rec.Code != http.StatusUnauthorized {
		t.Errorf("garbage cookie: %d", rec.Code)
	}
	if _, err := e.pool.Exec(t.Context(), `UPDATE counselor_sessions SET expires_at = now() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	if rec := e.call(http.MethodGet, "/api/v1/auth/me", nil, withCookie("cs_session", token)); rec.Code != http.StatusUnauthorized {
		t.Errorf("expired session: %d", rec.Code)
	}
}

func TestLogout_RevokesSessionAndClearsCookie(t *testing.T) {
	e := newAuthEnv(t)
	e.seedCounselor("a@example.test")
	token := e.loginCounselor("a@example.test")

	rec := e.call(http.MethodPost, "/api/v1/auth/logout", nil, withCookie("cs_session", token))

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d", rec.Code)
	}
	if c := cookieFrom(rec, "cs_session"); c == nil || c.MaxAge >= 0 {
		t.Errorf("cookie should be cleared: %+v", c)
	}
	if rec := e.call(http.MethodGet, "/api/v1/auth/me", nil, withCookie("cs_session", token)); rec.Code != http.StatusUnauthorized {
		t.Errorf("session still valid after logout: %d", rec.Code)
	}
	if rec := e.call(http.MethodPost, "/api/v1/auth/logout", nil); rec.Code != http.StatusNoContent {
		t.Errorf("logout without a session should still be 204, got %d", rec.Code)
	}
}

func TestLogin_PerIPLimitAllowsFiveAttemptsPerMinute(t *testing.T) {
	e := newAuthEnv(t)
	e.seedCounselor("a@example.test")
	for i := 1; i <= 5; i++ {
		if rec := e.call(http.MethodPost, "/api/v1/auth/login", loginBody("a@example.test", "wrong password!!")); rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d", i, rec.Code)
		}
	}
	rec := e.call(http.MethodPost, "/api/v1/auth/login", loginBody("a@example.test", testPassword))
	if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), `"code":"rate_limited"`) {
		t.Fatalf("6th attempt: %d %s", rec.Code, rec.Body.String())
	}
	if secs, err := strconv.Atoi(rec.Header().Get("Retry-After")); err != nil || secs < 1 || secs > 60 {
		t.Errorf("Retry-After = %q", rec.Header().Get("Retry-After"))
	}
	// a different IP is unaffected
	if rec := e.call(http.MethodPost, "/api/v1/auth/login", loginBody("a@example.test", testPassword), fromIP("198.51.100.99")); rec.Code != http.StatusOK {
		t.Errorf("other IP: %d", rec.Code)
	}
	e.clock.Advance(61 * time.Second)
	if rec := e.call(http.MethodPost, "/api/v1/auth/login", loginBody("a@example.test", testPassword)); rec.Code != http.StatusOK {
		t.Errorf("after the window: %d", rec.Code)
	}
}

func TestLogin_SpoofedForwardedForDoesNotBypassIPLimit(t *testing.T) {
	e := newAuthEnv(t) // no trusted proxies configured
	e.seedCounselor("a@example.test")
	var last int
	for i := 1; i <= 6; i++ {
		rec := e.call(http.MethodPost, "/api/v1/auth/login", loginBody("a@example.test", "wrong password!!"),
			withHeader("X-Forwarded-For", fmt.Sprintf("10.9.8.%d", i)), withHeader("X-Real-IP", fmt.Sprintf("10.9.8.%d", i)))
		last = rec.Code
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("6th attempt with fresh spoofed X-Forwarded-For got %d, want 429", last)
	}
}

func TestLogin_PerEmailLimitIsTenPerHourAcrossIPs(t *testing.T) {
	e := newAuthEnv(t)
	e.seedCounselor("a@example.test")
	for i := 1; i <= 10; i++ {
		rec := e.call(http.MethodPost, "/api/v1/auth/login", loginBody("A@example.test", "wrong password!!"), fromIP(fmt.Sprintf("198.51.100.%d", i)))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d", i, rec.Code)
		}
	}
	// case changes cannot dodge the limit, and even the right password is refused while limited
	rec := e.call(http.MethodPost, "/api/v1/auth/login", loginBody("a@EXAMPLE.test", testPassword), fromIP("198.51.100.200"))
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("11th attempt: %d %s", rec.Code, rec.Body.String())
	}
	e.clock.Advance(time.Hour + time.Second)
	if rec := e.call(http.MethodPost, "/api/v1/auth/login", loginBody("a@example.test", testPassword), fromIP("198.51.100.201")); rec.Code != http.StatusOK {
		t.Errorf("after an hour: %d", rec.Code)
	}
}

func TestLogin_SuccessResetsPerEmailCounter(t *testing.T) {
	e := newAuthEnv(t)
	e.seedCounselor("a@example.test")
	ip := 0
	attempt := func(password string) int {
		ip++
		return e.call(http.MethodPost, "/api/v1/auth/login", loginBody("a@example.test", password), fromIP(fmt.Sprintf("203.0.113.%d", ip))).Code
	}
	for i := 0; i < 9; i++ {
		if c := attempt("wrong password!!"); c != http.StatusUnauthorized {
			t.Fatalf("setup attempt: %d", c)
		}
	}
	if c := attempt(testPassword); c != http.StatusOK {
		t.Fatalf("login: %d", c)
	}
	for i := 0; i < 9; i++ {
		if c := attempt("wrong password!!"); c != http.StatusUnauthorized {
			t.Fatalf("after a successful login the email budget must be fresh, got %d", c)
		}
	}
}

func TestMutatingRequestsNeedAllowedOrigin(t *testing.T) {
	e := newAuthEnv(t)
	e.seedCounselor("a@example.test")
	body := loginBody("a@example.test", testPassword)

	if rec := e.call(http.MethodPost, "/api/v1/auth/login", body, noOrigin()); rec.Code != http.StatusForbidden {
		t.Errorf("no Origin: %d", rec.Code)
	}
	if rec := e.call(http.MethodPost, "/api/v1/auth/login", body, withHeader("Origin", "https://evil.example")); rec.Code != http.StatusForbidden {
		t.Errorf("foreign Origin: %d", rec.Code)
	}
}

func TestAuthenticatedRoutesAreLimitedTo120PerMinutePerSession(t *testing.T) {
	e := newAuthEnv(t)
	e.seedCounselor("a@example.test")
	token := e.loginCounselor("a@example.test")
	for i := 1; i <= 120; i++ {
		if rec := e.call(http.MethodGet, "/api/v1/auth/me", nil, withCookie("cs_session", token)); rec.Code != http.StatusOK {
			t.Fatalf("request %d: %d", i, rec.Code)
		}
	}
	rec := e.call(http.MethodGet, "/api/v1/auth/me", nil, withCookie("cs_session", token))
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("121st request: %d", rec.Code)
	}
}

func TestLogin_RateLimitedBeforeCredentialsAreChecked(t *testing.T) {
	e := newAuthEnv(t)
	e.seedCounselor("a@example.test")
	for i := 0; i < 5; i++ {
		e.call(http.MethodPost, "/api/v1/auth/login", loginBody("a@example.test", "wrong password!!"))
	}
	rec := e.call(http.MethodPost, "/api/v1/auth/login", loginBody("a@example.test", testPassword))
	if rec.Code != http.StatusTooManyRequests || len(rec.Result().Cookies()) != 0 {
		t.Fatalf("limited login must be 429 without cookies, got %d %v", rec.Code, rec.Result().Cookies())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("429 must be no-store, got %q", rec.Header().Get("Cache-Control"))
	}
}

func TestLogin_IPLimitUsesClientIPBehindTrustedProxy(t *testing.T) {
	e := newAuthEnvWith(t, func(d *httpapi.Deps, _ *fakeClock) { d.TrustedProxies = []string{"10.0.0.0/8"} })
	e.seedCounselor("a@example.test")
	viaProxy := func(client string) int {
		return e.call(http.MethodPost, "/api/v1/auth/login", loginBody("a@example.test", "wrong password!!"),
			fromIP("10.1.2.3"), withHeader("X-Forwarded-For", client)).Code
	}
	for i := 0; i < 5; i++ {
		if c := viaProxy("203.0.113.5"); c != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d", i+1, c)
		}
	}
	if c := viaProxy("203.0.113.5"); c != http.StatusTooManyRequests {
		t.Fatalf("same client behind the proxy must be limited, got %d", c)
	}
	if c := viaProxy("203.0.113.6"); c != http.StatusUnauthorized {
		t.Fatalf("a different client behind the proxy must have its own budget, got %d", c)
	}
}

func TestLogin_MalformedEmailsDoNotConsumeEmailBudget(t *testing.T) {
	e := newAuthEnv(t)
	for i := 0; i < 12; i++ {
		rec := e.call(http.MethodPost, "/api/v1/auth/login", loginBody("not-an-email", testPassword), fromIP(fmt.Sprintf("198.51.100.%d", i+1)))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d %s", i+1, rec.Code, rec.Body.String())
		}
	}
}

func TestLogout_NeedsAllowedOrigin(t *testing.T) {
	e := newAuthEnv(t)
	e.seedCounselor("a@example.test")
	token := e.loginCounselor("a@example.test")
	rec := e.call(http.MethodPost, "/api/v1/auth/logout", nil, withCookie("cs_session", token), withHeader("Origin", "https://evil.example"))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site logout: %d", rec.Code)
	}
	if rec := e.call(http.MethodGet, "/api/v1/auth/me", nil, withCookie("cs_session", token)); rec.Code != http.StatusOK {
		t.Errorf("session must survive a blocked logout: %d", rec.Code)
	}
}

func TestSessions_HaveIndependentRateLimitBudgets(t *testing.T) {
	e := newAuthEnv(t)
	e.seedCounselor("a@example.test")
	first := e.loginCounselor("a@example.test")
	second := e.loginCounselor("a@example.test")
	if first == second {
		t.Fatal("two logins must yield two sessions")
	}
	for i := 1; i <= 120; i++ {
		if rec := e.call(http.MethodGet, "/api/v1/auth/me", nil, withCookie("cs_session", first)); rec.Code != http.StatusOK {
			t.Fatalf("request %d: %d", i, rec.Code)
		}
	}
	if rec := e.call(http.MethodGet, "/api/v1/auth/me", nil, withCookie("cs_session", first)); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("first session should be limited, got %d", rec.Code)
	}
	if rec := e.call(http.MethodGet, "/api/v1/auth/me", nil, withCookie("cs_session", second)); rec.Code != http.StatusOK {
		t.Fatalf("second session must have its own budget, got %d", rec.Code)
	}
}

// A cookie that cannot be a session token is rejected without a database round trip. The
// closed pool proves it: any query would turn the answer into a 500.
func TestMalformedSessionCookieNeverReachesTheDatabase(t *testing.T) {
	e := newAuthEnv(t)
	e.pool.Close()
	for name, v := range map[string]string{
		"short":   "abc",
		"long":    strings.Repeat("A", 4096),
		"padding": strings.Repeat("A", 42) + "=",
		"nul":     strings.Repeat("A", 42) + "\x00",
	} {
		rec := e.call(http.MethodGet, "/api/v1/auth/me", nil, withCookie("cs_session", v))
		if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), `"code":"unauthenticated"`) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	// a well-formed token does reach the database, which here fails
	wellFormed := strings.Repeat("A", 43)
	if rec := e.call(http.MethodGet, "/api/v1/auth/me", nil, withCookie("cs_session", wellFormed)); rec.Code != http.StatusInternalServerError {
		t.Errorf("well-formed token with the database down: %d", rec.Code)
	}
}

func TestLogout_MalformedCookieSkipsDatabaseButClearsCookie(t *testing.T) {
	e := newAuthEnv(t)
	e.pool.Close()
	rec := e.call(http.MethodPost, "/api/v1/auth/logout", nil, withCookie("cs_session", "not-a-token"))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d", rec.Code)
	}
	if c := cookieFrom(rec, "cs_session"); c == nil || c.MaxAge >= 0 {
		t.Errorf("cookie should be cleared: %+v", c)
	}
}

func TestLogout_ClearsCookieEvenWhenRevocationFails(t *testing.T) {
	e := newAuthEnv(t)
	e.pool.Close()
	rec := e.call(http.MethodPost, "/api/v1/auth/logout", nil, withCookie("cs_session", strings.Repeat("A", 43)))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("a failed revocation must be reported, got %d", rec.Code)
	}
	if c := cookieFrom(rec, "cs_session"); c == nil || c.MaxAge >= 0 {
		t.Errorf("cookie must be cleared even when the DELETE fails: %+v", c)
	}
}

func TestLogin_RejectsWrongTypesOversizedPasswordAndAcceptsLastDuplicateKey(t *testing.T) {
	e := newAuthEnv(t)
	e.seedCounselor("a@example.test")
	expectValidation := func(name string, body any) {
		t.Helper()
		rec := e.call(http.MethodPost, "/api/v1/auth/login", body)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"code":"validation_failed"`) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
		if len(rec.Result().Cookies()) != 0 {
			t.Errorf("%s: no cookie expected", name)
		}
		e.clock.Advance(time.Minute) // stay clear of the per-IP limit
	}
	expectValidation("numeric email", json.RawMessage(`{"email":123,"password":"x"}`))
	expectValidation("object password", json.RawMessage(`{"email":"a@example.test","password":{"a":1}}`))
	expectValidation("null body", json.RawMessage(`null`))
	expectValidation("129-byte password", loginBody("a@example.test", strings.Repeat("p", 129)))

	// encoding/json keeps the last of duplicate keys; the handler must act on exactly that value
	dup := json.RawMessage(`{"email":"other@example.test","email":"a@example.test","password":"` + testPassword + `"}`)
	if rec := e.call(http.MethodPost, "/api/v1/auth/login", dup); rec.Code != http.StatusOK ||
		!strings.Contains(rec.Body.String(), `"email":"a@example.test"`) {
		t.Errorf("duplicate keys: %d %s", rec.Code, rec.Body.String())
	}
}

// failedLoginStatuses sends one wrong-password login per option set and returns the statuses.
func failedLoginStatuses(e *authEnv, opts ...[]reqOpt) []int {
	var codes []int
	for _, o := range opts {
		codes = append(codes, e.call(http.MethodPost, "/api/v1/auth/login", loginBody("a@example.test", "wrong password!!"), o...).Code)
	}
	return codes
}

func TestLogin_IPv6AddressesInOneSlash64ShareTheIPBudget(t *testing.T) {
	e := newAuthEnv(t)
	e.seedCounselor("a@example.test")
	// five distinct addresses in 2001:db8:1:2::/64 spend the budget together
	var attempts [][]reqOpt
	for i := 1; i <= 6; i++ {
		attempts = append(attempts, []reqOpt{fromIP(fmt.Sprintf("2001:db8:1:2::%x", i))})
	}
	codes := failedLoginStatuses(e, attempts...)
	if codes[4] != http.StatusUnauthorized || codes[5] != http.StatusTooManyRequests {
		t.Fatalf("statuses = %v, want the 6th address in the same /64 limited", codes)
	}
	// a different /64 is unaffected
	if got := failedLoginStatuses(e, []reqOpt{fromIP("2001:db8:1:3::1")}); got[0] != http.StatusUnauthorized {
		t.Fatalf("other /64 = %d, want its own budget", got[0])
	}
}

func TestLogin_IPv4MappedIPv6SharesBudgetWithIPv4(t *testing.T) {
	e := newAuthEnvWith(t, func(d *httpapi.Deps, _ *fakeClock) { d.TrustedProxies = []string{"10.0.0.0/8"} })
	e.seedCounselor("a@example.test")
	via := func(forwarded string) []reqOpt {
		return []reqOpt{fromIP("10.1.2.3"), withHeader("X-Forwarded-For", forwarded)}
	}
	// a trusted proxy may relay the client address in either spelling; both are one client
	codes := failedLoginStatuses(e, via("203.0.113.5"), via("::ffff:203.0.113.5"), via("203.0.113.5"),
		via("::ffff:203.0.113.5"), via("203.0.113.5"), via("::ffff:203.0.113.5"))
	if codes[4] != http.StatusUnauthorized || codes[5] != http.StatusTooManyRequests {
		t.Fatalf("statuses = %v, want the mapped spelling to share the IPv4 budget", codes)
	}
}

var _ = httpapi.CounselorCookie // keep the exported cookie-name contract under test
