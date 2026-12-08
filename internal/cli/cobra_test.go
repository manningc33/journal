package cli

import (
	"bytes"
	"context"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/manningc33/journal/internal/run"
)

var update = flag.Bool("update", false, "rewrite golden files")

// runOut runs the app and returns what it wrote to Out.
func runOut(t *testing.T, args ...string) string {
	t.Helper()
	app, _, _ := newApp(t)
	var out bytes.Buffer
	app.Out = &out
	if err := app.Run(context.Background(), args); err != nil {
		t.Fatalf("journal %v: %v", args, err)
	}
	return out.String()
}

func TestHelpGolden(t *testing.T) {
	cases := map[string][]string{
		"root":   {},
		"today":  {"today", "--help"},
		"commit": {"commit", "--help"},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			got := runOut(t, args...)
			golden := filepath.Join("testdata", "help-"+name+".golden")
			if *update {
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("help output changed (run `go test ./internal/cli -update`)\n--- got\n%s\n--- want\n%s", got, want)
			}
		})
	}
}

func TestHelpForms(t *testing.T) {
	root := runOut(t)
	for _, args := range [][]string{{"help"}, {"-h"}, {"--help"}} {
		if got := runOut(t, args...); got != root {
			t.Errorf("journal %v differs from bare `journal`", args)
		}
	}
	today := runOut(t, "today", "--help")
	for _, args := range [][]string{{"today", "-h"}, {"help", "today"}, {"today", "-1", "-h"}} {
		if got := runOut(t, args...); got != today {
			t.Errorf("journal %v differs from `journal today --help`", args)
		}
	}
}

func TestVersionForms(t *testing.T) {
	for _, args := range [][]string{{"version"}, {"--version"}} {
		if got := runOut(t, args...); got != Version+"\n" {
			t.Errorf("journal %v = %q, want %q", args, got, Version+"\n")
		}
	}
}

func TestTodayOffsetForms(t *testing.T) {
	cases := []struct {
		args []string
		days int
	}{
		{[]string{"-1"}, 1},
		{[]string{"-12"}, 12},
		{[]string{"-n", "-1"}, 1},
		{[]string{"-1", "-n"}, 1},
		{[]string{"--new", "-3"}, 3},
		{[]string{"-2", "-5"}, 5}, // last offset wins
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			app, dir, fake := newApp(t)
			if err := app.Run(context.Background(), append([]string{"today"}, tc.args...)); err != nil {
				t.Fatal(err)
			}
			d := time.Now().AddDate(0, 0, -tc.days)
			want := filepath.Join(dir, d.Format("2006"), strings.ToLower(d.Format("01-Jan")), strings.ToLower(d.Format("02-Mon"))+".md")
			if _, err := os.Stat(want); err != nil {
				t.Errorf("entry not created at %s: %v", want, err)
			}
			if len(fake.Calls) != 1 || fake.Calls[0].Args[len(fake.Calls[0].Args)-1] != want {
				t.Errorf("editor not opened on %s: %v", want, fake.Calls)
			}
		})
	}
}

func TestTodayRejectsUnknownFlag(t *testing.T) {
	app, _, fake := newApp(t)
	for _, arg := range []string{"-x", "--nope", "-1x", "-99999999999999999999"} {
		if err := app.Run(context.Background(), []string{"today", arg}); err == nil {
			t.Errorf("today %s: expected an error", arg)
		}
	}
	if len(fake.Calls) != 0 {
		t.Errorf("editor launched despite bad args: %v", fake.Calls)
	}
}

func TestCommitMessageKeepsDashWords(t *testing.T) {
	app, dir, fake := newApp(t)
	entryDir := filepath.Join(dir, "2026", "06-jun")
	if err := os.MkdirAll(entryDir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(entryDir, "28-sun.md")
	if err := os.WriteFile(file, []byte("# h\n\n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := app.Run(context.Background(), []string{"commit", file, "ran", "-5", "--fast", "-n"}); err != nil {
		t.Fatal(err)
	}
	last := fake.Calls[len(fake.Calls)-1]
	if got := last.Args[len(last.Args)-1]; got != "2026-06-28 ran -5 --fast -n" {
		t.Errorf("commit message = %q", got)
	}
}

// complete asks cobra's hidden completion entry point what it would suggest.
func complete(t *testing.T, args ...string) string {
	t.Helper()
	app := App{Runner: &run.Fake{}}
	var out bytes.Buffer
	app.Out, app.Err = &out, &out
	if err := app.Run(context.Background(), append([]string{"__complete"}, args...)); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestCompletion(t *testing.T) {
	// Directive 8 is ShellCompDirectiveFilterFileExt, 4 is NoFileComp.
	if got := complete(t, "commit", ""); !strings.HasPrefix(got, "md\n:8\n") {
		t.Errorf("commit file completion = %q, want the md extension filter", got)
	}
	if got := complete(t, "commit", "x.md", ""); !strings.HasPrefix(got, ":4\n") {
		t.Errorf("commit message completion = %q, want no file completion", got)
	}
	if got := complete(t, "today", "-"); !strings.Contains(got, "--new") {
		t.Errorf("today flag completion = %q, want --new", got)
	}
	if got := complete(t, ""); !strings.Contains(got, "today") || !strings.Contains(got, "commit") {
		t.Errorf("root completion = %q, want the subcommands", got)
	}
}

func TestCompletionScripts(t *testing.T) {
	for _, shell := range []string{"bash", "zsh", "fish", "powershell"} {
		if got := runOut(t, "completion", shell); !strings.Contains(got, "journal") {
			t.Errorf("completion %s produced no script", shell)
		}
	}
}
