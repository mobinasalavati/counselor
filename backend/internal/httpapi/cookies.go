package httpapi

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"konkoor/internal/auth"
)

const (
	CounselorCookie = "cs_session" // spec §7-1
	StudentCookie   = "st_session" // spec §7-2

	cookieMaxAge = int(auth.SessionTTL / time.Second)
)

// setSessionCookie sets HttpOnly; SameSite=Lax; Path=/; Max-Age=30d and Secure per SESSION_COOKIE_SECURE.
func setSessionCookie(c *gin.Context, name, token string, secure bool) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(name, token, cookieMaxAge, "/", "", secure, true)
}

func clearSessionCookie(c *gin.Context, name string, secure bool) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(name, "", -1, "/", "", secure, true)
}
