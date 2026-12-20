package logger

import (
	"fmt"
	"time"

	"github.com/lazygo/pkg/ratelimit"
)

func newLimiter(config *LimitConfig) (*ratelimit.Limiter, error) {
	if config == nil {
		return nil, nil
	}
	interval, err := time.ParseDuration(config.Interval)
	if err != nil || interval <= 0 {
		return nil, fmt.Errorf("invalid limit interval %q", config.Interval)
	}
	idleTTL := 30 * time.Minute
	if config.IdleTTL != "" {
		idleTTL, err = time.ParseDuration(config.IdleTTL)
		if err != nil || idleTTL <= 0 {
			return nil, fmt.Errorf("invalid limit idle TTL %q", config.IdleTTL)
		}
	}
	if config.MaxKeys < 0 {
		return nil, fmt.Errorf("invalid limit max keys %d", config.MaxKeys)
	}
	return ratelimit.New(
		interval,
		ratelimit.WithIdleTTL(idleTTL),
		ratelimit.WithMaxKeys(config.MaxKeys),
	)
}
