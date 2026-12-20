package logger

import (
	"context"
	"log/slog"
	"testing"
	"time"
)

func TestInfoEveryUsesExplicitKey(t *testing.T) {
	log, err := newLogger(InstanceConfig{
		Name: "test",
		Backends: []BackendConfig{{
			Name: "memory", Adapter: "test-memory", Format: "json",
			Option: map[string]string{"id": "info-every"},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}

	InfoEvery(log.Logger, "tickers", time.Minute, "read websocket msg", "value", 1)
	InfoEvery(log.Logger, "tickers", time.Minute, "read websocket msg", "value", 2)
	InfoEvery(log.Logger, "orders", time.Minute, "read websocket msg", "value", 3)

	limit := limiterForInterval(time.Minute)
	limit.mu.Lock()
	limit.entries["tickers"].Value.(*limitEntry).allowedAt = time.Now().Add(-2 * time.Minute)
	limit.mu.Unlock()
	InfoEvery(log.Logger, "tickers", time.Minute, "read websocket msg", "value", 4)

	if err := log.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	records := decodeRecords(t, memoryOutput(t, "info-every"))
	if len(records) != 3 {
		t.Fatalf("record count = %d, want 3", len(records))
	}
	if records[0]["value"] != float64(1) || records[1]["value"] != float64(3) || records[2]["value"] != float64(4) {
		t.Fatalf("unexpected records: %#v", records)
	}
	if records[2]["suppressed_count"] != float64(1) {
		t.Fatalf("suppressed_count = %v, want 1", records[2]["suppressed_count"])
	}
}

func TestInfoEveryWithoutInterval(t *testing.T) {
	log, err := newLogger(InstanceConfig{
		Name: "test",
		Backends: []BackendConfig{{
			Name: "memory", Adapter: "test-memory", Format: "json",
			Option: map[string]string{"id": "info-every-unlimited"},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}

	InfoEvery(log.Logger, "tickers", 0, "read websocket msg")
	InfoEvery(log.Logger, "tickers", 0, "read websocket msg")

	if err := log.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if records := decodeRecords(t, memoryOutput(t, "info-every-unlimited")); len(records) != 2 {
		t.Fatalf("record count = %d, want 2", len(records))
	}
}

func TestLogEverySupportsAllLevels(t *testing.T) {
	log, err := newLogger(InstanceConfig{
		Name: "test",
		Backends: []BackendConfig{{
			Name: "memory", Adapter: "test-memory", Format: "json",
			Option: map[string]string{"id": "log-every-levels"},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}

	levels := []struct {
		name  string
		level slog.Level
	}{
		{name: "debug-every", level: slog.LevelDebug},
		{name: "info-log-every", level: slog.LevelInfo},
		{name: "warn-every", level: slog.LevelWarn},
		{name: "error-every", level: slog.LevelError},
	}
	for _, item := range levels {
		LogEvery(context.Background(), log.Logger, item.level, item.name, time.Minute, item.name)
		LogEvery(context.Background(), log.Logger, item.level, item.name, time.Minute, item.name)
	}
	limit := limiterForInterval(time.Minute)
	limit.mu.Lock()
	limit.entries["warn-every"].Value.(*limitEntry).allowedAt = time.Now().Add(-2 * time.Minute)
	limit.mu.Unlock()
	LogEvery(context.Background(), log.Logger, slog.LevelWarn, "warn-every", time.Minute, "warn-every")

	if err := log.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	records := decodeRecords(t, memoryOutput(t, "log-every-levels"))
	if len(records) != 5 {
		t.Fatalf("record count = %d, want 5: %#v", len(records), records)
	}
	for i, level := range []string{"DEBUG", "INFO", "WARN", "ERROR", "WARN"} {
		if records[i]["level"] != level {
			t.Fatalf("record %d level = %v, want %s", i, records[i]["level"], level)
		}
	}
	if records[4]["suppressed_count"] != float64(1) {
		t.Fatalf("suppressed_count = %v, want 1", records[4]["suppressed_count"])
	}
}
