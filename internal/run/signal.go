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

// SignalContext returns a context that is cancelled by an interrupt (Ctrl-C),
// which stops Capture commands such as git and the linter. Interrupts that
// arrive while an Interactive child is running are ignored: they belong to
// the child, and the work that follows it must still run.
//
// After the first interrupt cancels the context, a second one terminates the
// process in the default way. Call stop to release the signal handler.
func SignalContext(parent context.Context) (ctx context.Context, stop context.CancelFunc) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt)
	return signalContext(parent, ch, func() { signal.Stop(ch) })
}

// signalContext is SignalContext with the signal source injected for tests.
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
