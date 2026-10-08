package ratelimit_test

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"konkoor/internal/ratelimit"
)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func newClock() *clock { return &clock{t: time.Date(2026, 10, 8, 9, 0, 0, 0, time.UTC)} }

func TestAllow_DeniesAfterLimitWithRetryAfter(t *testing.T) {
	c := newClock()
	l := ratelimit.New(3, time.Minute, ratelimit.WithClock(c.Now))
	for i := 0; i < 3; i++ {
		if ok, _ := l.Allow("k"); !ok {
			t.Fatalf("attempt %d should be allowed", i+1)
		}
		c.Advance(10 * time.Second)
	}
	ok, retry := l.Allow("k") // first hit was 30s ago, so it expires in 30s
	if ok {
		t.Fatal("4th attempt should be denied")
	}
	if retry != 30*time.Second {
		t.Errorf("retryAfter = %v, want 30s", retry)
	}
}

func TestAllow_WindowSlides(t *testing.T) {
	c := newClock()
	l := ratelimit.New(2, time.Minute, ratelimit.WithClock(c.Now))
	l.Allow("k")
	l.Allow("k")
	if ok, _ := l.Allow("k"); ok {
		t.Fatal("should be denied inside the window")
	}
	c.Advance(61 * time.Second)
	if ok, _ := l.Allow("k"); !ok {
		t.Fatal("should be allowed once the window has passed")
	}
}

func TestAllow_KeysAreIndependent(t *testing.T) {
	l := ratelimit.New(1, time.Minute, ratelimit.WithClock(newClock().Now))
	if ok, _ := l.Allow("a"); !ok {
		t.Fatal("a first")
	}
	if ok, _ := l.Allow("b"); !ok {
		t.Fatal("b is a different key")
	}
	if ok, _ := l.Allow("a"); ok {
		t.Fatal("a second should be denied")
	}
}

func TestReset_ClearsKey(t *testing.T) {
	l := ratelimit.New(1, time.Minute, ratelimit.WithClock(newClock().Now))
	l.Allow("k")
	l.Reset("k")
	if ok, _ := l.Allow("k"); !ok {
		t.Fatal("Reset should clear the counter")
	}
}

// When every key is blocked (at its limit) a new key must be denied: fail closed.
func TestAllow_FailsClosedWhenEveryKeyIsAtItsLimit(t *testing.T) {
	c := newClock()
	l := ratelimit.New(1, time.Minute, ratelimit.WithClock(c.Now), ratelimit.WithMaxKeys(2))
	l.Allow("a")
	c.Advance(10 * time.Second)
	l.Allow("b")
	ok, retry := l.Allow("c")
	if ok {
		t.Fatal("a new key must be denied while every stored key is at its limit")
	}
	// "a" is the first to leave the window, 50s from now; a window-long answer would mislead.
	if retry != 50*time.Second {
		t.Errorf("retryAfter = %v, want 50s (soonest slot to free up)", retry)
	}
	if ok, _ := l.Allow("a"); ok {
		t.Fatal("a is at its limit and must stay blocked")
	}
	c.Advance(2 * time.Minute) // everything has expired, the sweep frees the slots
	if ok, _ := l.Allow("c"); !ok {
		t.Fatal("expired keys should be swept to make room")
	}
}

// Keys that are not blocking anyone (below their limit) are evicted to admit a new key, so
// attacker-chosen keys cannot lock real users out by filling the table.
func TestAllow_EvictsNonBlockingKeyAtCap(t *testing.T) {
	c := newClock()
	const maxKeys = 50
	l := ratelimit.New(3, time.Hour, ratelimit.WithClock(c.Now), ratelimit.WithMaxKeys(maxKeys))
	for i := 0; i < maxKeys; i++ {
		if ok, _ := l.Allow(fmt.Sprintf("junk-%d", i)); !ok {
			t.Fatalf("junk key %d should be admitted", i)
		}
	}
	for i := 0; i < 20; i++ {
		if ok, _ := l.Allow(fmt.Sprintf("real-%d", i)); !ok {
			t.Fatalf("new key %d must still be admitted by evicting a 1-hit key", i)
		}
	}
}

// Eviction pressure must never free a blocked key.
func TestAllow_BlockedKeySurvivesEvictionPressure(t *testing.T) {
	c := newClock()
	const maxKeys = 50
	l := ratelimit.New(2, time.Hour, ratelimit.WithClock(c.Now), ratelimit.WithMaxKeys(maxKeys))
	l.Allow("victim")
	l.Allow("victim") // now at its limit
	for i := 0; i < 5*maxKeys; i++ {
		l.Allow(fmt.Sprintf("junk-%d", i))
	}
	if ok, _ := l.Allow("victim"); ok {
		t.Fatal("a key at its limit was evicted and got a fresh budget")
	}
}

func TestAllow_ConcurrentCallsNeverExceedLimit(t *testing.T) {
	l := ratelimit.New(10, time.Minute, ratelimit.WithClock(newClock().Now))
	var allowed atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ok, _ := l.Allow("k"); ok {
				allowed.Add(1)
			}
		}()
	}
	wg.Wait()
	if allowed.Load() != 10 {
		t.Fatalf("allowed = %d, want exactly 10", allowed.Load())
	}
}

// A misconfigured limit (zero or negative) must deny everything, not panic.
func TestAllow_NonPositiveLimitDeniesWithoutPanic(t *testing.T) {
	for _, limit := range []int{0, -1} {
		l := ratelimit.New(limit, time.Minute, ratelimit.WithClock(newClock().Now))
		ok, retry := l.Allow("k")
		if ok {
			t.Errorf("limit %d: should deny", limit)
		}
		if retry <= 0 {
			t.Errorf("limit %d: retryAfter = %v, want > 0", limit, retry)
		}
	}
}

// Denied attempts are not recorded, so a hammered key cannot grow past the limit
// and the window keeps sliding from the allowed attempts only.
func TestAllow_DeniedAttemptsDoNotExtendTheWindow(t *testing.T) {
	c := newClock()
	l := ratelimit.New(1, time.Minute, ratelimit.WithClock(c.Now))
	l.Allow("k")
	for i := 0; i < 50; i++ {
		c.Advance(time.Second)
		if ok, _ := l.Allow("k"); ok {
			t.Fatal("should be denied inside the window")
		}
	}
	c.Advance(11 * time.Second) // 61s after the only recorded hit
	if ok, _ := l.Allow("k"); !ok {
		t.Fatal("denied attempts must not have extended the window")
	}
}
