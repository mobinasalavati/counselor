package httpapi

import "github.com/gin-gonic/gin"

// ConfigureProxies makes c.ClientIP() trustworthy (Phase 1 review carry-over).
// gin.New() trusts every proxy by default, so any client could send its own
// X-Forwarded-For and choose the "IP" our rate limits see. Here nothing is trusted
// unless TRUSTED_PROXIES lists it (the nginx container), and only X-Forwarded-For
// is read, which nginx overwrites with the real peer address (nginx/proxy.conf).
// SetTrustedProxies(nil) means "trust no proxy".
func ConfigureProxies(r *gin.Engine, trusted []string) error {
	r.ForwardedByClientIP = true
	r.RemoteIPHeaders = []string{"X-Forwarded-For"}
	if len(trusted) == 0 {
		trusted = nil
	}
	return r.SetTrustedProxies(trusted)
}
