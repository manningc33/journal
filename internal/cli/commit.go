package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/manningc33/journal/internal/config"
	"github.com/manningc33/journal/internal/datefmt"
	"github.com/manningc33/journal/internal/entry"
	"github.com/manningc33/journal/internal/linter"
	"github.com/manningc33/journal/internal/vcs"
)

func newCommitCmd(a App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "commit <file.md> <message>",
		Short: "Append a message to an entry, lint it and git-commit it",
		Long: `Appends <message> to the entry, lints it, and commits it with the date
taken from the file's path.

Only the named file is committed: other entries for the same day and anything
else staged or modified in the journal repository are left as they are.
If linting or the commit fails, the entry is restored, so the command can be
run again.`,
		Example:               `  journal commit 2026/06-jun/28-sun.md wrote about the trip`,
		DisableFlagsInUseLine: true,
		Args: func(_ *cobra.Command, args []string) error {
			if len(args) < 2 {
				return errors.New("usage: journal commit <file.md> <message>")
			}
			return nil
		},
		ValidArgsFunction: func(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
			if len(args) == 0 {
				return []string{"md"}, cobra.ShellCompDirectiveFilterFileExt
			}
			return nil, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.commit(cmd.Context(), args[0], strings.Join(args[1:], " "))
		},
	}
	// Everything after the file is message text, even words that start with a dash.
	cmd.Flags().SetInterspersed(false)
	return cmd
}

// commit appends a message to one existing entry, lints it and records a git
// commit of that file alone, dated from the entry's path. If anything fails
// after the append, the file is put back so the command can simply be rerun.
func (a App) commit(ctx context.Context, file, message string) error {
	message = strings.TrimSpace(message)
	if message == "" {
		return errors.New("commit message is empty")
	}

	cfg, err := a.config()
	if err != nil {
		return err
	}
	if _, err := os.Stat(file); err != nil {
		return fmt.Errorf("file %s: %w", file, err)
	}

	// Everything that can fail cheaply happens before the file is touched.
	date, err := entry.DateFromPath(cfg.JournalDir, file, cfg.Format)
	if err != nil {
		return err
	}
	canonical := entry.For(cfg.JournalDir, date, cfg.Format)
	// The same file, addressed from the journal dir the way git will see it.
	path := filepath.Join(canonical.Dir, filepath.Base(file))
	rel, err := filepath.Rel(cfg.JournalDir, path)
	if err != nil {
		return err
	}
	rel = filepath.ToSlash(rel)

	tag, err := variantTag(cfg.Commit.VariantTag, canonical.Dir, filepath.Base(canonical.Path), filepath.Base(file))
	if err != nil {
		return err
	}
	commitMsg := datefmt.Format(cfg.Format.Commit, date) + " " + tag + message

	repo, err := vcs.Open(ctx, a.Runner, cfg.JournalDir)
	if err != nil {
		return err
	}
	original, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	restore := func(cause error) error {
		// WriteFile keeps the mode of an existing file.
		if werr := os.WriteFile(file, original, 0o644); werr != nil {
			return fmt.Errorf("%w\nalso failed to restore %s (%w): it may still end with the appended message, so remove that before retrying", cause, file, werr)
		}
		return cause
	}

	appendText := strings.ReplaceAll(cfg.Commit.AppendFormat, "{message}", message)
	if err := appendToFile(file, appendText); err != nil {
		return restore(err)
	}
	if err := linter.Lint(ctx, a.Out, a.Runner, cfg.Linter, path); err != nil {
		return restore(err)
	}
	committed, err := repo.CommitFile(ctx, commitMsg, rel)
	switch {
	case err != nil && committed:
		return fmt.Errorf("the commit was recorded, but git reported a problem afterwards: %w", err)
	case err != nil:
		return restore(err)
	}
	fmt.Fprintf(a.Out, "✓ committed %s: %s\n", rel, commitMsg)
	return nil
}

// variantTag returns the "[n] " or "[n/total] " commit message tag for the
// entry named base, or "" when the preset is off or the day has one entry.
// total is the highest variant number present, so gaps cannot give [3/2].
func variantTag(preset, dir, canonicalBase, base string) (string, error) {
	if preset != config.VariantTagIndex && preset != config.VariantTagFraction {
		return "", nil
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	count, total := 0, 0
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		if n, ok := entry.VariantNum(e.Name(), canonicalBase); ok {
			count++
			total = max(total, n)
		}
	}
	n, ok := entry.VariantNum(base, canonicalBase)
	if !ok || count < 2 {
		return "", nil
	}
	if preset == config.VariantTagFraction {
		return fmt.Sprintf("[%d/%d] ", n, total), nil
	}
	return fmt.Sprintf("[%d] ", n), nil
}

func appendToFile(path, text string) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(text); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
