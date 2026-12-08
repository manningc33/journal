// Package vcs wraps the git operations used to record a journal entry.
package vcs

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/manningc33/journal/internal/run"
)

type Repo struct {
	r   run.Runner
	dir string
}

func Open(ctx context.Context, r run.Runner, dir string) (*Repo, error) {
	if _, err := r.LookPath("git"); err != nil {
		return nil, fmt.Errorf("git not found on PATH: %w", err)
	}
	g := &Repo{r: r, dir: dir}
	out, err := g.git(ctx, "rev-parse", "--is-inside-work-tree")
	if err != nil || strings.TrimSpace(string(out)) != "true" {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%s is not a git repository (run `git init` there first)", dir)
	}
	return g, nil
}

// Init makes dir a git repository unless it is already inside a work tree.
// created reports whether `git init` ran.
func Init(ctx context.Context, r run.Runner, dir string) (created bool, err error) {
	if _, err := r.LookPath("git"); err != nil {
		return false, fmt.Errorf("git not found on PATH: %w", err)
	}
	g := &Repo{r: r, dir: dir}
	if out, err := g.git(ctx, "rev-parse", "--is-inside-work-tree"); err == nil && strings.TrimSpace(string(out)) == "true" {
		return false, nil
	}
	if out, err := g.git(ctx, "init", "-q"); err != nil {
		return false, fmt.Errorf("git init: %w: %s", err, out)
	}
	return true, nil
}

// Root is the top directory of the work tree, or "" if git cannot say.
func (g *Repo) Root(ctx context.Context) string {
	out, err := g.git(ctx, "rev-parse", "--show-toplevel")
	if err != nil {
		return ""
	}
	return filepath.FromSlash(strings.TrimSpace(string(out)))
}

// Identity reports whether git knows who the committer is. dir may be "" to
// ask outside any repository. Without an identity every commit fails.
func Identity(ctx context.Context, r run.Runner, dir string) error {
	args := []string{"var", "GIT_COMMITTER_IDENT"}
	if dir != "" {
		args = append([]string{"-C", dir}, args...)
	}
	_, err := r.Capture(ctx, "git", args...)
	return err
}

// Changed reports whether path, given relative to the repo's directory, has
// uncommitted changes: it is untracked, modified or staged.
func (g *Repo) Changed(ctx context.Context, path string) (bool, error) {
	out, err := g.git(ctx, "status", "--porcelain", "--untracked-files=all", "--", path)
	if err != nil {
		return false, fmt.Errorf("git status: %w: %s", err, out)
	}
	return len(strings.TrimSpace(string(out))) > 0, nil
}

// CommitFile commits path, given relative to the repo's directory, and
// nothing else: whatever else is staged or modified stays as it was. The
// commit holds the file as it is on disk, including for an untracked or
// partially staged file.
//
// committed reports whether a commit was recorded. It can be true alongside
// an error when git failed only after writing the commit. When it is false
// the index is left as it was before the call.
func (g *Repo) CommitFile(ctx context.Context, message, path string) (committed bool, err error) {
	// Cleanup and the checks after a failure must run even once ctx is cancelled.
	bg := context.WithoutCancel(ctx)

	listed, err := g.git(ctx, "ls-files", "--", path)
	if err != nil {
		return false, fmt.Errorf("git ls-files: %w: %s", err, listed)
	}
	untracked := len(strings.TrimSpace(string(listed))) == 0
	before := g.head(bg)

	if untracked {
		// `git commit -- <path>` only accepts paths the index knows about.
		if out, err := g.git(ctx, "add", "--intent-to-add", "--", path); err != nil {
			return false, fmt.Errorf("git add: %w: %s", err, out)
		}
	}
	out, err := g.git(ctx, "commit", "-m", message, "--only", "--", path)
	if err == nil {
		return true, nil
	}
	err = fmt.Errorf("git commit: %w: %s", err, out)
	if after := g.head(bg); after != "" && after != before {
		return true, err
	}
	if untracked {
		if out, rerr := g.git(bg, "reset", "-q", "--", path); rerr != nil {
			return false, fmt.Errorf("%w\nalso failed to unstage %s: %w: %s", err, path, rerr, out)
		}
	}
	return false, err
}

// head is "" on a branch with no commits yet.
func (g *Repo) head(ctx context.Context) string {
	out, err := g.git(ctx, "rev-parse", "-q", "--verify", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func (g *Repo) git(ctx context.Context, args ...string) ([]byte, error) {
	return g.r.Capture(ctx, "git", append([]string{"-C", g.dir}, args...)...)
}
