package run

import (
	"context"
	"os"
	"testing"
	"time"
)

// waitCancelled reports whether ctx is cancelled within a short while.
func waitCancelled(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return true
	case <-time.After(2 * time.Second):
		return false
	}
}

func TestSignalContextCancelsOnInterrupt(t *testing.T) {
	ch := make(chan os.Signal, 1)
	released := make(chan struct{})
	ctx, stop := signalContext(context.Background(), ch, func() { close(released) })
	defer stop()

	if ctx.Err() != nil {
		t.Fatal("cancelled before any interrupt")
	}
	ch <- os.Interrupt
	if !waitCancelled(ctx) {
		t.Fatal("interrupt did not cancel the context")
	}
	// The handler is released so a second interrupt ends the process.
	select {
	case <-released:
	case <-time.After(2 * time.Second):
		t.Error("signal handler not released after the interrupt")
	}
	stop() // safe to call again
}

func TestSignalContextIgnoresInterruptDuringInteractive(t *testing.T) {
	ch := make(chan os.Signal) // unbuffered: a send returns once it is received
	ctx, stop := signalContext(context.Background(), ch, func() {})
	defer stop()

	// Each send after the first proves the one before it was ignored, since
	// a handled interrupt ends the receiving goroutine.
	interactive.Add(1)
	for range 3 {
		select {
		case ch <- os.Interrupt:
		case <-ctx.Done():
			t.Fatal("interrupt during an interactive child cancelled the context")
		}
	}
	interactive.Add(-1)

	// Once the child is gone, an interrupt cancels as usual. The last send
	// above may still be in flight and cancel first; both are fine.
	select {
	case ch <- os.Interrupt:
	case <-ctx.Done():
	}
	if !waitCancelled(ctx) {
		t.Fatal("interrupt after the interactive child did not cancel the context")
	}
}

func TestSignalContextStop(t *testing.T) {
	released := false
	ctx, stop := signalContext(context.Background(), make(chan os.Signal), func() { released = true })
	stop()
	if ctx.Err() == nil || !released {
		t.Errorf("stop: ctx.Err() = %v, released = %v", ctx.Err(), released)
	}

	parent, cancel := context.WithCancel(context.Background())
	ctx, stop = signalContext(parent, make(chan os.Signal), func() {})
	defer stop()
	cancel()
	if !waitCancelled(ctx) {
		t.Error("cancelling the parent did not cancel the context")
	}
}
