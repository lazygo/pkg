package logger

import (
	"context"
	"fmt"
	"io"
	"reflect"
	"strings"
	"sync"
)

// Backend stores serialized log records. Implementations must be safe for
// concurrent use. Write must not retain p without copying it. Flush and Close
// use their context to bound pending I/O; Close must be idempotent.
type Backend interface {
	io.Writer
	Flush(context.Context) error
	Close(context.Context) error
}

// Factory creates a backend from adapter-specific options.
type Factory func(option map[string]string) (Backend, error)

var registry = struct {
	sync.RWMutex
	factories map[string]Factory
}{factories: make(map[string]Factory)}

// Register adds an output adapter. Registration must complete before Init.
func Register(name string, factory Factory) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("logger: empty adapter name")
	}
	if factory == nil {
		return fmt.Errorf("logger: nil factory for adapter %q", name)
	}

	registry.Lock()
	defer registry.Unlock()
	manager.RLock()
	initialized := manager.initialized
	manager.RUnlock()
	if initialized {
		return ErrInitialized
	}
	if _, ok := registry.factories[name]; ok {
		return fmt.Errorf("logger: adapter %q already registered", name)
	}
	registry.factories[name] = factory
	return nil
}

func mustRegister(name string, factory Factory) {
	if err := Register(name, factory); err != nil {
		panic(err)
	}
}

func createBackend(name string, option map[string]string) (Backend, error) {
	registry.RLock()
	factory, ok := registry.factories[name]
	registry.RUnlock()
	if !ok {
		return nil, fmt.Errorf("logger: undefined adapter %q", name)
	}
	backend, err := factory(option)
	if err != nil {
		return nil, err
	}
	if backend == nil {
		return nil, fmt.Errorf("logger: adapter %q returned a nil backend", name)
	}
	value := reflect.ValueOf(backend)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		if value.IsNil() {
			return nil, fmt.Errorf("logger: adapter %q returned a nil backend", name)
		}
	}
	return backend, nil
}
