// Command journal is a terminal journaling tool.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/manningc33/journal/internal/cli"
	"github.com/manningc33/journal/internal/run"
)

func main() {
	os.Exit(realMain(os.Args[1:], os.Stdout, os.Stderr, os.Getenv, nil))
}

// realMain takes everything it reads from the process as a parameter so tests
// can drive it.
func realMain(args []string, stdout, stderr io.Writer, getenv func(string) string, now func() time.Time) int {
	ctx, stop := run.SignalContext(context.Background())
	defer stop()

	app := cli.App{
		Out:        stdout,
		Err:        stderr,
		Runner:     run.OS{},
		ConfigPath: getenv("JOURNAL_CONFIG"),
		Now:        now,
		Getenv:     getenv,
	}
	if f, ok := stderr.(*os.File); ok {
		if info, err := f.Stat(); err == nil {
			app.Interactive = info.Mode()&os.ModeCharDevice != 0
		}
	}
	if err := app.Run(ctx, args); err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	return 0
}
