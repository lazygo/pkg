package logger

import (
	"context"
	"fmt"
	"log/slog"
)

// LoggerContextKey identifies the ctx-scoped logger in Context values.
const LoggerContextKey LoggerCtxKey = "ctx_logger"

// LoggerFor returns the logger stored in ctx with a component attribute. It
// returns fallback unchanged when provided, otherwise it uses slog.Default with
// the component attribute.
func LoggerFor(ctx context.Context, fallback *slog.Logger, component string) *slog.Logger {
	if log, ok := ctx.Value(LoggerContextKey).(*slog.Logger); ok {
		return log.With("component", component)
	}
	if fallback != nil {
		return fallback
	}
	return slog.Default().With("component", component)
}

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
