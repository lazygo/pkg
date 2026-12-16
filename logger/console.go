package logger

import (
	"context"
	"fmt"
	"io"
	"os"
	"sync"
)

type consoleBackend struct {
	mu     sync.Mutex
	writer io.Writer
}

func newConsoleBackend(option map[string]string) (Backend, error) {
	output := option["output"]
	backend := &consoleBackend{writer: os.Stdout}
	switch output {
	case "", "stdout":
	case "stderr":
		backend.writer = os.Stderr
	default:
		return nil, fmt.Errorf("logger: unsupported console output %q", output)
	}
	return backend, nil
}

func (b *consoleBackend) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.writer.Write(p)
}

func (b *consoleBackend) Flush(context.Context) error { return nil }
func (b *consoleBackend) Close(context.Context) error { return nil }

func init() {
	mustRegister("console", newConsoleBackend)
}
