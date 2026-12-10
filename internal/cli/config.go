package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/manningc33/journal/internal/config"
	"github.com/manningc33/journal/internal/editor"
)

func newConfigCmd(a App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Show or edit the configuration",
		// A bare `config` shows the help; a wrong subcommand is an error.
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return fmt.Errorf("unknown command %q for %q", args[0], cmd.CommandPath())
			}
			return cmd.Help()
		},
	}
	cmd.AddCommand(
		&cobra.Command{
			Use:   "show",
			Short: "Print the effective configuration as TOML",
			Long: `Prints the configuration journal is using: the built-in defaults with
the config file applied on top. Paths under your home directory are written
with ~.

The first line is a comment naming the config file, whether or not it
exists: $JOURNAL_CONFIG if set, else $XDG_CONFIG_HOME/journal/config.toml,
else ~/.config/journal/config.toml.

The output is valid TOML and can be saved as a config file.`,
			Args:              cobra.NoArgs,
			ValidArgsFunction: cobra.NoFileCompletions,
			RunE: func(*cobra.Command, []string) error {
				return a.configShow()
			},
		},
		&cobra.Command{
			Use:   "edit",
			Short: "Open the config file in your editor",
			Long: `Opens the config file in your editor, creating it from the commented
starter config first if it does not exist.

The file is checked when the editor exits. A problem is reported, and your
edits are kept so you can fix it.`,
			Args:              cobra.NoArgs,
			ValidArgsFunction: cobra.NoFileCompletions,
			RunE: func(cmd *cobra.Command, _ []string) error {
				return a.configEdit(cmd.Context())
			},
		},
	)
	return cmd
}

func (a App) configShow() error {
	cfg, err := a.config()
	if err != nil {
		return err
	}
	path := a.configPath()
	have, err := exists(path)
	if err != nil {
		return err
	}
	note := ""
	if !have {
		note = " (not found, these are the defaults)"
	}
	// Shown with ~, which loads back as the same paths.
	cfg.JournalDir = config.Tilde(cfg.JournalDir, a.getenv)
	cfg.Commit.Formatter.Cmd = config.Tilde(cfg.Commit.Formatter.Cmd, a.getenv)
	fmt.Fprintf(a.Out, "# %s%s\n\n%s", config.Tilde(path, a.getenv), note, cfg.TOML())
	return nil
}

func (a App) configEdit(ctx context.Context) error {
	path := a.configPath()
	have, err := exists(path)
	if err != nil {
		return err
	}
	// A config that does not load must still be editable.
	cfg, loadErr := a.config()
	if loadErr != nil {
		cfg = config.Defaults()
	}
	if !have {
		if err := writeNewFile(path, config.Example()); err != nil {
			return err
		}
		a.done("created %s from the starter config", path)
	}
	if err := editor.OpenPlain(ctx, a.Runner, cfg.Editor, a.getenv, path); err != nil {
		return fmt.Errorf("editor: %w", err)
	}
	if _, err := a.config(); err != nil {
		return fmt.Errorf("%w\nyour edits are saved; run `journal config edit` again to fix it", err)
	}
	a.done("config %s is valid", path)
	return nil
}

func (a App) done(format string, args ...any) {
	fmt.Fprintf(a.Out, "✓ "+format+"\n", args...)
}

func exists(path string) (bool, error) {
	_, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// writeNewFile never overwrites an existing file.
func writeNewFile(path, body string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(body); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
