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
	"github.com/manningc33/journal/internal/formatter"
	"github.com/manningc33/journal/internal/vcs"
)

func newDoctorCmd(a App) *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Check that the config, journal directory, git, editor and formatter are in order",
		Long: `Checks the setup and prints one line per check:

  ✓  fine
  !  a warning, or a check that could not run
  ✗  a problem that will stop journal from working

Exits non-zero if any check shows ✗.`,
		Args:              cobra.NoArgs,
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.doctor(cmd.Context())
		},
	}
}

type report struct {
	a      App
	failed int
}

func (r *report) ok(name, format string, args ...any) {
	fmt.Fprintf(r.a.Out, "✓ %s: %s\n", name, fmt.Sprintf(format, args...))
}

func (r *report) warn(name, format string, args ...any) {
	fmt.Fprintf(r.a.Out, "! %s: %s\n", name, fmt.Sprintf(format, args...))
}

func (r *report) fail(name, format string, args ...any) {
	r.failed++
	fmt.Fprintf(r.a.Out, "✗ %s: %s\n", name, fmt.Sprintf(format, args...))
}

func (a App) doctor(ctx context.Context) error {
	r := &report{a: a}

	cfgPath := a.configPath()
	cfg, cfgErr := a.config()
	haveConfig, statErr := exists(cfgPath)
	switch {
	case cfgErr != nil:
		r.fail("config", "%v", cfgErr)
	case statErr == nil && !haveConfig:
		r.ok("config", "%s not found, using the defaults", cfgPath)
	default:
		r.ok("config", "%s", cfgPath)
	}

	_, gitErr := a.Runner.LookPath("git")
	if gitErr != nil {
		r.fail("git", "not found on PATH")
	} else {
		r.ok("git", "found on PATH")
	}

	if gitErr != nil {
		r.warn("git identity", "not checked, git is missing")
	} else {
		// Ask from the journal dir when there is one, so a repo-local identity counts.
		identDir := ""
		if cfgErr == nil {
			if info, err := os.Stat(cfg.JournalDir); err == nil && info.IsDir() {
				identDir = cfg.JournalDir
			}
		}
		if err := vcs.Identity(ctx, a.Runner, identDir); err != nil {
			r.warn("git identity", "git does not know who you are, so commits will fail; set user.name and user.email with `git config --global`")
		} else {
			r.ok("git identity", "set")
		}
	}

	if cfgErr != nil {
		for _, name := range []string{"journal dir", "git repository", "editor", "formatter"} {
			r.warn(name, "not checked, the config does not load")
		}
		return r.result()
	}

	dirOK := false
	switch info, err := os.Stat(cfg.JournalDir); {
	case errors.Is(err, os.ErrNotExist):
		r.fail("journal dir", "%s does not exist (run `git init %s`)", cfg.JournalDir, cfg.JournalDir)
	case err != nil:
		r.fail("journal dir", "%v", err)
	case !info.IsDir():
		r.fail("journal dir", "%s is not a directory", cfg.JournalDir)
	default:
		dirOK = true
		r.ok("journal dir", "%s", cfg.JournalDir)
	}

	switch {
	case gitErr != nil:
		r.warn("git repository", "not checked, git is missing")
	case !dirOK:
		r.warn("git repository", "not checked, the journal dir is missing")
	default:
		if _, err := vcs.Open(ctx, a.Runner, cfg.JournalDir); err != nil {
			r.fail("git repository", "%v", err)
		} else if parent := a.parentRepo(ctx, cfg.JournalDir); parent != "" {
			r.warn("git repository", "%s is inside the repository at %s, so entries are committed there", cfg.JournalDir, parent)
		} else {
			r.ok("git repository", "%s", cfg.JournalDir)
		}
	}

	a.checkEditor(r, cfg.Editor)
	a.checkFormatter(r, cfg.Formatter)
	return r.result()
}

func (a App) checkEditor(r *report, cfg config.EditorConfig) {
	name, source, _, err := editor.Resolve(cfg, a.getenv)
	if err != nil {
		r.fail("editor", "%v", err)
		return
	}
	from := map[string]string{
		editor.SourceConfig:   "from the config",
		editor.SourceVisual:   "from $VISUAL",
		editor.SourceEditor:   "from $EDITOR",
		editor.SourceFallback: "the fallback, since the config, $VISUAL and $EDITOR name none",
	}[source]
	if _, err := a.Runner.LookPath(name); err != nil {
		r.fail("editor", "%s (%s) not found on PATH", name, from)
		return
	}
	r.ok("editor", "%s (%s)", name, from)
}

func (a App) checkFormatter(r *report, cfg config.FormatterConfig) {
	if !cfg.Enabled {
		r.ok("formatter", "disabled")
		return
	}
	path, fallback, ok := formatter.Find(a.Runner, cfg)
	switch {
	case !ok:
		r.warn("formatter", "%s not found on PATH or at the fallback path; commit will skip formatting", cfg.Cmd)
	case fallback:
		r.ok("formatter", "%s (at the fallback path %s)", cfg.Cmd, path)
	default:
		r.ok("formatter", "%s (found on PATH)", cfg.Cmd)
	}
}

func (r *report) result() error {
	switch r.failed {
	case 0:
		return nil
	case 1:
		return errors.New("1 check failed")
	}
	return fmt.Errorf("%d checks failed", r.failed)
}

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
