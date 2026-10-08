package httpapi

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"
)

// OriginCheck is the CSRF defence that complements SameSite=Lax cookies (spec §7-1):
// every request that is not GET/HEAD/OPTIONS must carry an Origin header that is
// either the request's own host or one of the allowed origins. A missing or "null"
// Origin is rejected; browsers always send Origin on cross-origin and same-origin
// non-GET requests, so only non-browser clients have to add the header themselves.
func OriginCheck(allowed []string) gin.HandlerFunc {
	set := make(map[string]struct{}, len(allowed))
	for _, o := range allowed {
		set[strings.ToLower(o)] = struct{}{}
	}
	return func(c *gin.Context) {
		switch c.Request.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			c.Next()
			return
		}
		if originAllowed(c.GetHeader("Origin"), c.Request.Host, set) {
			c.Next()
			return
		}
		WriteError(c, http.StatusForbidden, "origin_not_allowed", "درخواست از مبدأ نامعتبر ارسال شده است", nil)
	}
}

func originAllowed(origin, host string, allowed map[string]struct{}) bool {
	if origin == "" || origin == "null" {
		return false
	}
	if _, ok := allowed[strings.ToLower(origin)]; ok {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" || u.User != nil {
		return false
	}
	return strings.EqualFold(u.Host, host)
}
