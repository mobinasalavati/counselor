package ratelimit

import (
	"testing"
	"time"
)

// At the key cap every new key would otherwise trigger an O(maxKeys) sweep under the
// mutex, which an attacker can use to burn CPU. Sweeps must be throttled.
func TestAllow_SweepIsThrottledWhenFull(t *testing.T) {
	now := time.Date(2026, 10, 8, 9, 0, 0, 0, time.UTC)
	l := New(1, time.Minute, WithClock(func() time.Time { return now }), WithMaxKeys(1))
	l.Allow("a") // limit 1: a is now blocked, so it cannot be evicted for b

	if ok, _ := l.Allow("b"); ok {
		t.Fatal("b must be denied at the cap")
	}
	first := l.lastSweep
	if first.IsZero() {
		t.Fatal("the first denial at the cap should sweep")
	}

	now = now.Add(100 * time.Millisecond)
	if ok, _ := l.Allow("c"); ok {
		t.Fatal("c must be denied at the cap")
	}
	if !l.lastSweep.Equal(first) {
		t.Errorf("a second sweep ran %v after the first; sweeps must be throttled", now.Sub(first))
	}
}
