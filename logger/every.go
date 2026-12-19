package logger

import (
	"log/slog"
	"sync"
	"time"
)

var everyLimiters = struct {
	sync.Mutex
	byInterval map[time.Duration]*limiter
}{byInterval: make(map[time.Duration]*limiter)}

// InfoEvery writes an Info record at most once per key and interval. Unlike
// backend limits, the key is explicit and does not need to match record.Message.
func InfoEvery(log *slog.Logger, key string, interval time.Duration, message string, args ...any) {
	if log == nil {
		log = slog.Default()
	}
	if interval <= 0 {
		log.Info(message, args...)
		return
	}
	decision, suppressed := limiterForInterval(interval).allow(key, time.Now())
	if !decision.allowed {
		return
	}
	if suppressed > 0 {
		args = append(append([]any{}, args...), "suppressed_count", suppressed)
	}
	log.Info(message, args...)
}

func limiterForInterval(interval time.Duration) *limiter {
	everyLimiters.Lock()
	defer everyLimiters.Unlock()
	if existing, ok := everyLimiters.byInterval[interval]; ok {
		return existing
	}
	created, err := newLimiter(&LimitConfig{Interval: interval.String()})
	if err != nil {
		panic(err)
	}
	everyLimiters.byInterval[interval] = created
	return created
}
