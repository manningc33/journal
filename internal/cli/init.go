package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/manningc33/journal/internal/config"
	"github.com/manningc33/journal/internal/vcs"
)

func newInitCmd(a App) *cobra.Command {
	return &cobra.Command{
		Use:   "init [dir]",
		Short: "Set up the journal directory, its git repository and a starter config",
		Long: `Creates the journal directory, makes it a git repository, and writes a
commented starter config.

Each step is skipped if it is already done, so init is safe to run again:
an existing config is never overwritten and an existing repository is never
re-initialized.

With [dir], the starter config points journal_dir at it. Without it, the
journal directory comes from the config, or is ~/journal by default.`,
		Example: `  journal init
  journal init ~/notes/journal`,
		Args: cobra.MaximumNArgs(1),
		ValidArgsFunction: func(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
			if len(args) == 0 {
				return nil, cobra.ShellCompDirectiveFilterDirs
			}
			return nil, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			dir := ""
			if len(args) == 1 {
				dir = args[0]
			}
			return a.init(cmd.Context(), dir)
		},
	}
}

// init sets up whatever is missing. dir is "" when the user named none.
func (a App) init(ctx context.Context, dir string) error {
	cfgPath := a.configPath()
	haveConfig, err := exists(cfgPath)
	if err != nil {
		return err
	}
	if dir != "" {
		if dir, err = filepath.Abs(dir); err != nil {
			return err
		}
	}

	// Loads the file, or the defaults when there is none.
	cfg, err := a.config()
	if err != nil {
		return err
	}
	if haveConfig && dir != "" && !samePath(cfg.JournalDir, dir) {
		return fmt.Errorf("%s already sets journal_dir to %s, not %s: change it with `journal config edit`, or remove the file and run init again",
			cfgPath, cfg.JournalDir, dir)
	}
	journalDir := cfg.JournalDir
	if dir != "" {
		journalDir = dir
	}

	if info, err := os.Stat(journalDir); err == nil && info.IsDir() {
		a.skipped("%s already exists", journalDir)
	} else {
		if err := os.MkdirAll(journalDir, 0o755); err != nil {
			return err
		}
		a.done("created %s", journalDir)
	}

	created, err := vcs.Init(ctx, a.Runner, journalDir)
	if err != nil {
		return err
	}
	switch parent := a.parentRepo(ctx, journalDir); {
	case created:
		a.done("initialized a git repository in %s", journalDir)
	case parent != "":
		// Left alone on purpose, but said out loud: commits land in that repo.
		fmt.Fprintf(a.Out, "! %s is inside the git repository at %s, so entries will be committed there; run `git init` in the journal directory if it should have its own\n", journalDir, parent)
	default:
		a.skipped("%s is already a git repository", journalDir)
	}

	if haveConfig {
		a.skipped("config %s already exists, left as it is", cfgPath)
	} else {
		starter := config.Example()
		if dir != "" {
			starter = config.ExampleWithDir(dir)
		}
		if err := writeNewFile(cfgPath, starter); err != nil {
			return err
		}
		a.done("wrote a starter config to %s", cfgPath)
	}

	fmt.Fprintln(a.Out, "\nNext: run `journal today` to write your first entry, and `journal doctor` to check the setup.")
	return nil
}

// parentRepo returns the root of the work tree holding dir when that root is
// some directory above dir, and "" when dir is the root or git cannot say.
func (a App) parentRepo(ctx context.Context, dir string) string {
	repo, err := vcs.Open(ctx, a.Runner, dir)
	if err != nil {
		return ""
	}
	root := repo.Root(ctx)
	if root == "" || samePath(root, dir) {
		return ""
	}
	return root
}

func (a App) done(format string, args ...any) {
	fmt.Fprintf(a.Out, "✓ "+format+"\n", args...)
}

func (a App) skipped(format string, args ...any) {
	fmt.Fprintf(a.Out, "- "+format+"\n", args...)
}

func exists(path string) (bool, error) {
	_, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// samePath compares two directories, seeing through symlinks where it can.
func samePath(a, b string) bool {
	clean := func(p string) string {
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		if resolved, err := filepath.EvalSymlinks(p); err == nil {
			p = resolved
		}
		return filepath.Clean(p)
	}
	return clean(a) == clean(b)
}

// writeNewFile creates path with body, making parent directories, and fails
// rather than overwrite an existing file.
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
