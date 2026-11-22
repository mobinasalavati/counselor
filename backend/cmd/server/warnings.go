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

// aiWarnings returns startup warnings about the AI_* settings. They never contain the key or
// the base URL and never stop the server (an empty key simply disables AI).
func aiWarnings(cfg config.Config) []string {
	if !cfg.AIEnabled() {
		return []string{"AI_API_KEY is empty: AI is disabled. Quality notes are skipped, next plans copy the " +
			"previous targets, the copy message uses the built-in template and regenerating notes answers 503"}
	}
	u, err := url.Parse(cfg.AIBaseURL)
	if err != nil || u.Scheme != "http" {
		return nil
	}
	if host := u.Hostname(); host == "localhost" || net.ParseIP(host).IsLoopback() {
		return nil // a local model server or test double
	}
	return []string{"AI_BASE_URL uses unencrypted http to a non-local host: the API key and every prompt " +
		"cross the network in clear text; use https"}
}
