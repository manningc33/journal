package vcs

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/manningc33/journal/internal/run"
)

// git scripts a fake git by subcommand; those not listed succeed with no output.
type git map[string]struct {
	out string
	err error
}

func (g git) fake() *run.Fake {
	return &run.Fake{Handler: func(c run.Call) ([]byte, error) {
		res := g[c.Args[2]]
		return []byte(res.out), res.err
	}}
}

func subcommands(f *run.Fake) []string {
	var subs []string
	for _, c := range f.Calls {
		subs = append(subs, c.Args[2])
	}
	return subs
}

var inRepo = git{"rev-parse": {out: "true\n"}}

func TestOpen(t *testing.T) {
	ctx := context.Background()
	if _, err := Open(ctx, inRepo.fake(), "/repo"); err != nil {
		t.Errorf("inside a work tree: %v", err)
	}

	for name, g := range map[string]git{
		"not a repo":      {"rev-parse": {out: "fatal: not a git repository", err: errors.New("exit status 128")}},
		"inside .git dir": {"rev-parse": {out: "false\n"}},
	} {
		_, err := Open(ctx, g.fake(), "/repo")
		if err == nil || !strings.Contains(err.Error(), "/repo is not a git repository") || !strings.Contains(err.Error(), "git init") {
			t.Errorf("%s: error = %v", name, err)
		}
	}

	missing := &run.Fake{NotFound: map[string]bool{"git": true}}
	if _, err := Open(ctx, missing, "/repo"); err == nil || !strings.Contains(err.Error(), "git not found") {
		t.Errorf("git missing: error = %v", err)
	}
	if len(missing.Calls) != 0 {
		t.Errorf("git was run despite being missing: %v", missing.Calls)
	}
}

func open(t *testing.T, f *run.Fake) *Repo {
	t.Helper()
	repo, err := Open(context.Background(), f, "/repo")
	if err != nil {
		t.Fatal(err)
	}
	f.Calls = nil
	return repo
}

func TestCommitFileTracked(t *testing.T) {
	f := git{"rev-parse": {out: "true\n"}, "ls-files": {out: "a.md\n"}}.fake()
	committed, err := open(t, f).CommitFile(context.Background(), "2026-06-28 hi", "a.md")
	if err != nil || !committed {
		t.Fatalf("committed = %v, err = %v", committed, err)
	}
	if got := subcommands(f); !slices.Equal(got, []string{"ls-files", "rev-parse", "commit"}) {
		t.Errorf("git subcommands = %v", got)
	}
	want := []string{"-C", "/repo", "commit", "-m", "2026-06-28 hi", "--only", "--", "a.md"}
	if got := f.Find("git", "commit")[0].Args; !slices.Equal(got, want) {
		t.Errorf("commit args = %v, want %v", got, want)
	}
}

func TestCommitFileUntrackedIsAddedFirst(t *testing.T) {
	f := inRepo.fake()
	if _, err := open(t, f).CommitFile(context.Background(), "m", "a.md"); err != nil {
		t.Fatal(err)
	}
	if got := subcommands(f); !slices.Equal(got, []string{"ls-files", "rev-parse", "add", "commit"}) {
		t.Errorf("git subcommands = %v", got)
	}
	want := []string{"-C", "/repo", "add", "--intent-to-add", "--", "a.md"}
	if got := f.Find("git", "add")[0].Args; !slices.Equal(got, want) {
		t.Errorf("add args = %v, want %v", got, want)
	}
}

func TestCommitFileFailureUnstagesUntracked(t *testing.T) {
	f := git{
		"rev-parse": {out: "true\n"},
		"commit":    {out: "hook said no", err: errors.New("exit status 1")},
	}.fake()
	committed, err := open(t, f).CommitFile(context.Background(), "m", "a.md")
	if committed || err == nil || !strings.Contains(err.Error(), "hook said no") {
		t.Fatalf("committed = %v, err = %v", committed, err)
	}
	want := []string{"-C", "/repo", "reset", "-q", "--", "a.md"}
	resets := f.Find("git", "reset")
	if len(resets) != 1 || !slices.Equal(resets[0].Args, want) {
		t.Errorf("reset calls = %v, want one with %v", resets, want)
	}
}

func TestCommitFileFailureLeavesTrackedIndexAlone(t *testing.T) {
	f := git{
		"rev-parse": {out: "true\n"},
		"ls-files":  {out: "a.md\n"},
		"commit":    {err: errors.New("exit status 1")},
	}.fake()
	if committed, err := open(t, f).CommitFile(context.Background(), "m", "a.md"); committed || err == nil {
		t.Fatalf("committed = %v, err = %v", committed, err)
	}
	if calls := append(f.Find("git", "reset"), f.Find("git", "add")...); len(calls) != 0 {
		t.Errorf("index touched for a tracked file: %v", calls)
	}
}

func TestCommitFileReportsFailedUnstage(t *testing.T) {
	f := git{
		"rev-parse": {out: "true\n"},
		"commit":    {err: errors.New("exit status 1")},
		"reset":     {out: "index locked", err: errors.New("exit status 128")},
	}.fake()
	_, err := open(t, f).CommitFile(context.Background(), "m", "a.md")
	if err == nil || !strings.Contains(err.Error(), "also failed to unstage a.md") || !strings.Contains(err.Error(), "index locked") {
		t.Errorf("error = %v", err)
	}
}

func TestCommitFileDetectsRecordedCommit(t *testing.T) {
	heads := []string{"true\n", "aaa\n", "bbb\n"} // Open, before, after
	f := &run.Fake{}
	f.Handler = func(c run.Call) ([]byte, error) {
		switch c.Args[2] {
		case "rev-parse":
			out := heads[0]
			heads = heads[1:]
			return []byte(out), nil
		case "commit":
			return nil, errors.New("signal: killed")
		}
		return nil, nil
	}
	committed, err := open(t, f).CommitFile(context.Background(), "m", "a.md")
	if !committed || err == nil {
		t.Errorf("committed = %v, err = %v; want a recorded commit and the error", committed, err)
	}
	if len(f.Find("git", "reset")) != 0 {
		t.Error("index reset after a recorded commit")
	}
}

func TestCommitFileCleansUpAfterCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	f := &run.Fake{}
	var cleanupErr error
	f.Handler = func(c run.Call) ([]byte, error) {
		switch c.Args[2] {
		case "rev-parse":
			if slices.Contains(c.Args, "--is-inside-work-tree") {
				return []byte("true\n"), nil
			}
			return nil, errors.New("exit status 1") // no commits yet
		case "commit":
			cancel()
			return nil, context.Canceled
		}
		return nil, nil
	}
	repo := open(t, f)
	repo.r = ctxRecorder{f, func(ctx context.Context, c run.Call) {
		if c.Args[2] == "reset" {
			cleanupErr = ctx.Err()
		}
	}}
	if committed, err := repo.CommitFile(ctx, "m", "a.md"); committed || err == nil {
		t.Fatalf("committed = %v, err = %v", committed, err)
	}
	if len(f.Find("git", "reset")) != 1 {
		t.Fatal("no reset after a cancelled commit")
	}
	if cleanupErr != nil {
		t.Errorf("reset ran with a dead context: %v", cleanupErr)
	}
}

type ctxRecorder struct {
	*run.Fake
	see func(context.Context, run.Call)
}

func (r ctxRecorder) Capture(ctx context.Context, name string, args ...string) ([]byte, error) {
	r.see(ctx, run.Call{Name: name, Args: args})
	return r.Fake.Capture(ctx, name, args...)
}

func TestInit(t *testing.T) {
	ctx := context.Background()

	// Already inside a work tree: nothing to do.
	f := inRepo.fake()
	if created, err := Init(ctx, f, "/repo"); err != nil || created {
		t.Errorf("Init inside a repo = %v, %v; want false, nil", created, err)
	}
	if got := subcommands(f); !slices.Equal(got, []string{"rev-parse"}) {
		t.Errorf("git calls = %v", got)
	}

	// Not a repository yet.
	f = git{"rev-parse": {out: "fatal: not a git repository", err: errors.New("exit status 128")}}.fake()
	if created, err := Init(ctx, f, "/repo"); err != nil || !created {
		t.Errorf("Init outside a repo = %v, %v; want true, nil", created, err)
	}
	if got := f.Calls[1].Args; !slices.Equal(got, []string{"-C", "/repo", "init", "-q"}) {
		t.Errorf("init call = %v", got)
	}

	f = git{"rev-parse": {err: errors.New("exit status 128")}, "init": {out: "denied", err: errors.New("exit status 1")}}.fake()
	if _, err := Init(ctx, f, "/repo"); err == nil || !strings.Contains(err.Error(), "git init: exit status 1: denied") {
		t.Errorf("Init error = %v", err)
	}

	f = inRepo.fake()
	f.NotFound = map[string]bool{"git": true}
	if _, err := Init(ctx, f, "/repo"); err == nil || !strings.Contains(err.Error(), "git not found on PATH") || len(f.Calls) != 0 {
		t.Errorf("Init without git = %v, calls %v", err, f.Calls)
	}
}

func TestChanged(t *testing.T) {
	ctx := context.Background()
	for out, want := range map[string]bool{"": false, "\n": false, "?? a.md\n": true, " M a.md\n": true, "A  a.md\n": true} {
		f := git{"rev-parse": {out: "true\n"}, "status": {out: out}}.fake()
		repo, err := Open(ctx, f, "/repo")
		if err != nil {
			t.Fatal(err)
		}
		got, err := repo.Changed(ctx, "2026/a.md")
		if err != nil || got != want {
			t.Errorf("Changed with status %q = %v, %v; want %v", out, got, err, want)
		}
		// Untracked files inside an untracked directory must be listed singly.
		want := []string{"-C", "/repo", "status", "--porcelain", "--untracked-files=all", "--", "2026/a.md"}
		if got := f.Calls[len(f.Calls)-1].Args; !slices.Equal(got, want) {
			t.Errorf("status call = %v", got)
		}
	}

	f := git{"rev-parse": {out: "true\n"}, "status": {out: "fatal", err: errors.New("exit status 128")}}.fake()
	repo, err := Open(ctx, f, "/repo")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Changed(ctx, "a.md"); err == nil || !strings.Contains(err.Error(), "git status") {
		t.Errorf("Changed error = %v", err)
	}
}
