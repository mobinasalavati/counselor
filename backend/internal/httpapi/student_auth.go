package httpapi

import (
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"konkoor/internal/auth"
)

const studentKey = "student"

type verifyPinRequest struct {
	Pin string `json:"pin"`
}

// verifyPinLimitKey is the rate-limit key of POST /s/:access_token/verify-pin (spec §7-3:
// per access token, independent of IP). Only tokens shaped like an issued one get their own
// budget, keyed by hash so the raw token never sits in the limiter. Anything else cannot name
// a student, so it must not be able to fill the limiter's bounded key space (which would let an
// attacker evict or starve real students' budgets); such requests share one budget per client.
//
// NOTE: this couples to the token shape. Student access tokens MUST be created with
// auth.NewAccessToken (32 random bytes, 43 base64url characters); a token of any other shape
// would fall into the shared per-client junk bucket instead of its own budget. Phase 4 student
// creation must therefore never generate tokens by other means.
func verifyPinLimitKey(c *gin.Context) string {
	if token := c.Param("access_token"); auth.PlausibleToken(token) {
		return "pin:" + hex.EncodeToString(auth.HashToken(token))
	}
	return "pin-junk:" + clientKey(c)
}

// verifyPin implements POST /s/:access_token/verify-pin (spec §7-2/§7-3). The access token and
// PIN are never echoed in a response or written to a log.
func (a *authAPI) verifyPin(c *gin.Context) {
	var req verifyPinRequest
	if err := c.ShouldBindJSON(&req); err != nil || !auth.ValidPin(req.Pin) {
		ValidationFailed(c, map[string]string{"pin": "must_be_4_digits"})
		return
	}
	token, err := a.svc.VerifyStudentPin(c.Request.Context(), c.Param("access_token"), req.Pin)
	var locked *auth.PinLockedError
	switch {
	case errors.As(err, &locked):
		PinLocked(c, time.Until(locked.Until))
	case errors.Is(err, auth.ErrInvalidCredentials):
		// One answer for an unknown token, an archived student and a wrong PIN.
		WriteError(c, http.StatusUnauthorized, "invalid_credentials", "پین یا لینک نامعتبر است", nil)
	case err != nil:
		internalError(c, a.logger, err)
	default:
		setSessionCookie(c, StudentCookie, token, a.secure)
		c.Status(http.StatusNoContent)
	}
}

// studentLogout implements POST /s/logout: idempotent, always clears the cookie.
func (a *authAPI) studentLogout(c *gin.Context) {
	// Clear first: even if revoking fails below, the browser must drop the cookie.
	clearSessionCookie(c, StudentCookie, a.secure)
	if token, err := c.Cookie(StudentCookie); err == nil && auth.PlausibleToken(token) {
		if err := a.svc.LogoutStudent(c.Request.Context(), token); err != nil {
			internalError(c, a.logger, err)
			return
		}
	}
	c.Status(http.StatusNoContent)
}

// studentMe implements GET /api/v1/s/me: the student's own profile, no counselor data.
func (a *authAPI) studentMe(c *gin.Context) {
	st := StudentFrom(c)
	c.JSON(http.StatusOK, gin.H{"name": st.Name, "track": st.Track, "grade": st.Grade})
}

// RequireStudent authenticates the st_session cookie and applies the per-session limit.
// Handlers must use StudentFrom(c).ID and never an id supplied by the client (spec §3-4).
// Every failure path aborts; only a live session of a non-archived student reaches the handler.
func RequireStudent(svc *auth.Service, l *Limits, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, err := c.Cookie(StudentCookie)
		// A value that cannot be a token we issued is rejected before any database work.
		if err != nil || !auth.PlausibleToken(token) {
			Unauthenticated(c)
			return
		}
		st, err := svc.StudentBySession(c.Request.Context(), token)
		if errors.Is(err, auth.ErrNoSession) {
			Unauthenticated(c)
			return
		}
		if err != nil {
			internalError(c, logger, err)
			return
		}
		// Keyed by the token hash with its own prefix (counselor sessions use "c:"); only tokens
		// that resolved to a live session reach the limiter.
		if ok, retry := l.Session.Allow("s:" + hex.EncodeToString(auth.HashToken(token))); !ok {
			RateLimited(c, retry)
			return
		}
		c.Set(studentKey, st)
		c.Next()
	}
}

// StudentFrom returns the authenticated student; only valid behind RequireStudent.
func StudentFrom(c *gin.Context) auth.Student {
	v, _ := c.Get(studentKey)
	st, _ := v.(auth.Student)
	return st
}
