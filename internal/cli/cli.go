// Package cli implements the journal subcommands.
package cli

import (
	"context"
	"io"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"

	"github.com/manningc33/journal/internal/config"
	"github.com/manningc33/journal/internal/run"
	"github.com/manningc33/journal/internal/update"
)

// Version is set via -ldflags by release builds only; empty falls back to Go's
// build info.
var Version string

type App struct {
	Out        io.Writer
	Err        io.Writer
	Runner     run.Runner
	ConfigPath string // empty uses config.DefaultPath
	// Nil means time.Now.
	Now func() time.Time
	// Nil means an empty environment.
	Getenv func(string) string

	Update update.Client
	// Interactive says stderr is a terminal. The update notice needs it.
	Interactive bool
	// Empty means os.UserCacheDir.
	CacheDir string
	// The binary `update` replaces. Empty means the running one.
	Executable string

	// How long a finished command waits for the update check. Tests raise it.
	noticeWait time.Duration
}

func (a App) getenv(key string) string {
	if a.Getenv == nil {
		return ""
	}
	return a.Getenv(key)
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
	notice := a.updateNotice(ctx, root, args)
	err := root.ExecuteContext(ctx)
	if err == nil {
		notice()
	}
	return err
}

func NewRootCmd(a App) *cobra.Command {
	root := &cobra.Command{
		Use:   "journal",
		Short: "A terminal journaling tool",
		Long: `journal - a terminal journaling tool

Opens dated markdown entries in your editor and records them as git commits.`,
		Version: CurrentVersion(),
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
		newOpenCmd(a),
		newCommitCmd(a),
		newInitCmd(a),
		newDoctorCmd(a),
		newConfigCmd(a),
		newUpdateCmd(a),
		newVersionCmd(a),
	)
	return root
}

func (a App) configPath() string {
	if a.ConfigPath != "" {
		return filepath.Clean(a.ConfigPath)
	}
	return config.DefaultPath(a.getenv)
}

func (a App) config() (config.Config, error) {
	return config.Load(a.configPath(), a.getenv)
}
