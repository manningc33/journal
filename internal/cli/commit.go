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
	"github.com/manningc33/journal/internal/editor"
	"github.com/manningc33/journal/internal/entry"
	"github.com/manningc33/journal/internal/linter"
	"github.com/manningc33/journal/internal/vcs"
)

func newCommitCmd(a App) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "commit [file.md] [message]",
		Short: "Append a message to an entry, lint it and git-commit it",
		Long: `Appends <message> to the entry, lints it, and commits it with the date
taken from the file's path.

Both arguments are optional:
  - With no file, today's entry is committed. If today has several entries,
    the one with uncommitted changes is used; if that does not single one
    out, the entries are listed so you can name the file.
  - With no message, your editor opens to write one.

The first argument is the file if it names an existing file. If it does not
exist but looks like a path (it contains a path separator or ends in .md),
the command fails. Otherwise every argument is message text. To start a
message with a dash and no file, put -- first: journal commit -- -5 pushups

Only that one file is committed: other entries for the same day and anything
else staged or modified in the journal repository are left as they are.
If linting or the commit fails, the entry is restored, so the command can be
run again.`,
		Example: `  journal commit 2026/06-jun/28-sun.md wrote about the trip
  journal commit wrote about the trip     today's entry
  journal commit                          today's entry, message from the editor`,
		DisableFlagsInUseLine: true,
		ValidArgsFunction: func(_ *cobra.Command, args []string, _ string) ([]string, cobra.ShellCompDirective) {
			if len(args) == 0 {
				return []string{"md"}, cobra.ShellCompDirectiveFilterFileExt
			}
			return nil, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.commit(cmd.Context(), args)
		},
	}
	// Everything after the file is message text, even words that start with a dash.
	cmd.Flags().SetInterspersed(false)
	return cmd
}

// splitCommitArgs decides whether the first argument is the entry file.
// file is "" when it is not, meaning today's entry.
func splitCommitArgs(args []string) (file string, message []string, err error) {
	if len(args) == 0 {
		return "", nil, nil
	}
	first := args[0]
	info, statErr := os.Stat(first)
	switch {
	case statErr == nil && !info.IsDir():
		return first, args[1:], nil
	case looksLikePath(first):
		if statErr == nil {
			return "", nil, fmt.Errorf("file %s: is a directory", first)
		}
		return "", nil, fmt.Errorf("file %s: %w", first, statErr)
	}
	return "", args, nil
}

func looksLikePath(s string) bool {
	return strings.ContainsAny(s, `/`+string(filepath.Separator)) || strings.EqualFold(filepath.Ext(s), ".md")
}

// commit appends a message to one existing entry, lints it and records a git
// commit of that file alone, dated from the entry's path. If anything fails
// after the append, the file is put back so the command can simply be rerun.
//
// args is [file] [message...]; see splitCommitArgs. No file means today's
// entry, and no message words means the message comes from the editor.
func (a App) commit(ctx context.Context, args []string) error {
	cfg, err := a.config()
	if err != nil {
		return err
	}
	file, words, err := splitCommitArgs(args)
	if err != nil {
		return err
	}
	message := strings.TrimSpace(strings.Join(words, " "))
	if len(words) > 0 && message == "" {
		return errors.New("commit message is empty")
	}
	// Everything that can fail cheaply happens before the file is touched.
	var repo *vcs.Repo
	if file == "" {
		if repo, err = vcs.Open(ctx, a.Runner, cfg.JournalDir); err != nil {
			return err
		}
		if file, err = a.todaysEntry(ctx, cfg, repo); err != nil {
			return err
		}
	}
	if _, err := os.Stat(file); err != nil {
		return fmt.Errorf("file %s: %w", file, err)
	}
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
	if repo == nil {
		if repo, err = vcs.Open(ctx, a.Runner, cfg.JournalDir); err != nil {
			return err
		}
	}
	original, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	// The message is read last of the checks, so nobody writes one only to
	// be told the entry cannot be committed.
	if len(words) == 0 {
		if message, err = a.editMessage(ctx, cfg, rel); err != nil {
			return err
		}
	}
	commitMsg := datefmt.Format(cfg.Format.Commit, date) + " " + tag + message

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

// todaysEntry picks the entry `commit` uses when no file is named: today's
// only entry, or the one of several that has uncommitted changes.
func (a App) todaysEntry(ctx context.Context, cfg config.Config, repo *vcs.Repo) (string, error) {
	canonical := entry.For(cfg.JournalDir, a.now(), cfg.Format)
	entries, _, err := dayEntries(canonical.Dir, filepath.Base(canonical.Path))
	if err != nil {
		return "", err
	}
	switch len(entries) {
	case 0:
		return "", fmt.Errorf("no entry for today (%s); run `journal today` first", canonical.Path)
	case 1:
		return entries[0], nil
	}

	var changed []string
	for _, p := range entries {
		rel, err := filepath.Rel(cfg.JournalDir, p)
		if err != nil {
			return "", err
		}
		dirty, err := repo.Changed(ctx, filepath.ToSlash(rel))
		if err != nil {
			return "", err
		}
		if dirty {
			changed = append(changed, p)
		}
	}
	switch len(changed) {
	case 1:
		return changed[0], nil
	case 0:
		return "", fmt.Errorf("today has %d entries and none has uncommitted changes; name the one to commit:\n  %s",
			len(entries), strings.Join(entries, "\n  "))
	}
	return "", fmt.Errorf("today has %d entries with uncommitted changes; name the one to commit:\n  %s",
		len(changed), strings.Join(changed, "\n  "))
}

// messageTemplate is what the editor shows when asking for a commit message.
const messageTemplate = `
# Commit message for %s.
# Lines starting with '#' are ignored, and the rest is joined into one line.
# Leave the message empty to cancel.
`

// editMessage asks for the commit message in the editor, git-style.
func (a App) editMessage(ctx context.Context, cfg config.Config, rel string) (string, error) {
	f, err := os.CreateTemp("", "journal-commit-*.txt")
	if err != nil {
		return "", err
	}
	name := f.Name()
	defer os.Remove(name) //nolint:errcheck // best effort, it is a temp file
	if _, err := fmt.Fprintf(f, messageTemplate, rel); err != nil {
		_ = f.Close()
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}

	if err := editor.OpenPlain(ctx, a.Runner, cfg.Editor, a.getenv, name); err != nil {
		return "", fmt.Errorf("editor: %w", err)
	}
	body, err := os.ReadFile(name)
	if err != nil {
		return "", err
	}
	message := cleanMessage(string(body))
	if message == "" {
		return "", errors.New("empty commit message; nothing was committed")
	}
	return message, nil
}

// cleanMessage drops comment lines and joins what is left into one line.
func cleanMessage(body string) string {
	var parts []string
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts = append(parts, line)
	}
	return strings.Join(parts, " ")
}

// variantTag returns the "[n] " or "[n/total] " commit message tag for the
// entry named base, or "" when the preset is off or the day has one entry.
// total is the highest variant number present, so gaps cannot give [3/2].
func variantTag(preset, dir, canonicalBase, base string) (string, error) {
	if preset != config.VariantTagIndex && preset != config.VariantTagFraction {
		return "", nil
	}
	_, nums, err := dayEntries(dir, canonicalBase)
	if err != nil {
		return "", err
	}
	n, ok := entry.VariantNum(base, canonicalBase)
	if !ok || len(nums) < 2 {
		return "", nil
	}
	if preset == config.VariantTagFraction {
		return fmt.Sprintf("[%d/%d] ", n, nums[len(nums)-1]), nil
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
