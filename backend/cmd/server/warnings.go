package main

import (
	"net"
	"net/url"
	"time"

	"konkoor/internal/config"
)

// sessionPurgeInterval is how often expired sessions are deleted. It must stay positive:
// auth.Service.RunPurgeLoop refuses to run otherwise (enforced by a test).
const sessionPurgeInterval = time.Hour

// motivationSettleInterval is how often motivation snapshots, default goals, points and badges are persisted.
const motivationSettleInterval = 15 * time.Minute

// proxyWarnings returns startup warnings about the TRUSTED_PROXIES setting. They never
// contain secrets and never stop the server (development runs without a reverse proxy).
func proxyWarnings(trusted []string) []string {
	if len(trusted) == 0 {
		return []string{"TRUSTED_PROXIES is empty: X-Forwarded-For is ignored. Behind a reverse proxy (nginx) " +
			"every client then shares the proxy's address, so the per-client login (5/min) and verify-pin (60/min) " +
			"limits become a global lockout; set TRUSTED_PROXIES to the proxy's network"}
	}
	var out []string
	for _, p := range trusted {
		if _, n, err := net.ParseCIDR(p); err == nil {
			if ones, _ := n.Mask.Size(); ones == 0 {
				out = append(out, "TRUSTED_PROXIES entry "+p+" trusts every client: X-Forwarded-For can be spoofed "+
					"and per-client rate limits bypassed; list only the reverse proxy's network")
			}
		}
	}
	return out
}

// maxSafeAITimeout is the longest AI_TIMEOUT_SECONDS that still answers before nginx's 120 s
// proxy_read_timeout on /api/v1/plans/ (the server's WriteTimeout is 130 s), with margin for the rest of the request.
const maxSafeAITimeout = 110 * time.Second

// aiWarnings returns startup warnings about the AI_* settings. They never contain the key or
// the base URL and never stop the server (an empty key simply disables AI).
func aiWarnings(cfg config.Config) []string {
	if !cfg.AIEnabled() {
		return []string{"AI_API_KEY is empty: AI is disabled. Quality notes are skipped, next plans copy the " +
			"previous targets, the copy message uses the built-in template and regenerating notes answers 503"}
	}
	var out []string
	if cfg.AITimeout > maxSafeAITimeout {
		out = append(out, "AI_TIMEOUT_SECONDS is above 110: nginx cuts /api/v1/plans/ at 120 s (proxy_read_timeout) "+
			"and the server's WriteTimeout is 130 s, so a slow provider would show counselors a 504 while the "+
			"backend keeps working; keep it at 110 or less")
	}
	if u, err := url.Parse(cfg.AIBaseURL); err == nil && u.Scheme == "http" {
		if host := u.Hostname(); host != "localhost" && !net.ParseIP(host).IsLoopback() { // not a local model server or test double
			out = append(out, "AI_BASE_URL uses unencrypted http to a non-local host: the API key and every prompt "+
				"cross the network in clear text; use https")
		}
	}
	return out
}
