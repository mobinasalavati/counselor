package httpapi_test

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestSetPin_GeneratedPinIsReturnedOnceAndWorks(t *testing.T) {
	e := newAuthEnv(t)
	cid := e.seedCounselor("a@example.test").ID
	sid := e.seedStudent(cid, tok("one"), "1234")
	cookie := e.loginCounselor("a@example.test")
	oldSession := cookieFrom(e.call(http.MethodPost, verifyURL(tok("one")), pinBody("1234")), "st_session").Value

	rec := e.call(http.MethodPost, "/api/v1/students/"+itoa(sid)+"/pin", map[string]string{}, withCookie("cs_session", cookie))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}
	out := decodeJSON[struct {
		Pin       string `json:"pin"`
		Generated bool   `json:"generated"`
	}](t, rec)
	if !out.Generated || !regexp.MustCompile(`^[0-9]{4}$`).MatchString(out.Pin) {
		t.Fatalf("response = %+v", out)
	}
	if me := e.call(http.MethodGet, "/api/v1/s/me", nil, withCookie("st_session", oldSession)); me.Code != http.StatusUnauthorized {
		t.Errorf("existing student session must be revoked: %d", me.Code)
	}
	if v := e.call(http.MethodPost, verifyURL(tok("one")), pinBody(out.Pin)); v.Code != http.StatusNoContent {
		t.Errorf("new pin should work: %d %s", v.Code, v.Body.String())
	}
	// The plaintext PIN is never logged (structured check: request_id / duration_ms are random digits).
	assertNoLeak(t, e.logs.String(), out.Pin)
}

func TestSetPin_SuppliedPinAndEmptyBodyAndValidation(t *testing.T) {
	e := newAuthEnv(t)
	cid := e.seedCounselor("a@example.test").ID
	sid := e.seedStudent(cid, tok("one"), "1234")
	cookie := e.loginCounselor("a@example.test")
	url := "/api/v1/students/" + itoa(sid) + "/pin"

	rec := e.call(http.MethodPost, url, map[string]string{"pin": "4321"}, withCookie("cs_session", cookie))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "4321") || !strings.Contains(rec.Body.String(), `"generated":false`) {
		t.Fatalf("supplied pin: %d %s", rec.Code, rec.Body.String())
	}
	if v := e.call(http.MethodPost, verifyURL(tok("one")), pinBody("4321")); v.Code != http.StatusNoContent {
		t.Errorf("supplied pin should work: %d", v.Code)
	}
	for _, bad := range []any{
		map[string]string{"pin": "12a4"}, map[string]string{"pin": "123"}, map[string]any{"pin": 1234},
		map[string]any{"pin": nil}, map[string]string{"pin": ""}, map[string]any{"pin": false}, []string{"1234"},
	} {
		if rec := e.call(http.MethodPost, url, bad, withCookie("cs_session", cookie)); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"code":"validation_failed"`) {
			t.Errorf("invalid pin %v: %d %s", bad, rec.Code, rec.Body.String())
		}
	}
	// Only an absent "pin" key generates; none of the rejected bodies may have rotated the PIN or revoked sessions.
	if v := e.call(http.MethodPost, verifyURL(tok("one")), pinBody("4321")); v.Code != http.StatusNoContent {
		t.Errorf("rejected bodies must leave the pin unchanged: %d", v.Code)
	}
	if rec := e.call(http.MethodPost, url, nil, withCookie("cs_session", cookie)); rec.Code != http.StatusOK { // no body = generate
		t.Errorf("empty body: %d %s", rec.Code, rec.Body.String())
	}
}

func TestSetPin_ClearsLock(t *testing.T) {
	e := newAuthEnv(t)
	cid := e.seedCounselor("a@example.test").ID
	sid := e.seedStudent(cid, tok("one"), "1234")
	cookie := e.loginCounselor("a@example.test")
	e.pool.Exec(t.Context(), `UPDATE students SET failed_pin_attempts = 5, pin_locked_until = now() + interval '10 minutes'`)

	e.call(http.MethodPost, "/api/v1/students/"+itoa(sid)+"/pin", map[string]string{"pin": "4321"}, withCookie("cs_session", cookie))

	if v := e.call(http.MethodPost, verifyURL(tok("one")), pinBody("4321")); v.Code != http.StatusNoContent {
		t.Fatalf("unlocked student should sign in: %d %s", v.Code, v.Body.String())
	}
}

func TestStudentCredentialEndpoints_OtherCounselorsStudentIs404AndUntouched(t *testing.T) {
	e := newAuthEnv(t)
	owner := e.seedCounselor("owner@example.test").ID
	e.seedCounselor("intruder@example.test")
	sid := e.seedStudent(owner, tok("one"), "1234")
	intruder := e.loginCounselor("intruder@example.test")
	ownerSession := cookieFrom(e.call(http.MethodPost, verifyURL(tok("one")), pinBody("1234")), "st_session").Value

	for _, path := range []string{"/pin", "/regenerate-token"} {
		rec := e.call(http.MethodPost, "/api/v1/students/"+itoa(sid)+path, map[string]string{"pin": "9999"}, withCookie("cs_session", intruder))
		if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), `"code":"not_found"`) {
			t.Errorf("%s: %d %s (want 404, never 403)", path, rec.Code, rec.Body.String())
		}
		// Indistinguishable from a student that does not exist.
		missing := e.call(http.MethodPost, "/api/v1/students/999999"+path, map[string]string{"pin": "9999"}, withCookie("cs_session", intruder))
		if missing.Code != rec.Code || missing.Body.String() != rec.Body.String() {
			t.Errorf("%s: other counselor's student differs from a missing one: %d %s vs %d %s", path, rec.Code, rec.Body, missing.Code, missing.Body)
		}
	}
	if v := e.call(http.MethodPost, verifyURL(tok("one")), pinBody("1234"), fromIP("203.0.113.9")); v.Code != http.StatusNoContent {
		t.Fatalf("owner's pin and link must be unchanged: %d", v.Code)
	}
	if me := e.call(http.MethodGet, "/api/v1/s/me", nil, withCookie("st_session", ownerSession)); me.Code != http.StatusOK {
		t.Errorf("owner's student session must survive: %d", me.Code)
	}
}

func TestStudentCredentialEndpoints_UnauthenticatedMissingAndMalformedIDs(t *testing.T) {
	e := newAuthEnv(t)
	e.seedCounselor("a@example.test")
	cookie := e.loginCounselor("a@example.test")

	for _, path := range []string{"/pin", "/regenerate-token"} {
		rec := e.call(http.MethodPost, "/api/v1/students/1"+path, map[string]string{})
		if rec.Code != http.StatusUnauthorized || rec.Header().Get("Cache-Control") != "no-store" {
			t.Errorf("unauthenticated %s: %d", path, rec.Code)
		}
	}
	for _, id := range []string{"999999", "abc", "0", "-5", "99999999999999999999"} {
		for _, path := range []string{"/pin", "/regenerate-token"} {
			rec := e.call(http.MethodPost, "/api/v1/students/"+id+path, map[string]string{}, withCookie("cs_session", cookie))
			if rec.Code != http.StatusNotFound {
				t.Errorf("id %q %s: %d", id, path, rec.Code)
			}
		}
	}
}

func TestRegenerateToken_ReplacesLinkAndRevokesSessions(t *testing.T) {
	e := newAuthEnv(t)
	cid := e.seedCounselor("a@example.test").ID
	sid := e.seedStudent(cid, tok("one"), "1234")
	cookie := e.loginCounselor("a@example.test")
	session := cookieFrom(e.call(http.MethodPost, verifyURL(tok("one")), pinBody("1234")), "st_session").Value

	rec := e.call(http.MethodPost, "/api/v1/students/"+itoa(sid)+"/regenerate-token", nil, withCookie("cs_session", cookie))

	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	newToken := decodeJSON[struct {
		AccessToken string `json:"access_token"`
	}](t, rec).AccessToken
	if len(newToken) != 43 || newToken == tok("one") {
		t.Fatalf("access_token = %q", newToken)
	}
	if me := e.call(http.MethodGet, "/api/v1/s/me", nil, withCookie("st_session", session)); me.Code != http.StatusUnauthorized {
		t.Errorf("student sessions must be revoked: %d", me.Code)
	}
	if v := e.call(http.MethodPost, verifyURL(tok("one")), pinBody("1234")); v.Code != http.StatusUnauthorized {
		t.Errorf("old link must stop working: %d", v.Code)
	}
	if v := e.call(http.MethodPost, verifyURL(newToken), pinBody("1234")); v.Code != http.StatusNoContent {
		t.Errorf("new link must work: %d", v.Code)
	}
	if strings.Contains(e.logs.String(), newToken) {
		t.Error("access token reached the log")
	}
}
