package main

import (
	"net"
	"time"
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
