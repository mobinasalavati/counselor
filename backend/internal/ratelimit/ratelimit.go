// Package ratelimit is a small in-memory sliding-window limiter for spec §7-5.
//
// Decision (Phase 3): in-memory rather than a database table. The system is a single
// backend process, the security-critical PIN lockout is persisted in PostgreSQL, and a
// restart merely resets a window. Memory is bounded: when maxKeys is reached, expired
// keys are swept and, if still full, a key below its limit is evicted to admit the new one;
// only when every key is blocked are new keys denied (fail closed).
package ratelimit

import (
	"sync"
	"time"
)

const (
	defaultMaxKeys = 100_000
	// maxSweepInterval caps how often a full sweep may run while the limiter is at its key
	// cap. Without it every request with a new key would cost O(maxKeys) under the lock.
	maxSweepInterval = time.Second
)

type Limiter struct {
	mu        sync.Mutex
	limit     int
	window    time.Duration
	maxKeys   int
	now       func() time.Time
	hits      map[string][]time.Time // per key, oldest first; at most limit entries
	lastSweep time.Time
}

type Option func(*Limiter)

// WithClock injects the time source (tests).
func WithClock(now func() time.Time) Option { return func(l *Limiter) { l.now = now } }

// WithMaxKeys bounds the number of distinct keys kept in memory.
func WithMaxKeys(n int) Option { return func(l *Limiter) { l.maxKeys = n } }

// New allows at most limit events per key inside any window-long period.
// A limit of zero or less denies every attempt.
func New(limit int, window time.Duration, opts ...Option) *Limiter {
	l := &Limiter{limit: limit, window: window, maxKeys: defaultMaxKeys, now: time.Now, hits: make(map[string][]time.Time)}
	for _, o := range opts {
		o(l)
	}
	return l
}

// Allow records an attempt for key and reports whether it is within the limit.
// When denied, retryAfter is how long until the oldest recorded attempt leaves the window.
// Denied attempts are not recorded, so a key's memory is bounded by the limit.
func (l *Limiter) Allow(key string) (ok bool, retryAfter time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.limit <= 0 {
		return false, l.window
	}

	now := l.now()
	cutoff := now.Add(-l.window)
	h := prune(l.hits[key], cutoff)

	if len(h) >= l.limit {
		l.hits[key] = h
		return false, h[0].Add(l.window).Sub(now)
	}
	if _, exists := l.hits[key]; !exists && len(l.hits) >= l.maxKeys {
		l.maybeSweep(now, cutoff)
		if len(l.hits) >= l.maxKeys {
			if ok, retry := l.makeRoom(now, cutoff); !ok {
				return false, retry
			}
		}
	}
	l.hits[key] = append(h, now)
	return true, 0
}

// Reset forgets key (used after a successful login).
func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.hits, key)
}

// prune drops attempts that are no longer inside the window.
func prune(h []time.Time, cutoff time.Time) []time.Time {
	i := 0
	for i < len(h) && !h[i].After(cutoff) {
		i++
	}
	return h[i:]
}

// evictScan bounds the work of makeRoom: map iteration order is random, so this samples
// the table instead of scanning all of it under the lock.
const evictScan = 128

// makeRoom frees one slot at the key cap by evicting a key that is below its limit: it is
// not blocking anyone, so dropping it only forgets a partial count. A key at its limit is
// never evicted, otherwise filling the table would hand blocked keys a fresh budget. When
// every sampled key is blocked it reports false (fail closed) with the time until the
// soonest sampled key leaves its window, which is when a slot can open up.
func (l *Limiter) makeRoom(now, cutoff time.Time) (bool, time.Duration) {
	soonest := l.window
	scanned := 0
	for k, h := range l.hits {
		h = prune(h, cutoff)
		if len(h) < l.limit {
			delete(l.hits, k)
			return true, 0
		}
		if d := h[0].Add(l.window).Sub(now); d < soonest {
			soonest = d
		}
		if scanned++; scanned >= evictScan {
			break
		}
	}
	return false, max(soonest, time.Millisecond)
}

// maybeSweep removes expired keys, but at most once per sweep interval.
func (l *Limiter) maybeSweep(now, cutoff time.Time) {
	interval := min(l.window, maxSweepInterval)
	if !l.lastSweep.IsZero() && !now.Before(l.lastSweep) && now.Sub(l.lastSweep) < interval {
		return
	}
	l.lastSweep = now
	for k, h := range l.hits {
		if len(prune(h, cutoff)) == 0 {
			delete(l.hits, k)
		}
	}
}
