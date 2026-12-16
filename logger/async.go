package logger

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
)

const defaultQueueSize = 1024

type asyncRequest struct {
	data  []byte
	ctx   context.Context
	flush bool
	close bool
	ack   chan error
}

// asyncBackend gives one worker ownership of the wrapped Backend. The queue is
// never closed: an explicit close request preserves FIFO ordering and avoids
// send-on-closed-channel races with concurrent writers.
type asyncBackend struct {
	backend Backend
	queue   chan asyncRequest
	onFull  string

	mu           sync.RWMutex
	closed       bool
	closeStarted atomic.Bool
	closeDone    chan struct{}
	closeErr     error
}

func newAsyncBackend(backend Backend, config *AsyncConfig) (Backend, error) {
	queueSize := config.QueueSize
	if queueSize == 0 {
		queueSize = defaultQueueSize
	}
	if queueSize < 0 {
		return nil, fmt.Errorf("invalid queue size %d", queueSize)
	}
	onFull := config.OnFull
	if onFull == "" {
		onFull = "block"
	}
	if onFull != "block" && onFull != "drop" {
		return nil, fmt.Errorf("invalid queue policy %q", onFull)
	}
	a := &asyncBackend{
		backend:   backend,
		queue:     make(chan asyncRequest, queueSize),
		onFull:    onFull,
		closeDone: make(chan struct{}),
	}
	go a.run()
	return a, nil
}

func (a *asyncBackend) Write(p []byte) (int, error) {
	// Holding the read lock through enqueue orders this record before any close
	// request waiting for the write lock. The clone gives the queue ownership of
	// its bytes after Write returns, as required by the io.Writer contract.
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.closed {
		return 0, ErrClosed
	}
	request := asyncRequest{data: bytes.Clone(p)}
	if a.onFull == "drop" {
		select {
		case a.queue <- request:
			return len(p), nil
		default:
			return 0, ErrQueueFull
		}
	}
	a.queue <- request
	return len(p), nil
}

func (a *asyncBackend) Flush(ctx context.Context) error {
	a.mu.RLock()
	if a.closed {
		done := a.closeDone
		a.mu.RUnlock()
		if done == nil {
			return ErrClosed
		}
		select {
		case <-done:
			return a.closedError()
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	ack := make(chan error, 1)
	request := asyncRequest{ctx: ctx, flush: true, ack: ack}
	select {
	case a.queue <- request:
	case <-ctx.Done():
		a.mu.RUnlock()
		return ctx.Err()
	}
	a.mu.RUnlock()
	select {
	case err := <-ack:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (a *asyncBackend) Close(ctx context.Context) error {
	if a.closeStarted.CompareAndSwap(false, true) {
		// Shutdown owns the control enqueue and backend cleanup. The caller's
		// context only bounds waiting for the shared result, so a full queue or a
		// blocked writer cannot prevent cancellation from being observed.
		go func() {
			a.mu.Lock()
			a.closed = true
			a.mu.Unlock()
			a.queue <- asyncRequest{close: true}
		}()
	}
	select {
	case <-a.closeDone:
		return a.closedError()
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (a *asyncBackend) closedError() error {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.closeErr
}

func (a *asyncBackend) run() {
	// Write has already acknowledged enqueueing, so retain the first storage
	// error and surface it through the next Flush or Close result.
	var writeErr error
	for request := range a.queue {
		switch {
		case request.close:
			// Cleanup continues after callers stop waiting. Backends that perform
			// network I/O must configure their own I/O deadlines.
			flushErr := a.backend.Flush(context.Background())
			closeErr := a.backend.Close(context.Background())
			err := errors.Join(writeErr, flushErr, closeErr)
			a.mu.Lock()
			a.closeErr = err
			a.mu.Unlock()
			close(a.closeDone)
			return
		case request.flush:
			request.ack <- errors.Join(writeErr, a.backend.Flush(request.ctx))
		default:
			if _, err := a.backend.Write(request.data); err != nil && writeErr == nil {
				writeErr = err
			}
		}
	}
}
