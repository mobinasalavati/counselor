package ratelimit_test

import (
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

func TestAllow_FailsClosedAtMaxKeysAndRecoversAfterSweep(t *testing.T) {
	c := newClock()
	l := ratelimit.New(5, time.Minute, ratelimit.WithClock(c.Now), ratelimit.WithMaxKeys(2))
	l.Allow("a")
	l.Allow("b")
	if ok, _ := l.Allow("c"); ok {
		t.Fatal("a new key beyond the cap must be denied")
	}
	if ok, _ := l.Allow("a"); !ok {
		t.Fatal("existing keys keep working at the cap")
	}
	c.Advance(2 * time.Minute) // everything has expired, the sweep frees the slots
	if ok, _ := l.Allow("c"); !ok {
		t.Fatal("expired keys should be swept to make room")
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
