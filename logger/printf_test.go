package logger

import (
	"context"
	"log/slog"
	"testing"
)

type printfHandler struct {
	ctx    context.Context
	record slog.Record
}

func (h *printfHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h *printfHandler) Handle(ctx context.Context, record slog.Record) error {
	h.ctx = ctx
	h.record = record
	return nil
}
func (h *printfHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *printfHandler) WithGroup(string) slog.Handler      { return h }

func TestPrintfFormatsMessage(t *testing.T) {
	handler := new(printfHandler)
	log := slog.New(handler)
	printf := Printf(log, slog.LevelInfo)
	printf("user %s logged in %d times", "Ada", 2)

	if handler.record.Message != "user Ada logged in 2 times" {
		t.Fatalf("message = %q", handler.record.Message)
	}
	if handler.record.Level != slog.LevelInfo {
		t.Fatalf("level = %v, want INFO", handler.record.Level)
	}
	if handler.ctx == nil {
		t.Fatal("background context was not supplied")
	}
}

func TestPrintfContextUsesProvidedContext(t *testing.T) {
	type contextKey struct{}
	ctx := context.WithValue(context.Background(), contextKey{}, "request-42")
	handler := new(printfHandler)
	log := slog.New(handler)
	printf := PrintfContext(ctx, log, slog.LevelError)
	printf("request failed: %s", "timeout")

	if got := handler.ctx.Value(contextKey{}); got != "request-42" {
		t.Fatalf("context value = %v, want request-42", got)
	}
	if handler.record.Message != "request failed: timeout" {
		t.Fatalf("message = %q", handler.record.Message)
	}
	if handler.record.Level != slog.LevelError {
		t.Fatalf("level = %v, want ERROR", handler.record.Level)
	}
}
