package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/spf13/cobra"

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
taken from the file's path. All same-day entries (the canonical file plus
any ` + "`today -n`" + ` variants) are staged in the commit.`,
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

// commit appends a message to an existing entry, lints it and records a git
// commit whose date is derived from the entry's path.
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

	// Derive (and validate) the date before mutating anything.
	date, err := entry.DateFromPath(cfg.JournalDir, file, cfg.Format)
	if err != nil {
		return err
	}

	// Append the message to the file being committed, then format and stage
	// every entry for that day (the canonical one plus any `today -n` variants).
	appendText := strings.ReplaceAll(cfg.Commit.AppendFormat, "{message}", message)
	if err := appendToFile(file, appendText); err != nil {
		return err
	}

	canonical := entry.For(cfg.JournalDir, date, cfg.Format)
	files, err := dayFiles(canonical.Dir, filepath.Base(canonical.Path))
	if err != nil {
		return err
	}
	for _, fp := range files {
		if err := linter.Lint(ctx, a.Out, a.Runner, cfg.Linter, fp); err != nil {
			return err
		}
	}

	commitMsg := datefmt.Format(cfg.Format.Commit, date) + " " + message
	if err := vcs.Commit(ctx, a.Runner, cfg.JournalDir, commitMsg, files...); err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "✓ committed %d file(s): %s\n", len(files), commitMsg)
	return nil
}

// dayFiles returns all existing entries for a day (canonical + numeric
// variants) under dir, ordered by variant number.
func dayFiles(dir, canonicalBase string) ([]string, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	type variant struct {
		n int
		p string
	}
	var found []variant
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		if n, ok := entry.VariantNum(e.Name(), canonicalBase); ok {
			found = append(found, variant{n, filepath.Join(dir, e.Name())})
		}
	}
	sort.Slice(found, func(i, j int) bool { return found[i].n < found[j].n })
	files := make([]string, len(found))
	for i, v := range found {
		files[i] = v.p
	}
	return files, nil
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
