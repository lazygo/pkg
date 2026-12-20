// Package ratelimit provides per-key fixed-window suppression and throttled
// asynchronous execution.
package ratelimit

import (
	"container/list"
	"fmt"
	"sync"
	"time"
)

const (
	defaultIdleTTL = 30 * time.Minute
	defaultMaxKeys = 10000
)

type config struct {
	idleTTL time.Duration
	maxKeys int
}

// Option configures a Limiter.
type Option func(*config)

// WithIdleTTL sets how long an unused key is retained. The TTL must be positive.
func WithIdleTTL(ttl time.Duration) Option {
	return func(config *config) {
		config.idleTTL = ttl
	}
}

// WithMaxKeys bounds the number of retained keys using LRU eviction. Zero uses
// the default of 10000.
func WithMaxKeys(maxKeys int) Option {
	return func(config *config) {
		config.maxKeys = maxKeys
	}
}

// Decision describes the result of Allow. Suppressed is the number of rejected
// attempts since the previously allowed attempt for the same key.
type Decision struct {
	Allowed    bool
	Suppressed uint64

	key                string
	reservedAt         time.Time
	previousAllowedAt  time.Time
	previousSuppressed uint64
}

type entry struct {
	key        string
	allowedAt  time.Time
	lastSeen   time.Time
	suppressed uint64
}

// Limiter keeps one suppression window per key. The LRU bounds key memory and
// makes eviction constant-time; cleanup requires no per-key goroutines.
type Limiter struct {
	mu          sync.Mutex
	interval    time.Duration
	idleTTL     time.Duration
	maxKeys     int
	entries     map[string]*list.Element
	lru         list.List
	nextCleanup time.Time
}

// New creates a Limiter with a positive fixed-window interval.
func New(interval time.Duration, options ...Option) (*Limiter, error) {
	if interval <= 0 {
		return nil, fmt.Errorf("ratelimit: interval must be positive")
	}
	config := config{idleTTL: defaultIdleTTL, maxKeys: defaultMaxKeys}
	for _, option := range options {
		option(&config)
	}
	if config.idleTTL <= 0 {
		return nil, fmt.Errorf("ratelimit: idle TTL must be positive")
	}
	if config.maxKeys < 0 {
		return nil, fmt.Errorf("ratelimit: max keys cannot be negative")
	}
	if config.maxKeys == 0 {
		config.maxKeys = defaultMaxKeys
	}
	return &Limiter{
		interval:    interval,
		idleTTL:     config.idleTTL,
		maxKeys:     config.maxKeys,
		entries:     make(map[string]*list.Element),
		nextCleanup: time.Now().Add(time.Minute),
	}, nil
}

// Allow reserves a window for an allowed attempt. A failed operation can roll
// back its reservation; denied attempts still increment the suppression count.
func (l *Limiter) Allow(key string) Decision {
	return l.allowAt(key, time.Now())
}

func (l *Limiter) allowAt(key string, now time.Time) Decision {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !now.Before(l.nextCleanup) {
		l.cleanupLocked(now)
	}

	decision := Decision{key: key, reservedAt: now}
	element, ok := l.entries[key]
	if !ok {
		l.evictLocked()
		item := &entry{key: key, allowedAt: now, lastSeen: now}
		l.entries[key] = l.lru.PushFront(item)
		decision.Allowed = true
		return decision
	}

	item := element.Value.(*entry)
	item.lastSeen = now
	l.lru.MoveToFront(element)
	if now.Sub(item.allowedAt) < l.interval {
		item.suppressed++
		return decision
	}

	decision.Allowed = true
	decision.Suppressed = item.suppressed
	decision.previousAllowedAt = item.allowedAt
	decision.previousSuppressed = item.suppressed
	item.allowedAt = now
	item.suppressed = 0
	return decision
}

// Rollback restores an allowed decision's reservation when its operation fails.
// It is safe to call with a denied, stale, or already superseded decision.
func (l *Limiter) Rollback(decision Decision) {
	if !decision.Allowed {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	element, ok := l.entries[decision.key]
	if !ok {
		return
	}
	item := element.Value.(*entry)
	if !item.allowedAt.Equal(decision.reservedAt) {
		return
	}
	item.allowedAt = decision.previousAllowedAt
	item.suppressed += decision.previousSuppressed
}

func (l *Limiter) cleanupLocked(now time.Time) {
	for element := l.lru.Back(); element != nil; element = l.lru.Back() {
		item := element.Value.(*entry)
		if now.Sub(item.lastSeen) < l.idleTTL {
			break
		}
		l.removeLocked(element)
	}
	cleanupInterval := time.Minute
	if l.idleTTL < cleanupInterval {
		cleanupInterval = l.idleTTL
	}
	l.nextCleanup = now.Add(cleanupInterval)
}

func (l *Limiter) evictLocked() {
	if len(l.entries) < l.maxKeys {
		return
	}
	if oldest := l.lru.Back(); oldest != nil {
		l.removeLocked(oldest)
	}
}

func (l *Limiter) removeLocked(element *list.Element) {
	item := element.Value.(*entry)
	delete(l.entries, item.key)
	l.lru.Remove(element)
}
