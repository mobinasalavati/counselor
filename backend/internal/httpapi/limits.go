package httpapi

import (
	"time"

	"github.com/gin-gonic/gin"

	"konkoor/internal/ratelimit"
)

// Limits holds the spec §7-5 limiters.
type Limits struct {
	LoginIP    *ratelimit.Limiter // 5 / minute per client IP
	LoginEmail *ratelimit.Limiter // 10 / hour per email
	VerifyPin  *ratelimit.Limiter // 10 / minute per access_token, independent of IP (spec §7-3)
	Session    *ratelimit.Limiter // 120 / minute per authenticated session
}

func NewLimits(opts ...ratelimit.Option) *Limits {
	return &Limits{
		LoginIP:    ratelimit.New(5, time.Minute, opts...),
		LoginEmail: ratelimit.New(10, time.Hour, opts...),
		VerifyPin:  ratelimit.New(10, time.Minute, opts...),
		Session:    ratelimit.New(120, time.Minute, opts...),
	}
}

// RateLimitBy limits requests on the key returned for each request; denied requests get 429 + Retry-After.
func RateLimitBy(l *ratelimit.Limiter, key func(*gin.Context) string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if ok, retry := l.Allow(key(c)); !ok {
			RateLimited(c, retry)
			return
		}
		c.Next()
	}
}
