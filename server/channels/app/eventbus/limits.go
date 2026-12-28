// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package eventbus

import (
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
)

const (
	DefaultMaxDepth        = 8
	DefaultTraceEmitBudget = 256
	DefaultTokenCallLimit  = 1000
	DefaultTokenTTL        = 7 * 24 * time.Hour
	DefaultRootRate        = model.PluginSettingsDefaultEventBusRootRate
	DefaultRootBurst       = model.PluginSettingsDefaultEventBusRootBurst

	DefaultMaxQueueSize    = model.PluginSettingsDefaultEventBusMaxQueueSize
	DefaultMaxWorkers      = model.PluginSettingsDefaultEventBusMaxWorkers
	DefaultMaxQueueBytes   = 16 << 20
	DefaultDeliveryTimeout = 30 * time.Second
	DefaultMaxStuckCalls   = 2

	// DefaultActionTimeout is shorter than DefaultDeliveryTimeout, so a caller that waits on a
	// hung action from OnEvent still returns before its own delivery times out.
	DefaultActionTimeout       = 20 * time.Second
	DefaultMaxStuckActionCalls = 4

	// maxTrackedKeys caps the keys each counter remembers. When every key is live, the least
	// charged are forgotten first, so a key that spent its limit is the last to start over.
	maxTrackedKeys = 100_000
)

// Limits are the loop and delivery limits. A zero field takes its default.
type Limits struct {
	// MaxDepth is the number of hops; an emit that would create this hop is refused.
	MaxDepth int
	// TraceEmitBudget is the number of emits one trace may make, shared by every branch.
	TraceEmitBudget int
	// TokenCallLimit is the number of action calls one delivery token may make.
	TokenCallLimit int
	TokenTTL       time.Duration

	// MaxQueueBytes caps the encoded payload bytes pending in one subscriber's queue.
	MaxQueueBytes int64
	// DeliveryTimeout is how long a worker waits for OnEvent before moving on.
	DeliveryTimeout time.Duration
	// MaxStuckCalls is how many OnEvent calls per worker may be past their timeout before the
	// subscriber's workers stop taking deliveries.
	MaxStuckCalls int
	// ActionTimeout is how long ExecuteAction waits for OnActionCall when the action doesn't set
	// its own timeout.
	ActionTimeout time.Duration
	// MaxStuckActionCalls is how many OnActionCall calls to one target may be past their timeout
	// before further calls to it are refused.
	MaxStuckActionCalls int
}

// Settings are the limits an admin can change while the server runs. A zero field takes its
// default.
type Settings struct {
	// MaxQueueSize and MaxWorkers cap what a subscriber may request in its SubscriptionOptions.
	MaxQueueSize int
	MaxWorkers   int
	// RootRate and RootBurst limit how fast one plugin may start traces, by emitting or calling
	// an action without a cause.
	RootRate  float64
	RootBurst int
}

func (s Settings) withDefaults() Settings {
	if s.MaxQueueSize <= 0 {
		s.MaxQueueSize = DefaultMaxQueueSize
	}
	if s.MaxWorkers <= 0 {
		s.MaxWorkers = DefaultMaxWorkers
	}
	if s.RootRate <= 0 {
		s.RootRate = DefaultRootRate
	}
	if s.RootBurst <= 0 {
		s.RootBurst = DefaultRootBurst
	}
	return s
}

func (l Limits) withDefaults() Limits {
	if l.MaxDepth <= 0 {
		l.MaxDepth = DefaultMaxDepth
	}
	if l.TraceEmitBudget <= 0 {
		l.TraceEmitBudget = DefaultTraceEmitBudget
	}
	if l.TokenCallLimit <= 0 {
		l.TokenCallLimit = DefaultTokenCallLimit
	}
	if l.TokenTTL <= 0 {
		l.TokenTTL = DefaultTokenTTL
	}
	if l.MaxQueueBytes <= 0 {
		l.MaxQueueBytes = DefaultMaxQueueBytes
	}
	if l.DeliveryTimeout <= 0 {
		l.DeliveryTimeout = DefaultDeliveryTimeout
	}
	if l.MaxStuckCalls <= 0 {
		l.MaxStuckCalls = DefaultMaxStuckCalls
	}
	if l.ActionTimeout <= 0 {
		l.ActionTimeout = DefaultActionTimeout
	}
	if l.MaxStuckActionCalls <= 0 {
		l.MaxStuckActionCalls = DefaultMaxStuckActionCalls
	}
	return l
}

type countEntry struct {
	n       int
	expires time.Time
}

// expiringCounter counts charges per key until the key expires.
type expiringCounter struct {
	mu      sync.Mutex
	now     func() time.Time
	maxKeys int
	entries map[string]*countEntry
}

func newExpiringCounter(now func() time.Time) *expiringCounter {
	return &expiringCounter{now: now, maxKeys: maxTrackedKeys, entries: map[string]*countEntry{}}
}

// charge adds one to key's count and reports whether it stays within limit. A refused charge
// does not count.
func (c *expiringCounter) charge(key string, limit int, ttl time.Duration) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := c.now()
	entry := c.entries[key]
	if entry != nil && !now.Before(entry.expires) {
		delete(c.entries, key)
		entry = nil
	}
	if entry == nil {
		if len(c.entries) >= c.maxKeys {
			c.makeRoom(now)
		}
		entry = &countEntry{expires: now.Add(ttl)}
		c.entries[key] = entry
	}
	if entry.n >= limit {
		return false
	}
	entry.n++
	return true
}

// makeRoom drops expired keys. If none have expired, it drops the least charged hundredth of the
// keys, so the scan isn't repeated on every new key. The caller must hold the lock.
func (c *expiringCounter) makeRoom(now time.Time) {
	for key, entry := range c.entries {
		if !now.Before(entry.expires) {
			delete(c.entries, key)
		}
	}
	if len(c.entries) < c.maxKeys {
		return
	}

	evict := max(1, c.maxKeys/100)
	countsAt := map[int]int{}
	for _, entry := range c.entries {
		countsAt[entry.n]++
	}
	counts := slices.Sorted(maps.Keys(countsAt))
	// Every key charged below threshold goes, and as many at threshold as are still needed.
	threshold, below := counts[len(counts)-1], 0
	for _, n := range counts {
		if below+countsAt[n] >= evict {
			threshold = n
			break
		}
		below += countsAt[n]
	}
	atThreshold := evict - below
	for key, entry := range c.entries {
		switch {
		case entry.n < threshold:
			delete(c.entries, key)
		case entry.n == threshold && atThreshold > 0:
			delete(c.entries, key)
			atThreshold--
		}
	}
}

type bucket struct {
	tokens float64
	last   time.Time
}

// rootLimiter is a token bucket per plugin. The rate and burst are passed on each call, so a
// change to the settings applies at once.
type rootLimiter struct {
	mu      sync.Mutex
	now     func() time.Time
	buckets map[string]*bucket
}

func newRootLimiter(now func() time.Time) *rootLimiter {
	return &rootLimiter{now: now, buckets: map[string]*bucket{}}
}

func (l *rootLimiter) allow(publisher string, rate float64, burst int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	b := l.buckets[publisher]
	if b == nil {
		b = &bucket{tokens: float64(burst), last: now}
		l.buckets[publisher] = b
	}
	b.tokens = min(float64(burst), b.tokens+now.Sub(b.last).Seconds()*rate)
	b.last = now
	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

func (l *rootLimiter) drop(publisher string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.buckets, publisher)
}

// keyCounter counts calls in progress per key. A key is forgotten when its count drops to zero.
type keyCounter struct {
	mu     sync.Mutex
	counts map[string]int
	// report, if set, gets each new count under the lock, so reports arrive in order.
	report func(key string, count int)
}

func newKeyCounter(report func(key string, count int)) *keyCounter {
	return &keyCounter{counts: map[string]int{}, report: report}
}

func (c *keyCounter) add(key string, delta int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := max(c.counts[key]+delta, 0)
	if n > 0 {
		c.counts[key] = n
	} else {
		delete(c.counts, key)
	}
	if c.report != nil {
		c.report(key, n)
	}
}

// snapshot returns the keys with a count above zero.
func (c *keyCounter) snapshot() map[string]int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return maps.Clone(c.counts)
}

func (c *keyCounter) count(key string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.counts[key]
}
