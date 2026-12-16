package logger

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFileRotationAndRetention(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "app.log")
	backend, err := newFileBackend(map[string]string{
		"filename":  filename,
		"max_size":  "40",
		"max_files": "2",
	})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 4; i++ {
		if _, err := backend.Write([]byte("123456789012345678901234\n")); err != nil {
			t.Fatal(err)
		}
	}
	if err := backend.Close(context.Background()); err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(filepath.Dir(filename))
	if err != nil {
		t.Fatal(err)
	}
	var rotated int
	for _, entry := range entries {
		if entry.Name() != "app.log" {
			rotated++
		}
	}
	if rotated != 2 {
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		t.Fatalf("rotated files = %d, want 2; files: %v", rotated, names)
	}
}

func TestFileDailyRotation(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "daily.log")
	backend, err := newFileBackend(map[string]string{"filename": filename, "daily": "true"})
	if err != nil {
		t.Fatal(err)
	}
	file := backend.(*fileBackend)
	file.openedAt = time.Now().Add(-25 * time.Hour)
	if _, err := backend.Write([]byte("next day\n")); err != nil {
		t.Fatal(err)
	}
	if err := backend.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Dir(filename))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("file count = %d, want 2", len(entries))
	}
}

func TestFileRejectsInvalidOptions(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "app.log")
	if _, err := newFileBackend(map[string]string{"filename": filename, "max_size": "invalid"}); err == nil {
		t.Fatal("invalid max_size was accepted")
	}
	if _, err := newFileBackend(map[string]string{"filename": filename, "daily": "true", "hourly": "true"}); err == nil {
		t.Fatal("daily and hourly were accepted together")
	}
}

func TestManagerLifecycle(t *testing.T) {
	config := InstanceConfig{
		Name: "app",
		Backends: []BackendConfig{{
			Name: "memory", Adapter: "test-memory", Format: "json",
			Option: map[string]string{"id": "manager"},
		}},
	}
	if err := Init(Config{
		DefaultName: "app",
		Instances: []InstanceConfig{config, {
			Name: "access",
			Backends: []BackendConfig{{
				Name: "memory", Adapter: "test-memory", Format: "json",
				Option: map[string]string{"id": "manager-access"},
			}},
		}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := Init(Config{}); !errors.Is(err, ErrInitialized) {
		t.Fatalf("second Init error = %v", err)
	}
	log, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	log.Info("initialized", "ok", true)
	if err := Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(memoryOutput(t, "manager"), "initialized") {
		t.Fatal("queued record was not flushed")
	}
	if _, err := Instance("app"); !errors.Is(err, ErrClosed) {
		t.Fatalf("Instance after Close error = %v", err)
	}
}

func TestFileCloseCanRetryAfterCancellation(t *testing.T) {
	backend, err := newFileBackend(map[string]string{"filename": filepath.Join(t.TempDir(), "app.log")})
	if err != nil {
		t.Fatal(err)
	}
	file := backend.(*fileBackend)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := file.Close(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Close error = %v", err)
	}
	if file.closed {
		t.Fatal("backend marked closed before releasing its file")
	}
	if err := file.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if file.file != nil {
		t.Fatal("file remained open after successful Close")
	}
}

func TestFileCleanupOnlyRemovesOwnRotations(t *testing.T) {
	dir := t.TempDir()
	backend, err := newFileBackend(map[string]string{
		"filename": filepath.Join(dir, "app.log"),
		"daily":    "true",
		"max_days": "1",
	})
	if err != nil {
		t.Fatal(err)
	}
	file := backend.(*fileBackend)
	unrelated := filepath.Join(dir, "app.error.log")
	rotated := filepath.Join(dir, "app.2020-01-01.log")
	for _, name := range []string{unrelated, rotated} {
		if err := os.WriteFile(name, []byte("log"), 0o644); err != nil {
			t.Fatal(err)
		}
		old := time.Now().Add(-48 * time.Hour)
		if err := os.Chtimes(name, old, old); err != nil {
			t.Fatal(err)
		}
	}
	if err := file.cleanup(time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(unrelated); err != nil {
		t.Fatalf("unrelated file was removed: %v", err)
	}
	if _, err := os.Stat(rotated); !os.IsNotExist(err) {
		t.Fatalf("own expired rotation still exists: %v", err)
	}
	if err := file.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
}
