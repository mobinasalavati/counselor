package httpapi

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"konkoor/internal/auth"
)

// authAPI groups the authentication handlers with their dependencies.
type authAPI struct {
	logger *slog.Logger
	svc    *auth.Service
	limits *Limits
	secure bool
	// aiEnabled mirrors Deps.AIEnabled and is only reported by me.
	aiEnabled bool
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// login implements POST /api/v1/auth/login (spec §7-1). The per-IP limiter runs as route
// middleware; the per-email limiter is applied here because it needs the parsed body.
func (a *authAPI) login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ValidationFailed(c, map[string]string{"body": "invalid_json"})
		return
	}
	email := auth.NormalizeEmail(req.Email)
	fields := map[string]string{}
	if email == "" || len(email) > 254 {
		fields["email"] = "required"
	}
	if req.Password == "" || len(req.Password) > 128 {
		fields["password"] = "required"
	}
	if len(fields) > 0 {
		ValidationFailed(c, fields)
		return
	}
	// Only well-formed addresses get a per-email budget: junk strings can never be a real
	// account, and keeping them out of the limiter stops attacker-chosen garbage from
	// filling its bounded key space (which would deny real counselors, fail closed). They
	// still pay the per-IP limit and a dummy bcrypt comparison inside LoginCounselor.
	limitKey, wellFormed := auth.CanonicalEmail(req.Email)
	if wellFormed {
		if ok, retry := a.limits.LoginEmail.Allow(limitKey); !ok {
			RateLimited(c, retry)
			return
		}
	}
	token, counselor, err := a.svc.LoginCounselor(c.Request.Context(), email, req.Password)
	if errors.Is(err, auth.ErrInvalidCredentials) {
		WriteError(c, http.StatusUnauthorized, "invalid_credentials", "ایمیل یا رمز عبور نادرست است", nil)
		return
	}
	if err != nil {
		internalError(c, a.logger, err)
		return
	}
	a.limits.LoginEmail.Reset(limitKey)
	setSessionCookie(c, CounselorCookie, token, a.secure)
	c.JSON(http.StatusOK, counselorJSON(counselor))
}

// logout implements POST /api/v1/auth/logout: idempotent, always clears the cookie.
func (a *authAPI) logout(c *gin.Context) {
	// Clear first: even if revoking fails below, the browser must drop the cookie.
	clearSessionCookie(c, CounselorCookie, a.secure)
	// Only a value shaped like an issued token can name a session; anything else is skipped
	// without touching the database.
	if token, err := c.Cookie(CounselorCookie); err == nil && auth.PlausibleToken(token) {
		if err := a.svc.LogoutCounselor(c.Request.Context(), token); err != nil {
			internalError(c, a.logger, err)
			return
		}
	}
	c.Status(http.StatusNoContent)
}

// me implements GET /api/v1/auth/me. Besides the profile it reports ai_enabled (the deployment's AI
// capability) so the counselor UI can hide AI-only controls when no provider is configured. The login
// response deliberately stays the plain profile.
func (a *authAPI) me(c *gin.Context) {
	body := counselorJSON(CounselorFrom(c))
	body["ai_enabled"] = a.aiEnabled
	c.JSON(http.StatusOK, body)
}

func counselorJSON(cn auth.Counselor) gin.H {
	return gin.H{"id": cn.ID, "email": cn.Email, "name": cn.Name}
}
