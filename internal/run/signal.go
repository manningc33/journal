package run

import (
	"context"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
)

// interactive counts the OS.Interactive children currently running.
var interactive atomic.Int32

// SignalContext is cancelled by Ctrl-C, except while an Interactive child runs:
// that interrupt belongs to the child. A second interrupt after cancellation
// terminates the process.
func SignalContext(parent context.Context) (ctx context.Context, stop context.CancelFunc) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt)
	return signalContext(parent, ch, func() { signal.Stop(ch) })
}

// signalContext takes the signal source as a parameter for tests.
func signalContext(parent context.Context, ch <-chan os.Signal, release func()) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)
	var once sync.Once
	stop := func() {
		once.Do(release)
		cancel()
	}
	go func() {
		for {
			select {
			case <-ch:
				if interactive.Load() == 0 {
					stop()
					return
				}
			case <-ctx.Done():
				return
			}
		}
	}()
	return ctx, stop
}
