//go:build unix

package run

import (
	"context"
	"os"
	"syscall"
	"testing"
	"time"
)

// A real SIGINT, delivered to this process while an interactive child runs,
// must neither cancel the context nor stop the child; afterwards it cancels.
func TestSignalContextRealInterrupt(t *testing.T) {
	ctx, stop := SignalContext(context.Background())
	defer stop()

	t.Setenv(helperEnv, "sleep")
	done := make(chan error, 1)
	go func() { done <- (OS{}).Interactive(ctx, os.Args[0]) }()

	deadline := time.Now().Add(5 * time.Second)
	for interactive.Load() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("interactive child never started")
		}
		time.Sleep(time.Millisecond)
	}
	interrupt(t)

	if err := <-done; err != nil {
		t.Fatalf("interactive child failed after the interrupt: %v", err)
	}
	if ctx.Err() != nil {
		t.Fatal("interrupt during the interactive child cancelled the context")
	}

	// Capture work that follows is still cancellable.
	interrupt(t)
	if !waitCancelled(ctx) {
		t.Fatal("interrupt after the interactive child did not cancel the context")
	}
}

func interrupt(t *testing.T) {
	t.Helper()
	if err := syscall.Kill(os.Getpid(), syscall.SIGINT); err != nil {
		t.Fatal(err)
	}
	// Give the runtime time to hand the signal to the handler goroutine.
	time.Sleep(50 * time.Millisecond)
}
