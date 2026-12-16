package logger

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

type limitEntry struct {
	key        string
	allowedAt  time.Time
	lastSeen   time.Time
	suppressed uint64
}

type limitDecision struct {
	key                string
	reservedAt         time.Time
	previousAllowedAt  time.Time
	previousSuppressed uint64
	allowed            bool
}

// limiter keeps one suppression window per static message. The LRU bounds key
// memory and makes eviction constant-time; cleanup requires no key goroutines.
type limiter struct {
	mu          sync.Mutex
	interval    time.Duration
	idleTTL     time.Duration
	maxKeys     int
	entries     map[string]*list.Element
	lru         list.List
	nextCleanup time.Time
}

func newLimiter(config *LimitConfig) (*limiter, error) {
	if config == nil {
		return nil, nil
	}
	interval, err := time.ParseDuration(config.Interval)
	if err != nil || interval <= 0 {
		return nil, fmt.Errorf("invalid limit interval %q", config.Interval)
	}
	idleTTL := defaultIdleTTL
	if config.IdleTTL != "" {
		idleTTL, err = time.ParseDuration(config.IdleTTL)
		if err != nil || idleTTL <= 0 {
			return nil, fmt.Errorf("invalid limit idle TTL %q", config.IdleTTL)
		}
	}
	maxKeys := config.MaxKeys
	if maxKeys == 0 {
		maxKeys = defaultMaxKeys
	}
	if maxKeys < 0 {
		return nil, fmt.Errorf("invalid limit max keys %d", maxKeys)
	}
	return &limiter{
		interval:    interval,
		idleTTL:     idleTTL,
		maxKeys:     maxKeys,
		entries:     make(map[string]*list.Element),
		nextCleanup: time.Now().Add(time.Minute),
	}, nil
}

// allow reserves a window for an allowed record. A failed synchronous dispatch
// rolls the reservation back; denied records still increment suppressed_count.
func (l *limiter) allow(key string, now time.Time) (limitDecision, uint64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !now.Before(l.nextCleanup) {
		l.cleanupLocked(now)
	}

	decision := limitDecision{key: key, reservedAt: now}
	element, ok := l.entries[key]
	if !ok {
		l.evictLocked()
		entry := &limitEntry{key: key, allowedAt: now, lastSeen: now}
		l.entries[key] = l.lru.PushFront(entry)
		decision.allowed = true
		return decision, 0
	}

	entry := element.Value.(*limitEntry)
	entry.lastSeen = now
	l.lru.MoveToFront(element)
	if now.Sub(entry.allowedAt) < l.interval {
		entry.suppressed++
		return decision, 0
	}

	decision.allowed = true
	decision.previousAllowedAt = entry.allowedAt
	decision.previousSuppressed = entry.suppressed
	suppressed := entry.suppressed
	entry.allowedAt = now
	entry.suppressed = 0
	return decision, suppressed
}

func (l *limiter) rollback(decision limitDecision) {
	if !decision.allowed {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	element, ok := l.entries[decision.key]
	if !ok {
		return
	}
	entry := element.Value.(*limitEntry)
	if !entry.allowedAt.Equal(decision.reservedAt) {
		return
	}
	entry.allowedAt = decision.previousAllowedAt
	entry.suppressed += decision.previousSuppressed
}

func (l *limiter) cleanupLocked(now time.Time) {
	for element := l.lru.Back(); element != nil; element = l.lru.Back() {
		entry := element.Value.(*limitEntry)
		if now.Sub(entry.lastSeen) < l.idleTTL {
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

func (l *limiter) evictLocked() {
	if len(l.entries) < l.maxKeys {
		return
	}
	if oldest := l.lru.Back(); oldest != nil {
		l.removeLocked(oldest)
	}
}

func (l *limiter) removeLocked(element *list.Element) {
	entry := element.Value.(*limitEntry)
	delete(l.entries, entry.key)
	l.lru.Remove(element)
}
