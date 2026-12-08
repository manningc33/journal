// Command journal is a terminal journaling tool.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"time"

	"github.com/manningc33/journal/internal/cli"
	"github.com/manningc33/journal/internal/run"
)

func main() {
	os.Exit(realMain(os.Args[1:], os.Stdout, os.Stderr, os.Getenv, nil))
}

// realMain runs the CLI and returns the process exit code. Everything it
// reads from the process is a parameter so tests can drive it; a nil now
// means the real clock.
func realMain(args []string, stdout, stderr io.Writer, getenv func(string) string, now func() time.Time) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	app := cli.App{
		Out:        stdout,
		Err:        stderr,
		Runner:     run.OS{},
		ConfigPath: getenv("JOURNAL_CONFIG"),
		Now:        now,
	}
	if err := app.Run(ctx, args); err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	return 0
}
