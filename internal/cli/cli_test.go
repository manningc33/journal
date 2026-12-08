package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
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
	app := App{Out: io.Discard, Err: io.Discard, Runner: fake, ConfigPath: cfgPath, Now: func() time.Time { return testNow }}
	return app, journalDir, fake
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

func TestCommitStagesAllDayFiles(t *testing.T) {
	app, dir, fake := newApp(t)
	entryDir := filepath.Join(dir, "2026", "06-jun")
	if err := os.MkdirAll(entryDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"28-sun.md", "28-sun2.md", "28-sun3.md"} {
		if err := os.WriteFile(filepath.Join(entryDir, name), []byte("# h\n\n\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	target := filepath.Join(entryDir, "28-sun2.md")
	if err := app.Run(context.Background(), []string{"commit", target, "split", "entry"}); err != nil {
		t.Fatal(err)
	}

	var add *run.Call
	for i := range fake.Calls {
		if fake.Calls[i].Name == "git" && len(fake.Calls[i].Args) > 2 && fake.Calls[i].Args[2] == "add" {
			add = &fake.Calls[i]
		}
	}
	if add == nil {
		t.Fatal("no git add call")
	}
	staged := strings.Join(add.Args[3:], " ")
	for _, name := range []string{"28-sun.md", "28-sun2.md", "28-sun3.md"} {
		if !strings.Contains(staged, name) {
			t.Errorf("%s not staged; add args = %v", name, add.Args)
		}
	}

	// The message is appended only to the file being committed.
	body, _ := os.ReadFile(target)
	if !strings.Contains(string(body), "> split entry") {
		t.Errorf("append missing from target: %q", body)
	}
	other, _ := os.ReadFile(filepath.Join(entryDir, "28-sun.md"))
	if strings.Contains(string(other), "> split entry") {
		t.Errorf("message leaked into a sibling file")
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

func TestCommitReportsGitFailure(t *testing.T) {
	app, dir, fake := newApp(t)
	file := filepath.Join(dir, "2026", "06-jun", "28-sun.md")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("# h\n\n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// git add succeeds, git commit fails.
	fake.Handler = func(c run.Call) ([]byte, error) {
		if c.Name == "git" && c.Args[2] == "commit" {
			return []byte("nothing to commit"), errors.New("exit status 1")
		}
		return nil, nil
	}
	err := app.Run(context.Background(), []string{"commit", file, "msg"})
	if err == nil || !strings.Contains(err.Error(), "git commit") || !strings.Contains(err.Error(), "nothing to commit") {
		t.Errorf("error = %v, want the git commit failure with its output", err)
	}
	if len(fake.Find("git", "add")) != 1 {
		t.Errorf("git add should have run once: %+v", fake.Calls)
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

// With no editor in the config, the environment decides, read through App.Getenv.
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
