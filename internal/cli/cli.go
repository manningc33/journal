// Package cli implements the journal subcommands.
package cli

import (
	"context"
	"io"
	"time"

	"github.com/spf13/cobra"

	"github.com/manningc33/journal/internal/config"
	"github.com/manningc33/journal/internal/run"
)

// Version is the build version, overridable via -ldflags at build time.
var Version = "dev"

type App struct {
	Out        io.Writer
	Err        io.Writer
	Runner     run.Runner
	ConfigPath string // empty uses config.DefaultPath
	// Now is the clock. Nil means time.Now; tests set a fixed time.
	Now func() time.Time
}

func (a App) now() time.Time {
	if a.Now != nil {
		return a.Now()
	}
	return time.Now()
}

func (a App) Run(ctx context.Context, args []string) error {
	root := NewRootCmd(a)
	if args == nil {
		args = []string{} // nil would make cobra read os.Args
	}
	root.SetArgs(args)
	return root.ExecuteContext(ctx)
}

func NewRootCmd(a App) *cobra.Command {
	root := &cobra.Command{
		Use:   "journal",
		Short: "A terminal journaling tool",
		Long: `journal - a terminal journaling tool

Opens dated markdown entries in your editor and records them as git commits.`,
		Version: Version,
		// main prints a single "error: ..." line; cobra stays quiet.
		SilenceUsage:      true,
		SilenceErrors:     true,
		DisableAutoGenTag: true,
	}
	root.SetOut(a.Out)
	root.SetErr(a.Err)
	root.SetVersionTemplate("{{.Version}}\n")
	root.AddCommand(
		newTodayCmd(a),
		newCommitCmd(a),
		newVersionCmd(a),
	)
	return root
}

func (a App) config() (config.Config, error) {
	return config.Load(a.ConfigPath)
}
