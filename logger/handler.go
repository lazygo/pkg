package logger

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/lazygo/pkg/ratelimit"
)

type LoggerCtxKey string

// Logger embeds the standard structured logger and implements io.Writer.
type Logger struct {
	*slog.Logger
	handler *routerHandler
	caller  bool
}

type route struct {
	name    string
	levels  map[slog.Level]struct{}
	limiter *ratelimit.Limiter
	handler slog.Handler
	backend Backend
}

type routerState struct {
	closed          atomic.Bool
	closeGate       chan struct{}
	resourcesClosed bool
	closeErr        error
}

// routerHandler fans a record out to matching backends. Limiting happens
// before serialization and enqueueing so suppressed records do not consume
// formatting CPU or asynchronous queue capacity.
type routerHandler struct {
	routes []route
	state  *routerState
}

func newLogger(config InstanceConfig) (*Logger, error) {
	if len(config.Backends) == 0 {
		return nil, fmt.Errorf("no backends configured")
	}

	state := &routerState{closeGate: make(chan struct{}, 1)}
	handler := &routerHandler{state: state}
	seen := make(map[string]struct{}, len(config.Backends))
	for _, backendConfig := range config.Backends {
		if backendConfig.Name == "" {
			handler.close(context.Background())
			return nil, fmt.Errorf("empty backend name")
		}
		if _, ok := seen[backendConfig.Name]; ok {
			handler.close(context.Background())
			return nil, fmt.Errorf("duplicate backend %q", backendConfig.Name)
		}
		seen[backendConfig.Name] = struct{}{}

		levels, err := parseLevels(backendConfig.Levels)
		if err != nil {
			handler.close(context.Background())
			return nil, fmt.Errorf("backend %q: %w", backendConfig.Name, err)
		}
		base, err := createBackend(backendConfig.Adapter, backendConfig.Option)
		if err != nil {
			handler.close(context.Background())
			return nil, fmt.Errorf("backend %q: %w", backendConfig.Name, err)
		}
		var output Backend = base
		if backendConfig.Async != nil {
			output, err = newAsyncBackend(base, backendConfig.Async)
			if err != nil {
				_ = base.Close(context.Background())
				handler.close(context.Background())
				return nil, fmt.Errorf("backend %q: %w", backendConfig.Name, err)
			}
		}
		limit, err := newLimiter(backendConfig.Limit)
		if err != nil {
			_ = output.Close(context.Background())
			handler.close(context.Background())
			return nil, fmt.Errorf("backend %q: %w", backendConfig.Name, err)
		}

		options := &slog.HandlerOptions{AddSource: config.Caller, Level: slog.LevelDebug}
		var recordHandler slog.Handler
		switch strings.ToLower(backendConfig.Format) {
		case "", "text":
			recordHandler = slog.NewTextHandler(output, options)
		case "json":
			recordHandler = slog.NewJSONHandler(output, options)
		default:
			_ = output.Close(context.Background())
			handler.close(context.Background())
			return nil, fmt.Errorf("backend %q: unsupported format %q", backendConfig.Name, backendConfig.Format)
		}
		handler.routes = append(handler.routes, route{
			name:    backendConfig.Name,
			levels:  levels,
			limiter: limit,
			handler: recordHandler,
			backend: output,
		})
	}

	return &Logger{
		Logger:  slog.New(handler),
		handler: handler,
		caller:  config.Caller,
	}, nil
}

func parseLevels(names []string) (map[slog.Level]struct{}, error) {
	if len(names) == 0 {
		return nil, nil
	}
	levels := make(map[slog.Level]struct{}, len(names))
	for _, name := range names {
		var level slog.Level
		switch strings.ToLower(name) {
		case "debug":
			level = slog.LevelDebug
		case "info":
			level = slog.LevelInfo
		case "warn":
			level = slog.LevelWarn
		case "error":
			level = slog.LevelError
		default:
			return nil, fmt.Errorf("unsupported level %q", name)
		}
		levels[level] = struct{}{}
	}
	return levels, nil
}

func (h *routerHandler) Enabled(ctx context.Context, level slog.Level) bool {
	// Enabled may be called more than once and must stay side-effect free;
	// limiter windows are therefore consulted only in Handle.
	if h.state.closed.Load() {
		return false
	}
	for _, route := range h.routes {
		if route.matches(level) && route.handler.Enabled(ctx, level) {
			return true
		}
	}
	return false
}

func (h *routerHandler) Handle(ctx context.Context, record slog.Record) error {
	if h.state.closed.Load() {
		return ErrClosed
	}
	var errs []error
	for _, route := range h.routes {
		if !route.matches(record.Level) || !route.handler.Enabled(ctx, record.Level) {
			continue
		}
		routeRecord := record
		var decision ratelimit.Decision
		if route.limiter != nil {
			decision = route.limiter.Allow(record.Message)
			if !decision.Allowed {
				continue
			}
			if decision.Suppressed > 0 {
				routeRecord = record.Clone()
				routeRecord.AddAttrs(slog.Uint64("suppressed_count", decision.Suppressed))
			}
		}
		if err := route.handler.Handle(ctx, routeRecord); err != nil {
			if route.limiter != nil {
				route.limiter.Rollback(decision)
			}
			errs = append(errs, fmt.Errorf("backend %q: %w", route.name, err))
		}
	}
	return errors.Join(errs...)
}

func (h *routerHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return h.with(func(handler slog.Handler) slog.Handler {
		return handler.WithAttrs(attrs)
	})
}

func (h *routerHandler) WithGroup(name string) slog.Handler {
	return h.with(func(handler slog.Handler) slog.Handler {
		return handler.WithGroup(name)
	})
}

// with clones only the handler chain. Route filters, limiters, and lifecycle
// state remain shared by loggers derived through With and WithGroup.
func (h *routerHandler) with(wrap func(slog.Handler) slog.Handler) slog.Handler {
	routes := make([]route, len(h.routes))
	for i, route := range h.routes {
		routes[i] = route
		routes[i].handler = wrap(route.handler)
	}
	return &routerHandler{routes: routes, state: h.state}
}

func (r route) matches(level slog.Level) bool {
	if r.levels == nil {
		return true
	}
	_, ok := r.levels[level]
	return ok
}

// Write writes an Info record after trimming one trailing line ending. It
// reports synchronous dispatch failures or asynchronous enqueue failures;
// successful asynchronous writes are only confirmed by Flush or Close.
func (l *Logger) Write(p []byte) (int, error) {
	originalLength := len(p)
	p = bytes.TrimSuffix(p, []byte("\n"))
	p = bytes.TrimSuffix(p, []byte("\r"))
	var pc uintptr
	if l.caller {
		var pcs [1]uintptr
		runtime.Callers(2, pcs[:])
		pc = pcs[0]
	}
	record := slog.NewRecord(time.Now(), slog.LevelInfo, string(p), pc)
	if err := l.handler.Handle(context.Background(), record); err != nil {
		return 0, err
	}
	return originalLength, nil
}

// Flush waits for prior asynchronous writes and flushes every backend.
func (l *Logger) Flush(ctx context.Context) error {
	var errs []error
	for _, route := range l.handler.routes {
		if err := route.backend.Flush(ctx); err != nil {
			errs = append(errs, fmt.Errorf("backend %q: %w", route.name, err))
		}
	}
	return errors.Join(errs...)
}

// Close stops accepting records, drains queues and closes every backend.
func (l *Logger) Close(ctx context.Context) error {
	return l.handler.close(ctx)
}

func (h *routerHandler) close(ctx context.Context) error {
	// Stop new records immediately, but serialize resource cleanup separately.
	// A failed or timed-out cleanup can therefore be retried by a later Close.
	h.state.closed.Store(true)
	select {
	case h.state.closeGate <- struct{}{}:
		defer func() { <-h.state.closeGate }()
	case <-ctx.Done():
		return ctx.Err()
	}
	if h.state.resourcesClosed {
		return h.state.closeErr
	}

	var errs []error
	for _, route := range h.routes {
		if err := route.backend.Close(ctx); err != nil {
			errs = append(errs, fmt.Errorf("backend %q: %w", route.name, err))
		}
	}
	h.state.closeErr = errors.Join(errs...)
	h.state.resourcesClosed = h.state.closeErr == nil
	return h.state.closeErr
}
