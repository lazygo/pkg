package logger

import (
	"context"
	"fmt"
	"log/slog"
)

// Printf returns a printf-style logging function that uses context.Background.
func Printf(log *slog.Logger, level slog.Level) func(string, ...any) {
	return PrintfContext(context.Background(), log, level)
}

// PrintfContext returns a printf-style logging function that uses ctx.
func PrintfContext(ctx context.Context, log *slog.Logger, level slog.Level) func(string, ...any) {
	return func(format string, args ...any) {
		log.Log(ctx, level, fmt.Sprintf(format, args...))
	}
}
