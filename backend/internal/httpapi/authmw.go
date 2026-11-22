package httpapi

import (
	"encoding/hex"
	"errors"
	"log/slog"

	"github.com/gin-gonic/gin"

	"konkoor/internal/auth"
)

const counselorCtxKey = "counselor"

// NoStore marks responses as uncacheable (they carry cookies, PINs or tokens).
func NoStore() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Next()
	}
}

// RequireCounselor authenticates the cs_session cookie against the database and applies
// the per-session limit (120/min). Handlers read the caller with CounselorFrom and must
// scope every query by that id (spec §3-4).
func RequireCounselor(svc *auth.Service, l *Limits, logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		token, err := c.Cookie(CounselorCookie)
		// A value that cannot be a token we issued is rejected before any database work.
		if err != nil || !auth.PlausibleToken(token) {
			Unauthenticated(c)
			return
		}
		counselor, err := svc.CounselorBySession(c.Request.Context(), token)
		if errors.Is(err, auth.ErrNoSession) {
			Unauthenticated(c)
			return
		}
		if err != nil {
			internalError(c, logger, err)
			return
		}
		// Only tokens that resolved to a live session reach the limiter, so garbage cookies
		// cannot inflate its key space.
		if ok, retry := l.Session.Allow("c:" + hex.EncodeToString(auth.HashToken(token))); !ok {
			RateLimited(c, retry)
			return
		}
		c.Set(counselorCtxKey, counselor)
		c.Next()
	}
}

// CounselorFrom returns the authenticated counselor; only valid behind RequireCounselor.
func CounselorFrom(c *gin.Context) auth.Counselor {
	v, _ := c.Get(counselorCtxKey)
	counselor, _ := v.(auth.Counselor)
	return counselor
}
