package logger

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"
)

type memoryBackend struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (b *memoryBackend) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.Write(p)
}

func (b *memoryBackend) Flush(ctx context.Context) error { return ctx.Err() }
func (b *memoryBackend) Close(ctx context.Context) error { return ctx.Err() }
func (b *memoryBackend) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.String()
}

var testBackends sync.Map

func init() {
	if err := Register("test-memory", func(option map[string]string) (Backend, error) {
		backend := new(memoryBackend)
		testBackends.Store(option["id"], backend)
		return backend, nil
	}); err != nil {
		panic(err)
	}
	if err := Register("test-nil", func(map[string]string) (Backend, error) {
		return nil, nil
	}); err != nil {
		panic(err)
	}
	if err := Register("test-typed-nil", func(map[string]string) (Backend, error) {
		var backend *memoryBackend
		return backend, nil
	}); err != nil {
		panic(err)
	}
}

func memoryOutput(t *testing.T, name string) string {
	t.Helper()
	value, ok := testBackends.Load(name)
	if !ok {
		t.Fatalf("backend %q not found", name)
	}
	return value.(*memoryBackend).String()
}

func decodeRecords(t *testing.T, output string) []map[string]any {
	t.Helper()
	var records []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
		if line == "" {
			continue
		}
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("decode log record: %v", err)
		}
		records = append(records, record)
	}
	return records
}

func TestLevelRoutingAndWrite(t *testing.T) {
	log, err := newLogger(InstanceConfig{
		Name:   "test",
		Caller: true,
		Backends: []BackendConfig{
			{Name: "app", Adapter: "test-memory", Format: "json", Levels: []string{"debug", "info"}, Option: map[string]string{"id": "routing-app"}},
			{Name: "errors", Adapter: "test-memory", Format: "json", Levels: []string{"warn", "error"}, Option: map[string]string{"id": "routing-errors"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	log.Debug("debug message", "key", "value")
	log.With("request_id", "r1").Info("info message")
	log.Warn("warn message")
	log.Error("error message")
	if n, err := log.Write([]byte("raw message\n")); err != nil || n != len("raw message\n") {
		t.Fatalf("Write() = %d, %v", n, err)
	}
	if err := log.Close(context.Background()); err != nil {
		t.Fatal(err)
	}

	appRecords := decodeRecords(t, memoryOutput(t, "routing-app"))
	if len(appRecords) != 3 {
		t.Fatalf("app record count = %d, want 3; output:\n%s", len(appRecords), memoryOutput(t, "routing-app"))
	}
	if appRecords[1]["request_id"] != "r1" {
		t.Fatalf("request_id = %v", appRecords[1]["request_id"])
	}
	if appRecords[2]["msg"] != "raw message" {
		t.Fatalf("raw message = %v", appRecords[2]["msg"])
	}
	if _, ok := appRecords[0]["source"]; !ok {
		t.Fatal("source is missing")
	}
	errorRecords := decodeRecords(t, memoryOutput(t, "routing-errors"))
	if len(errorRecords) != 2 {
		t.Fatalf("error record count = %d, want 2", len(errorRecords))
	}
}

func TestLimitSuppressesRepeatedMessages(t *testing.T) {
	log, err := newLogger(InstanceConfig{
		Name: "test",
		Backends: []BackendConfig{{
			Name: "limited", Adapter: "test-memory", Format: "json",
			Option: map[string]string{"id": "limited"},
			Limit:  &LimitConfig{Interval: "1h"},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	log.Info("repeated", "value", 1)
	log.Info("repeated", "value", 2)
	log.Info("different")
	limit := log.handler.routes[0].limiter
	limit.mu.Lock()
	limit.entries["repeated"].Value.(*limitEntry).allowedAt = time.Now().Add(-2 * time.Hour)
	limit.mu.Unlock()
	log.Info("repeated", "value", 3)
	if err := log.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	records := decodeRecords(t, memoryOutput(t, "limited"))
	if len(records) != 3 {
		t.Fatalf("record count = %d, want 3", len(records))
	}
	if records[0]["value"] != float64(1) {
		t.Fatalf("first value = %v", records[0]["value"])
	}
	if records[2]["suppressed_count"] != float64(1) {
		t.Fatalf("suppressed_count = %v", records[2]["suppressed_count"])
	}
}

func TestLimiterSuppressedCount(t *testing.T) {
	limit, err := newLimiter(&LimitConfig{Interval: "1m"})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if decision, _ := limit.allow("key", now); !decision.allowed {
		t.Fatal("first record was suppressed")
	}
	for i := 0; i < 3; i++ {
		if decision, _ := limit.allow("key", now.Add(time.Second)); decision.allowed {
			t.Fatal("repeated record was allowed")
		}
	}
	decision, suppressed := limit.allow("key", now.Add(time.Minute))
	if !decision.allowed || suppressed != 3 {
		t.Fatalf("allow after interval = %v, %d; want true, 3", decision.allowed, suppressed)
	}
}

func TestAsyncWriteCopiesInputAndCloses(t *testing.T) {
	log, err := newLogger(InstanceConfig{
		Name: "test",
		Backends: []BackendConfig{{
			Name: "async", Adapter: "test-memory", Format: "json",
			Option: map[string]string{"id": "async"},
			Async:  &AsyncConfig{QueueSize: 8},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	input := []byte("before")
	if _, err := log.Write(input); err != nil {
		t.Fatal(err)
	}
	copy(input, "after!")
	if err := log.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	records := decodeRecords(t, memoryOutput(t, "async"))
	if len(records) != 1 || records[0]["msg"] != "before" {
		t.Fatalf("records = %#v", records)
	}
	if _, err := log.Write([]byte("closed")); !errors.Is(err, ErrClosed) {
		t.Fatalf("write after close error = %v", err)
	}
	if err := log.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
}

type failingBackend struct{}

func (failingBackend) Write([]byte) (int, error)   { return 0, errors.New("write failed") }
func (failingBackend) Flush(context.Context) error { return nil }
func (failingBackend) Close(context.Context) error { return nil }

func TestAsyncCloseReportsWriteError(t *testing.T) {
	backend, err := newAsyncBackend(failingBackend{}, &AsyncConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := backend.Write([]byte("record")); err != nil {
		t.Fatal(err)
	}
	if err := backend.Close(context.Background()); err == nil || !strings.Contains(err.Error(), "write failed") {
		t.Fatalf("close error = %v", err)
	}
}

func TestStandardLevelsOnly(t *testing.T) {
	_, err := newLogger(InstanceConfig{
		Name: "test",
		Backends: []BackendConfig{{
			Name: "invalid", Adapter: "test-memory", Levels: []string{"notice"},
			Option: map[string]string{"id": fmt.Sprintf("invalid-%p", t)},
		}},
	})
	if err == nil {
		t.Fatal("notice level was accepted")
	}
}

func TestConcurrentClose(t *testing.T) {
	log, err := newLogger(InstanceConfig{
		Name: "test",
		Backends: []BackendConfig{{
			Name: "async-close", Adapter: "test-memory", Format: "json",
			Option: map[string]string{"id": "async-close"},
			Async:  &AsyncConfig{QueueSize: 16},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 100; i++ {
		log.Info("message", "index", i)
	}

	const closers = 8
	errs := make(chan error, closers)
	var wg sync.WaitGroup
	for i := 0; i < closers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- log.Close(context.Background())
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if records := decodeRecords(t, memoryOutput(t, "async-close")); len(records) != 100 {
		t.Fatalf("record count = %d, want 100", len(records))
	}
}

func TestNilBackendRejected(t *testing.T) {
	for _, adapter := range []string{"test-nil", "test-typed-nil"} {
		log, err := newLogger(InstanceConfig{
			Name:     "test",
			Backends: []BackendConfig{{Name: "nil", Adapter: adapter}},
		})
		if err == nil {
			t.Errorf("%s returned a nil backend without an error", adapter)
		}
		if log != nil {
			t.Errorf("%s returned a logger after initialization failed", adapter)
		}
	}
}

func testLoggerForBackend(backend Backend, limit *limiter) *Logger {
	state := &routerState{closeGate: make(chan struct{}, 1)}
	handler := &routerHandler{state: state, routes: []route{{
		name:    "test",
		limiter: limit,
		handler: slog.NewTextHandler(backend, nil),
		backend: backend,
	}}}
	return &Logger{Logger: slog.New(handler), handler: handler}
}

type countingFailBackend struct {
	writes int
}

func (b *countingFailBackend) Write([]byte) (int, error) {
	b.writes++
	return 0, errors.New("write failed")
}
func (b *countingFailBackend) Flush(context.Context) error { return nil }
func (b *countingFailBackend) Close(context.Context) error { return nil }

func TestLimitRollsBackFailedDispatch(t *testing.T) {
	limit, err := newLimiter(&LimitConfig{Interval: "1h"})
	if err != nil {
		t.Fatal(err)
	}
	backend := new(countingFailBackend)
	log := testLoggerForBackend(backend, limit)
	for i := 0; i < 2; i++ {
		if _, err := log.Write([]byte("repeated")); err == nil {
			t.Fatal("Write succeeded with a failing backend")
		}
	}
	if backend.writes != 2 {
		t.Fatalf("backend writes = %d, want 2; failed dispatch consumed the limit window", backend.writes)
	}
}

type retryBackend struct {
	closeCalls int
}

func (b *retryBackend) Write(p []byte) (int, error) { return len(p), nil }
func (b *retryBackend) Flush(context.Context) error { return nil }
func (b *retryBackend) Close(context.Context) error {
	b.closeCalls++
	if b.closeCalls == 1 {
		return errors.New("temporary close failure")
	}
	return nil
}

func TestCloseRetriesFailedCleanup(t *testing.T) {
	backend := new(retryBackend)
	log := testLoggerForBackend(backend, nil)
	if err := log.Close(context.Background()); err == nil {
		t.Fatal("first Close succeeded")
	}
	if err := log.Close(context.Background()); err != nil {
		t.Fatalf("retry Close: %v", err)
	}
	if backend.closeCalls != 2 {
		t.Fatalf("close calls = %d, want 2", backend.closeCalls)
	}
}

type blockingBackend struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
	closed  bool
}

func (b *blockingBackend) Write(p []byte) (int, error) {
	b.once.Do(func() { close(b.started) })
	<-b.release
	return len(p), nil
}
func (b *blockingBackend) Flush(context.Context) error { return nil }
func (b *blockingBackend) Close(context.Context) error {
	b.closed = true
	return nil
}

func TestAsyncCloseHonorsContextWhileQueueBlocked(t *testing.T) {
	base := &blockingBackend{started: make(chan struct{}), release: make(chan struct{})}
	backend, err := newAsyncBackend(base, &AsyncConfig{QueueSize: 1})
	if err != nil {
		t.Fatal(err)
	}
	async := backend.(*asyncBackend)
	if _, err := backend.Write([]byte("worker")); err != nil {
		t.Fatal(err)
	}
	<-base.started
	if _, err := backend.Write([]byte("queued")); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := backend.Close(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Close error = %v, want deadline exceeded", err)
	}
	close(base.release)
	select {
	case <-async.closeDone:
	case <-time.After(time.Second):
		t.Fatal("asynchronous cleanup did not finish after releasing the backend")
	}
	if !base.closed {
		t.Fatal("wrapped backend was not closed")
	}
}

func TestLimiterEvictsLeastRecentlyUsedKey(t *testing.T) {
	limit, err := newLimiter(&LimitConfig{Interval: "1h", MaxKeys: 2})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	limit.allow("first", now)
	limit.allow("second", now)
	limit.allow("first", now.Add(time.Second))
	limit.allow("third", now.Add(2*time.Second))
	if _, ok := limit.entries["second"]; ok {
		t.Fatal("least recently used key was not evicted")
	}
	for _, key := range []string{"first", "third"} {
		if _, ok := limit.entries[key]; !ok {
			t.Fatalf("expected key %q was evicted", key)
		}
	}
	if limit.lru.Len() != 2 {
		t.Fatalf("LRU length = %d, want 2", limit.lru.Len())
	}
}
