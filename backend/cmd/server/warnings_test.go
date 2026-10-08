package main

import (
	"strings"
	"testing"
)

func TestProxyWarnings(t *testing.T) {
	cases := []struct {
		name    string
		proxies []string
		want    string // substring of the single expected warning; "" means none
	}{
		{"empty warns", nil, "TRUSTED_PROXIES is empty"},
		{"private range ok", []string{"172.16.0.0/12", "10.0.0.0/8"}, ""},
		{"single ip ok", []string{"10.1.2.3"}, ""},
		{"ipv4 trust-all", []string{"10.0.0.0/8", "0.0.0.0/0"}, "trusts every client"},
		{"ipv6 trust-all", []string{"::/0"}, "trusts every client"},
		{"/1 is not trust-all", []string{"0.0.0.0/1"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := proxyWarnings(tc.proxies)
			if tc.want == "" {
				if len(got) != 0 {
					t.Fatalf("warnings = %v, want none", got)
				}
				return
			}
			if len(got) != 1 || !strings.Contains(got[0], tc.want) {
				t.Fatalf("warnings = %v, want one containing %q", got, tc.want)
			}
		})
	}
}

func TestSessionPurgeIntervalIsPositive(t *testing.T) {
	// RunPurgeLoop silently disables itself for a non-positive interval.
	if sessionPurgeInterval <= 0 {
		t.Fatalf("sessionPurgeInterval = %v, must be positive", sessionPurgeInterval)
	}
}
