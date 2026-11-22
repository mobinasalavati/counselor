package main

import (
	"testing"
	"time"
)

func TestShutdownTimeout(t *testing.T) {
	cases := []struct {
		name      string
		aiTimeout time.Duration
		want      time.Duration
	}{
		{"short AI timeout adds the margin", 1 * time.Second, 11 * time.Second},
		{"default AI timeout", 90 * time.Second, 100 * time.Second},
		{"exactly at the ceiling", 105 * time.Second, 115 * time.Second},
		{"above the ceiling is capped", 110 * time.Second, 115 * time.Second},
		{"the maximum configurable AI timeout is capped", 3600 * time.Second, 115 * time.Second},
		{"AI off (zero) still drains for the floor", 0, 10 * time.Second},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := shutdownTimeout(tc.aiTimeout); got != tc.want {
				t.Fatalf("shutdownTimeout(%v) = %v, want %v", tc.aiTimeout, got, tc.want)
			}
		})
	}
}
