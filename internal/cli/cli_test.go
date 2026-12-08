package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/manningc33/journal/internal/run"
)

// testNow is the parity example from the original scripts: it must map to
// 2026/06-jun/28-sun.md with the header "# june 28, 2026 (sunday 16:43)".
// The fixed zone keeps the tests independent of the machine's timezone.
var testNow = time.Date(2026, 6, 28, 16, 43, 0, 0, time.FixedZone("test", -7*60*60))

func newApp(t *testing.T) (App, string, *run.Fake) {
	t.Helper()
	journalDir := t.TempDir()
	cfgPath := filepath.Join(t.TempDir(), "config.toml")
	// A TOML literal string, so Windows backslashes are not read as escapes.
	if err := os.WriteFile(cfgPath, []byte("journal_dir = '"+journalDir+"'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	fake := &run.Fake{}
	// By default every command succeeds and git says it is inside a repo.
	fake.Handler = func(c run.Call) ([]byte, error) {
		if c.Kind == "interactive" {
			return nil, fake.InteractiveErr
		}
		return inRepo(c)
	}
	app := App{Out: io.Discard, Err: io.Discard, Runner: fake, ConfigPath: cfgPath, Now: func() time.Time { return testNow }}
	return app, journalDir, fake
}

// inRepo answers git's "is this a work tree" question with yes and lets every
// other command succeed silently.
func inRepo(c run.Call) ([]byte, error) {
	if c.Name == "git" && slices.Contains(c.Args, "--is-inside-work-tree") {
		return []byte("true\n"), nil
	}
	return nil, nil
}

// writeEntry creates an entry file under the journal dir and returns its path.
func writeEntry(t *testing.T, dir, name string) string {
	t.Helper()
	file := filepath.Join(dir, "2026", "06-jun", name)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(entryBody), 0o644); err != nil {
		t.Fatal(err)
	}
	return file
}

const entryBody = "# h\n\nwords\n"

// commitMessages lists the messages of the git commits the fake saw.
func commitMessages(f *run.Fake) []string {
	var msgs []string
	for _, c := range f.Find("git", "commit") {
		msgs = append(msgs, c.Args[4])
	}
	return msgs
}

func TestTodayCreatesAndOpens(t *testing.T) {
	app, dir, fake := newApp(t)
	if err := app.Run(context.Background(), []string{"today"}); err != nil {
		t.Fatal(err)
	}

	want := filepath.Join(dir, "2026", "06-jun", "28-sun.md")
	body, err := os.ReadFile(want)
	if err != nil {
		t.Fatalf("entry not created: %v", err)
	}
	if string(body) != "# june 28, 2026 (sunday 16:43)\n\n\n" {
		t.Errorf("unexpected entry body: %q", body)
	}
	if len(fake.Calls) != 1 || fake.Calls[0].Name != "nvim" {
		t.Fatalf("editor not launched: %v", fake.Calls)
	}
	if got := fake.Calls[0].Args; len(got) != 2 || got[0] != "+3" || got[1] != want {
		t.Errorf("editor args = %v, want [+3 %s]", got, want)
	}
}

func TestTodayKeepsExistingEntry(t *testing.T) {
	app, dir, fake := newApp(t)
	file := filepath.Join(dir, "2026", "06-jun", "28-sun.md")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("already written\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := app.Run(context.Background(), []string{"today"}); err != nil {
		t.Fatal(err)
	}
	if body, _ := os.ReadFile(file); string(body) != "already written\n" {
		t.Errorf("existing entry was overwritten: %q", body)
	}
	if len(fake.Calls) != 1 {
		t.Errorf("editor not launched: %v", fake.Calls)
	}
}

func TestTodayOffsetSelectsPastDay(t *testing.T) {
	app, dir, _ := newApp(t)
	if err := app.Run(context.Background(), []string{"today", "-1"}); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, "2026", "06-jun", "27-sat.md")
	body, err := os.ReadFile(want)
	if err != nil {
		t.Fatalf("yesterday's entry not created: %v", err)
	}
	if string(body) != "# june 27, 2026 (saturday 16:43)\n\n\n" {
		t.Errorf("unexpected entry body: %q", body)
	}
}

func TestTodayOffsetCrossesMonthAndYear(t *testing.T) {
	app, dir, _ := newApp(t)
	app.Now = func() time.Time { return time.Date(2027, 1, 1, 0, 5, 0, 0, time.UTC) }
	if err := app.Run(context.Background(), []string{"today", "-1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "2026", "12-dec", "31-thu.md")); err != nil {
		t.Errorf("entry for the previous year not created: %v", err)
	}
}

func TestTodayNewCreatesVariants(t *testing.T) {
	app, dir, fake := newApp(t)
	for _, args := range [][]string{{"today"}, {"today", "-n"}, {"today", "-n"}} {
		if err := app.Run(context.Background(), args); err != nil {
			t.Fatal(err)
		}
	}

	entryDir := filepath.Join(dir, "2026", "06-jun")
	for i, name := range []string{"28-sun.md", "28-sun2.md", "28-sun3.md"} {
		if _, err := os.Stat(filepath.Join(entryDir, name)); err != nil {
			t.Errorf("expected %s to exist: %v", name, err)
		}
		if got := fake.Calls[i].Args[1]; got != filepath.Join(entryDir, name) {
			t.Errorf("run %d opened %s, want %s", i, got, name)
		}
	}
}

func TestTodayEditorFailure(t *testing.T) {
	app, _, fake := newApp(t)
	fake.InteractiveErr = errors.New("editor crashed")
	if err := app.Run(context.Background(), []string{"today"}); err == nil {
		t.Error("expected the editor's error to be returned")
	}
}

func TestCommitTouchesOnlyTheNamedFile(t *testing.T) {
	app, dir, fake := newApp(t)
	for _, name := range []string{"28-sun.md", "28-sun3.md"} {
		writeEntry(t, dir, name)
	}
	target := writeEntry(t, dir, "28-sun2.md")
	var out bytes.Buffer
	app.Out = &out
	if err := app.Run(context.Background(), []string{"commit", target, "split", "entry"}); err != nil {
		t.Fatal(err)
	}

	if body, _ := os.ReadFile(target); string(body) != entryBody+"\n\n> split entry\n" {
		t.Errorf("target = %q", body)
	}
	for _, name := range []string{"28-sun.md", "28-sun3.md"} {
		if body, _ := os.ReadFile(filepath.Join(filepath.Dir(target), name)); string(body) != entryBody {
			t.Errorf("sibling %s was changed: %q", name, body)
		}
	}
	for _, c := range fake.Calls {
		for _, arg := range c.Args {
			if strings.Contains(arg, "28-sun.md") || strings.Contains(arg, "28-sun3.md") {
				t.Errorf("a sibling entry was passed to %s: %v", c.Name, c.Args)
			}
		}
	}
	commit := fake.Find("git", "commit")
	want := []string{"-C", dir, "commit", "-m", "2026-06-28 split entry", "--only", "--", "2026/06-jun/28-sun2.md"}
	if len(commit) != 1 || !slices.Equal(commit[0].Args, want) {
		t.Errorf("commit calls = %v, want one with %v", commit, want)
	}
	if got, want := out.String(), "✓ committed 2026/06-jun/28-sun2.md: 2026-06-28 split entry\n"; !strings.HasSuffix(got, want) {
		t.Errorf("output = %q, want it to end with %q", got, want)
	}
}

func TestCommitVariantTag(t *testing.T) {
	cases := []struct {
		preset  string
		present []string
		file    string
		want    string
	}{
		{"off", []string{"28-sun.md", "28-sun2.md"}, "28-sun2.md", "2026-06-28 msg"},
		{"index", []string{"28-sun.md"}, "28-sun.md", "2026-06-28 msg"},
		{"index", []string{"28-sun.md", "28-sun2.md"}, "28-sun.md", "2026-06-28 [1] msg"},
		{"index", []string{"28-sun.md", "28-sun2.md"}, "28-sun2.md", "2026-06-28 [2] msg"},
		{"fraction", []string{"28-sun.md"}, "28-sun.md", "2026-06-28 msg"},
		{"fraction", []string{"28-sun.md", "28-sun2.md"}, "28-sun.md", "2026-06-28 [1/2] msg"},
		{"fraction", []string{"28-sun.md", "28-sun2.md"}, "28-sun2.md", "2026-06-28 [2/2] msg"},
		// A gap: the total is the highest number present, never below n.
		{"fraction", []string{"28-sun.md", "28-sun3.md"}, "28-sun3.md", "2026-06-28 [3/3] msg"},
		{"fraction", []string{"28-sun.md", "28-sun3.md"}, "28-sun.md", "2026-06-28 [1/3] msg"},
		// Other days and stray files do not count.
		{"fraction", []string{"28-sun.md", "27-sat.md", "28-sunday.md", "notes.txt"}, "28-sun.md", "2026-06-28 msg"},
	}
	for _, tc := range cases {
		t.Run(tc.preset+" "+strings.Join(tc.present, ",")+" "+tc.file, func(t *testing.T) {
			app, dir, fake := newApp(t)
			cfg := "journal_dir = '" + dir + "'\n[commit]\nvariant_tag = \"" + tc.preset + "\"\n"
			if err := os.WriteFile(app.ConfigPath, []byte(cfg), 0o644); err != nil {
				t.Fatal(err)
			}
			for _, name := range tc.present {
				writeEntry(t, dir, name)
			}
			file := filepath.Join(dir, "2026", "06-jun", tc.file)
			if err := app.Run(context.Background(), []string{"commit", file, "msg"}); err != nil {
				t.Fatal(err)
			}
			if got := commitMessages(fake); !slices.Equal(got, []string{tc.want}) {
				t.Errorf("commit messages = %q, want %q", got, tc.want)
			}
		})
	}
}

// Every failure after the append puts the entry back, so a rerun appends once.
func TestCommitRestoresEntryOnFailure(t *testing.T) {
	fail := func(match func(run.Call) bool) func(run.Call) ([]byte, error) {
		return func(c run.Call) ([]byte, error) {
			if match(c) {
				return []byte("it broke"), errors.New("exit status 1")
			}
			return inRepo(c)
		}
	}
	cases := map[string]func(run.Call) bool{
		"linter":       func(c run.Call) bool { return strings.HasSuffix(c.Name, "markdownlint-cli2") },
		"git ls-files": func(c run.Call) bool { return c.Name == "git" && c.Args[2] == "ls-files" },
		"git add":      func(c run.Call) bool { return c.Name == "git" && c.Args[2] == "add" },
		"git commit":   func(c run.Call) bool { return c.Name == "git" && c.Args[2] == "commit" },
	}
	for name, match := range cases {
		t.Run(name, func(t *testing.T) {
			app, dir, fake := newApp(t)
			file := writeEntry(t, dir, "28-sun.md")
			fake.Handler = fail(match)
			err := app.Run(context.Background(), []string{"commit", file, "msg"})
			if err == nil || !strings.Contains(err.Error(), "it broke") {
				t.Fatalf("error = %v, want the failure with its output", err)
			}
			if body, _ := os.ReadFile(file); string(body) != entryBody {
				t.Errorf("entry not restored: %q", body)
			}

			fake.Handler = inRepo
			if err := app.Run(context.Background(), []string{"commit", file, "msg"}); err != nil {
				t.Fatal(err)
			}
			if body, _ := os.ReadFile(file); string(body) != entryBody+"\n\n> msg\n" {
				t.Errorf("after the retry the entry is %q, want the message once", body)
			}
		})
	}
}

// A linter that rewrote the file before failing is undone as well.
func TestCommitRestoresLinterEdits(t *testing.T) {
	app, dir, fake := newApp(t)
	file := writeEntry(t, dir, "28-sun.md")
	fake.Handler = func(c run.Call) ([]byte, error) {
		if strings.HasSuffix(c.Name, "markdownlint-cli2") {
			if err := os.WriteFile(file, []byte("mangled"), 0o644); err != nil {
				t.Error(err)
			}
			return nil, errors.New("exit status 1")
		}
		return inRepo(c)
	}
	if err := app.Run(context.Background(), []string{"commit", file, "msg"}); err == nil {
		t.Fatal("expected the linter failure")
	}
	if body, _ := os.ReadFile(file); string(body) != entryBody {
		t.Errorf("entry not restored: %q", body)
	}
}

// Ctrl-C during git: the entry is restored and the index cleanup still runs.
func TestCommitRestoresAfterCancel(t *testing.T) {
	app, dir, fake := newApp(t)
	file := writeEntry(t, dir, "28-sun.md")
	ctx, cancel := context.WithCancel(context.Background())
	fake.Handler = func(c run.Call) ([]byte, error) {
		if c.Name == "git" && c.Args[2] == "commit" {
			cancel()
			return nil, context.Canceled
		}
		if c.Name == "git" && c.Args[2] == "rev-parse" && !slices.Contains(c.Args, "--is-inside-work-tree") {
			return nil, errors.New("exit status 1") // no commits yet
		}
		return inRepo(c)
	}
	if err := app.Run(ctx, []string{"commit", file, "msg"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if body, _ := os.ReadFile(file); string(body) != entryBody {
		t.Errorf("entry not restored: %q", body)
	}
	if len(fake.Find("git", "reset")) != 1 {
		t.Errorf("the intent-to-add was not undone: %v", fake.Calls)
	}
}

func TestCommitSaysWhenRestoreFails(t *testing.T) {
	app, dir, fake := newApp(t)
	file := writeEntry(t, dir, "28-sun.md")
	fake.Handler = func(c run.Call) ([]byte, error) {
		if strings.HasSuffix(c.Name, "markdownlint-cli2") {
			// Make the restore impossible.
			if err := os.Chmod(file, 0o444); err != nil {
				t.Error(err)
			}
			return nil, errors.New("exit status 1")
		}
		return inRepo(c)
	}
	t.Cleanup(func() { _ = os.Chmod(file, 0o644) })
	err := app.Run(context.Background(), []string{"commit", file, "msg"})
	if body, _ := os.ReadFile(file); string(body) == entryBody {
		t.Skip("read-only files are writable here (running as root?)")
	}
	if err == nil || !strings.Contains(err.Error(), "also failed to restore "+file) || !strings.Contains(err.Error(), "exit status 1") {
		t.Errorf("error = %v, want the linter failure and the failed restore", err)
	}
}

func TestCommitOutsideGitRepoLeavesEntryAlone(t *testing.T) {
	app, dir, fake := newApp(t)
	file := writeEntry(t, dir, "28-sun.md")
	fake.Handler = func(c run.Call) ([]byte, error) {
		if c.Name == "git" {
			return []byte("fatal: not a git repository"), errors.New("exit status 128")
		}
		return nil, nil
	}
	err := app.Run(context.Background(), []string{"commit", file, "msg"})
	if want := dir + " is not a git repository (run `git init` there first)"; err == nil || err.Error() != want {
		t.Errorf("error = %v, want %q", err, want)
	}
	if body, _ := os.ReadFile(file); string(body) != entryBody {
		t.Errorf("entry touched: %q", body)
	}
	if len(fake.Calls) != 1 {
		t.Errorf("expected only the repo check, calls = %v", fake.Calls)
	}
}

func TestCommitWithoutGitLeavesEntryAlone(t *testing.T) {
	app, dir, fake := newApp(t)
	file := writeEntry(t, dir, "28-sun.md")
	fake.NotFound = map[string]bool{"git": true}
	err := app.Run(context.Background(), []string{"commit", file, "msg"})
	if err == nil || !strings.Contains(err.Error(), "git not found on PATH") {
		t.Errorf("error = %v", err)
	}
	if body, _ := os.ReadFile(file); string(body) != entryBody || len(fake.Calls) != 0 {
		t.Errorf("entry touched or commands run: %q, %v", body, fake.Calls)
	}
}

// git wrote the commit and then failed: the entry must keep its message.
func TestCommitKeepsEntryWhenCommitWasRecorded(t *testing.T) {
	app, dir, fake := newApp(t)
	file := writeEntry(t, dir, "28-sun.md")
	head := "aaa\n"
	fake.Handler = func(c run.Call) ([]byte, error) {
		switch {
		case c.Name == "git" && c.Args[2] == "commit":
			head = "bbb\n"
			return nil, errors.New("signal: killed")
		case c.Name == "git" && c.Args[2] == "rev-parse" && !slices.Contains(c.Args, "--is-inside-work-tree"):
			return []byte(head), nil
		}
		return inRepo(c)
	}
	err := app.Run(context.Background(), []string{"commit", file, "msg"})
	if err == nil || !strings.Contains(err.Error(), "the commit was recorded") {
		t.Errorf("error = %v", err)
	}
	if body, _ := os.ReadFile(file); string(body) != entryBody+"\n\n> msg\n" {
		t.Errorf("entry = %q, want the message kept to match the commit", body)
	}
}

func TestTodayRejectsBadArg(t *testing.T) {
	app, _, _ := newApp(t)
	if err := app.Run(context.Background(), []string{"today", "garbage"}); err == nil {
		t.Error("expected error for bad argument")
	}
}

func TestCommitAppendsLintsAndCommits(t *testing.T) {
	app, dir, fake := newApp(t)

	entryDir := filepath.Join(dir, "2026", "06-jun")
	if err := os.MkdirAll(entryDir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(entryDir, "28-sun.md")
	if err := os.WriteFile(file, []byte("# header\n\n\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := app.Run(context.Background(), []string{"commit", file, "did", "stuff"}); err != nil {
		t.Fatal(err)
	}

	body, _ := os.ReadFile(file)
	if !strings.Contains(string(body), "> did stuff") {
		t.Errorf("message not appended: %q", body)
	}

	var lint, add, commit *run.Call
	for i := range fake.Calls {
		switch {
		case strings.HasSuffix(fake.Calls[i].Name, "markdownlint-cli2"):
			lint = &fake.Calls[i]
		case fake.Calls[i].Name == "git" && fake.Calls[i].Args[2] == "add":
			add = &fake.Calls[i]
		case fake.Calls[i].Name == "git" && fake.Calls[i].Args[2] == "commit":
			commit = &fake.Calls[i]
		}
	}
	if lint == nil || add == nil || commit == nil {
		t.Fatalf("missing steps; calls = %+v", fake.Calls)
	}
	if !slices.Contains(lint.Args, file) {
		t.Errorf("linter not run on the entry: %v", lint.Args)
	}
	if msg := commit.Args[4]; msg != "2026-06-28 did stuff" {
		t.Errorf("commit message = %q", msg)
	}
}

func TestCommitRequiresFileAndMessage(t *testing.T) {
	app, _, _ := newApp(t)
	if err := app.Run(context.Background(), []string{"commit", "only-file.md"}); err == nil {
		t.Error("expected error when message missing")
	}
}

func TestCommitRejectsNonEntryFile(t *testing.T) {
	app, dir, _ := newApp(t)
	bad := filepath.Join(dir, "notanentry.md")
	if err := os.WriteFile(bad, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := app.Run(context.Background(), []string{"commit", bad, "msg"}); err == nil {
		t.Error("expected error for file that doesn't match the layout")
	}
}

func TestUnknownCommand(t *testing.T) {
	app, _, _ := newApp(t)
	if err := app.Run(context.Background(), []string{"frobnicate"}); err == nil {
		t.Error("expected error for unknown command")
	}
}

func TestCommitRejectsEmptyMessage(t *testing.T) {
	app, dir, fake := newApp(t)
	file := filepath.Join(dir, "2026", "06-jun", "28-sun.md")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("# h\n\n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := app.Run(context.Background(), []string{"commit", file, "  "}); err == nil {
		t.Error("expected an error for a blank message")
	}
	if body, _ := os.ReadFile(file); string(body) != "# h\n\n\n" || len(fake.Calls) != 0 {
		t.Errorf("entry touched despite the error: %q, calls %v", body, fake.Calls)
	}
}

func TestCommitRejectsMissingFile(t *testing.T) {
	app, dir, _ := newApp(t)
	if err := app.Run(context.Background(), []string{"commit", filepath.Join(dir, "2026", "06-jun", "28-sun.md"), "msg"}); err == nil {
		t.Error("expected an error for a missing file")
	}
}

func TestBadConfigIsReported(t *testing.T) {
	app, _, _ := newApp(t)
	if err := os.WriteFile(app.ConfigPath, []byte("journal_dir = [not toml"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"today"}, {"commit", "x.md", "msg"}} {
		if err := app.Run(context.Background(), args); err == nil || !strings.Contains(err.Error(), "config") {
			t.Errorf("journal %v: error = %v, want a config error", args, err)
		}
	}
}

func TestTodayUsesEditorFromEnvironment(t *testing.T) {
	app, dir, fake := newApp(t)
	env := map[string]string{"VISUAL": "code --wait", "EDITOR": "vim"}
	app.Getenv = func(k string) string { return env[k] }
	if err := app.Run(context.Background(), []string{"today"}); err != nil {
		t.Fatal(err)
	}
	want := []string{"--wait", filepath.Join(dir, "2026", "06-jun", "28-sun.md")}
	if len(fake.Calls) != 1 || fake.Calls[0].Name != "code" || !reflect.DeepEqual(fake.Calls[0].Args, want) {
		t.Errorf("calls = %+v, want code %v", fake.Calls, want)
	}
}
