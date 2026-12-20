package ratelimit

import (
	"context"
	"testing"
	"time"
)

func TestExecSuppressesTriggersDuringCooldown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	called := make(chan struct{}, 2)
	exec := NewLimitExec(ctx, 40*time.Millisecond, func() {
		called <- struct{}{}
	})
	defer stopExec(t, cancel, exec)

	exec.Trigger()
	waitExecSignal(t, called, "first execution")
	exec.Trigger()
	exec.Trigger()

	time.Sleep(80 * time.Millisecond)
	select {
	case <-called:
		t.Fatal("trigger during cooldown caused an additional execution")
	default:
	}

	exec.Trigger()
	waitExecSignal(t, called, "execution after cooldown")
}

func TestExecTriggerDoesNotBlockOnRunningFunction(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	started := make(chan struct{})
	release := make(chan struct{})
	exec := NewLimitExec(ctx, time.Hour, func() {
		close(started)
		<-release
	})

	exec.Trigger()
	waitExecSignal(t, started, "function start")
	returned := make(chan struct{})
	go func() {
		exec.Trigger()
		close(returned)
	}()
	waitExecSignal(t, returned, "non-blocking trigger")

	close(release)
	cancel()
	waitExecSignal(t, exec.done, "worker shutdown")
	exec.Trigger()
}

func stopExec(t *testing.T, cancel context.CancelFunc, exec *Exec) {
	t.Helper()
	cancel()
	waitExecSignal(t, exec.done, "worker shutdown")
}

func waitExecSignal(t *testing.T, signal <-chan struct{}, description string) {
	t.Helper()
	select {
	case <-signal:
	case <-time.After(time.Second):
		t.Fatalf("timed out waiting for %s", description)
	}
}
