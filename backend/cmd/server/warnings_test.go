package main

import (
	"strings"
	"testing"
	"time"

	"konkoor/internal/config"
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

func TestAIWarningsTimeout(t *testing.T) {
	cases := []struct {
		name    string
		timeout time.Duration
		want    bool
	}{
		{"the 90 s default is fine", 90 * time.Second, false},
		{"exactly 110 s is fine", 110 * time.Second, false},
		{"111 s warns", 111 * time.Second, true},
		{"an hour warns", time.Hour, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := aiWarnings(config.Config{AIBaseURL: "https://api.example.com/v1", AIAPIKey: "sk-secret-123", AITimeout: tc.timeout})
			if !tc.want {
				if len(got) != 0 {
					t.Fatalf("warnings = %v, want none", got)
				}
				return
			}
			if len(got) != 1 || !strings.Contains(got[0], "AI_TIMEOUT_SECONDS") || !strings.Contains(got[0], "504") {
				t.Fatalf("warnings = %v, want one about AI_TIMEOUT_SECONDS and the 504", got)
			}
			if strings.Contains(got[0], "sk-secret-123") {
				t.Errorf("warning leaks the key: %q", got[0])
			}
		})
	}
}

func TestAIWarnings(t *testing.T) {
	cases := []struct {
		name    string
		baseURL string
		key     string
		want    string // substring of the single expected warning; "" means none
	}{
		{"empty key warns", "https://api.example.com/v1", "", "AI_API_KEY is empty"},
		{"plain http to a remote host warns", "http://10.0.0.5/v1", "sk-secret-123", "unencrypted"},
		{"plain http to localhost is fine", "http://localhost:8081/v1", "sk-secret-123", ""},
		{"plain http to loopback ip is fine", "http://127.0.0.1:8081/v1", "sk-secret-123", ""},
		{"https is fine", "https://api.example.com/v1", "sk-secret-123", ""},
		{"no key and plain http only reports the key", "http://10.0.0.5/v1", "", "AI_API_KEY is empty"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := aiWarnings(config.Config{AIBaseURL: tc.baseURL, AIAPIKey: tc.key})
			if tc.want == "" {
				if len(got) != 0 {
					t.Fatalf("warnings = %v, want none", got)
				}
				return
			}
			if len(got) != 1 || !strings.Contains(got[0], tc.want) {
				t.Fatalf("warnings = %v, want one containing %q", got, tc.want)
			}
			for _, w := range got {
				if strings.Contains(w, tc.key) && tc.key != "" {
					t.Errorf("warning leaks the key: %q", w)
				}
			}
		})
	}
}
