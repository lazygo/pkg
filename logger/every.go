package logger

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

var everyLimiters = struct {
	sync.Mutex
	byInterval map[time.Duration]*limiter
}{byInterval: make(map[time.Duration]*limiter)}

// LogEvery writes a record at the requested level at most once per key and
// interval. The key is explicit and does not need to match record.Message.
func LogEvery(ctx context.Context, log *slog.Logger, level slog.Level, key string, interval time.Duration, message string, args ...any) {
	if log == nil {
		log = slog.Default()
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if interval <= 0 {
		log.Log(ctx, level, message, args...)
		return
	}
	decision, suppressed := limiterForInterval(interval).allow(key, time.Now())
	if !decision.allowed {
		return
	}
	if suppressed > 0 {
		args = append(append([]any{}, args...), "suppressed_count", suppressed)
	}
	log.Log(ctx, level, message, args...)
}

// InfoEvery writes an Info record at most once per key and interval. Unlike
// backend limits, the key is explicit and does not need to match record.Message.
func InfoEvery(log *slog.Logger, key string, interval time.Duration, message string, args ...any) {
	LogEvery(context.Background(), log, slog.LevelInfo, key, interval, message, args...)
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
