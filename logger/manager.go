package logger

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
)

var manager = struct {
	sync.RWMutex
	loggers     map[string]*Logger
	defaultName string
	initialized bool
	closed      bool
	closeErr    error
}{}

var initMu sync.Mutex

// Init validates and constructs all loggers before publishing them. No partial
// configuration becomes visible when construction of any backend fails.
// defaultName selects both Default and the process-wide slog default.
func Init(instances []InstanceConfig, defaultName string) error {
	initMu.Lock()
	defer initMu.Unlock()

	manager.RLock()
	initialized := manager.initialized
	manager.RUnlock()
	if initialized {
		return ErrInitialized
	}

	loggers := make(map[string]*Logger, len(instances))
	closeAll := func() {
		for _, log := range loggers {
			_ = log.Close(context.Background())
		}
	}

	for _, instanceConfig := range instances {
		if instanceConfig.Name == "" {
			closeAll()
			return fmt.Errorf("logger: empty logger name")
		}
		if _, ok := loggers[instanceConfig.Name]; ok {
			closeAll()
			return fmt.Errorf("logger: duplicate logger %q", instanceConfig.Name)
		}
		log, err := newLogger(instanceConfig)
		if err != nil {
			closeAll()
			return fmt.Errorf("logger: initialize %q: %w", instanceConfig.Name, err)
		}
		loggers[instanceConfig.Name] = log
	}

	if deflog, ok := loggers[defaultName]; ok {
		slog.SetDefault(deflog.Logger)
	} else {
		closeAll()
		return fmt.Errorf("logger: invalid default logger %q", defaultName)
	}

	manager.Lock()
	manager.loggers = loggers
	manager.defaultName = defaultName
	manager.initialized = true
	manager.closed = false
	manager.Unlock()
	return nil
}

// Instance returns a named logger.
func Instance(name string) (*Logger, error) {
	manager.RLock()
	defer manager.RUnlock()
	if !manager.initialized {
		return nil, ErrUninitialized
	}
	if manager.closed {
		return nil, ErrClosed
	}
	log, ok := manager.loggers[name]
	if !ok {
		return nil, fmt.Errorf("logger: unknown logger %q", name)
	}
	return log, nil
}

// Default returns the configured default logger.
func Default() (*Logger, error) {
	manager.RLock()
	name := manager.defaultName
	manager.RUnlock()
	if name == "" {
		return nil, ErrUninitialized
	}
	return Instance(name)
}

// Flush waits for all queued records and flushes all backends.
func Flush(ctx context.Context) error {
	manager.RLock()
	if !manager.initialized {
		manager.RUnlock()
		return ErrUninitialized
	}
	logs := make([]*Logger, 0, len(manager.loggers))
	for _, log := range manager.loggers {
		logs = append(logs, log)
	}
	manager.RUnlock()

	var errs []error
	for _, log := range logs {
		if err := log.Flush(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Close flushes and closes every logger. It is safe to call more than once.
func Close(ctx context.Context) error {
	initMu.Lock()
	defer initMu.Unlock()

	manager.Lock()
	if !manager.initialized {
		manager.Unlock()
		return nil
	}
	manager.closed = true
	logs := make([]*Logger, 0, len(manager.loggers))
	for _, log := range manager.loggers {
		logs = append(logs, log)
	}
	manager.Unlock()

	var errs []error
	for _, log := range logs {
		if err := log.Close(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	err := errors.Join(errs...)
	manager.Lock()
	manager.closeErr = err
	manager.Unlock()
	return err
}
