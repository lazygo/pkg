package ratelimit

import (
	"context"
	"time"
)

// Exec runs a function asynchronously at most once per execution and cooldown
// period. Triggers received while the function is running or cooling down are
// discarded.
type Exec struct {
	ch   chan struct{}
	done chan struct{}
}

// NewLimitExec starts an execution worker bound to ctx. The first trigger runs
// fn immediately, followed by a cooldown of t after fn returns.
func NewLimitExec(ctx context.Context, t time.Duration, fn func()) *Exec {
	e := &Exec{
		ch:   make(chan struct{}, 1),
		done: make(chan struct{}),
	}
	go func() {
		defer close(e.done)
		for {
			select {
			case <-ctx.Done():
				return
			case <-e.ch:
				fn()
				timer := time.NewTimer(t)
				select {
				case <-ctx.Done():
					timer.Stop()
					return
				case <-timer.C:
				}
				select {
				case <-e.ch:
				default:
				}
			}
		}
	}()
	return e
}

// Trigger requests an execution without blocking. At most one request is
// queued while an execution or cooldown is in progress, and it is discarded at
// the end of that cooldown.
func (e *Exec) Trigger() {
	// ch remains open so concurrent and post-cancellation triggers are safe.
	select {
	case e.ch <- struct{}{}:
	default:
	}
}
