package httpapi

import (
	"net/netip"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"konkoor/internal/ratelimit"
)

// Limits holds the spec §7-5 limiters.
type Limits struct {
	LoginIP    *ratelimit.Limiter // 5 / minute per client IP
	LoginEmail *ratelimit.Limiter // 10 / hour per email
	VerifyPin  *ratelimit.Limiter // 10 / minute per access_token, independent of IP (spec §7-3)
	// VerifyPinClient is a coarser per-client cap in front of VerifyPin. Every well-shaped token
	// gets a fresh per-token budget and costs a bcrypt comparison, so without it one client could
	// burn unbounded CPU with random tokens. 60/min leaves room for a school behind one NAT.
	VerifyPinClient *ratelimit.Limiter
	Session         *ratelimit.Limiter // 120 / minute per authenticated session
	// RegenerateNotes caps the paid provider calls of POST /plans/:id/analysis/regenerate-notes: 10 / hour
	// per counselor.
	RegenerateNotes *ratelimit.Limiter
	// GenerateNext caps POST /plans/:id/generate-next (a paid provider call per new draft): 10 / hour per
	// counselor, counting every request, refusals and an existing draft included.
	GenerateNext *ratelimit.Limiter
}

func NewLimits(opts ...ratelimit.Option) *Limits {
	return &Limits{
		LoginIP:         ratelimit.New(5, time.Minute, opts...),
		LoginEmail:      ratelimit.New(10, time.Hour, opts...),
		VerifyPin:       ratelimit.New(10, time.Minute, opts...),
		VerifyPinClient: ratelimit.New(60, time.Minute, opts...),
		Session:         ratelimit.New(120, time.Minute, opts...),
		RegenerateNotes: ratelimit.New(10, time.Hour, opts...),
		GenerateNext:    ratelimit.New(10, time.Hour, opts...),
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

// clientKey is the per-client rate-limit key. It starts from c.ClientIP(), which honours
// forwarding headers only from the configured trusted proxies. IPv4-mapped IPv6 addresses
// are unmapped so both spellings of one client share a budget, and IPv6 clients are keyed by
// their /64: a single subscriber commonly controls a whole /64, so per-address keys would
// give an attacker effectively unlimited budgets (and unlimited limiter keys).
func clientKey(c *gin.Context) string {
	raw := c.ClientIP()
	addr, err := netip.ParseAddr(raw)
	if err != nil {
		return raw
	}
	addr = addr.Unmap().WithZone("")
	if addr.Is4() {
		return addr.String()
	}
	prefix, err := addr.Prefix(64)
	if err != nil {
		return raw
	}
	return prefix.String()
}

// counselorKey is the per-counselor rate-limit key; it only runs behind RequireCounselor.
func counselorKey(c *gin.Context) string {
	return "counselor:" + strconv.FormatInt(CounselorFrom(c).ID, 10)
}
