package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/manningc33/journal/internal/config"
	"github.com/manningc33/journal/internal/run"
)

// freshApp is an App with no config file and no journal dir yet. Its fake
// git reports "not a repository" until `git init` has run.
func freshApp(t *testing.T) (app App, cfgPath string, out *bytes.Buffer, fake *run.Fake) {
	t.Helper()
	cfgPath = filepath.Join(t.TempDir(), "conf", "journal", "config.toml")
	out = &bytes.Buffer{}
	fake = &run.Fake{}
	inited := false
	fake.Handler = func(c run.Call) ([]byte, error) {
		switch {
		case c.Name == "git" && slices.Contains(c.Args, "init"):
			inited = true
			return nil, nil
		case c.Name == "git" && slices.Contains(c.Args, "--is-inside-work-tree"):
			if inited {
				return []byte("true\n"), nil
			}
			return []byte("fatal: not a git repository"), errors.New("exit status 128")
		}
		return nil, nil
	}
	app = App{Out: out, Err: out, Runner: fake, ConfigPath: cfgPath, Now: func() time.Time { return testNow }}
	return app, cfgPath, out, fake
}

func TestInitWithDir(t *testing.T) {
	app, cfgPath, out, fake := freshApp(t)
	dir := filepath.Join(t.TempDir(), "notes", "journal")

	if err := app.Run(context.Background(), []string{"init", dir}); err != nil {
		t.Fatal(err)
	}
	want := "✓ created " + dir + "\n" +
		"✓ initialized a git repository in " + dir + "\n" +
		"✓ wrote a starter config to " + cfgPath + "\n" +
		"\nNext: run `journal today` to write your first entry, and `journal doctor` to check the setup.\n"
	if out.String() != want {
		t.Errorf("output =\n%s\nwant\n%s", out, want)
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Errorf("journal dir not created: %v", err)
	}
	inits := fake.Find("git", "init")
	if len(inits) != 1 || !slices.Equal(inits[0].Args, []string{"-C", dir, "init", "-q"}) {
		t.Errorf("git init calls = %v", inits)
	}
	if got := read(t, cfgPath); got != config.ExampleWithDir(dir) {
		t.Errorf("config is not the starter example pointed at %s:\n%s", dir, got)
	}
	cfg, err := app.config()
	if err != nil || cfg.JournalDir != dir {
		t.Fatalf("written config: journal_dir %q, err %v", cfg.JournalDir, err)
	}

	// A second run changes nothing and says so.
	out.Reset()
	before := read(t, cfgPath)
	if err := app.Run(context.Background(), []string{"init", dir}); err != nil {
		t.Fatal(err)
	}
	want = "- " + dir + " already exists\n" +
		"- " + dir + " is already inside a git repository\n" +
		"- config " + cfgPath + " already exists, left as it is\n" +
		"\nNext: run `journal today` to write your first entry, and `journal doctor` to check the setup.\n"
	if out.String() != want {
		t.Errorf("second run output =\n%s\nwant\n%s", out, want)
	}
	if len(fake.Find("git", "init")) != 1 {
		t.Error("git init ran again")
	}
	if read(t, cfgPath) != before {
		t.Error("config was rewritten")
	}

	// A plain `init` follows the existing config.
	out.Reset()
	if err := app.Run(context.Background(), []string{"init"}); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "- "+dir+" already exists\n") {
		t.Errorf("plain init output =\n%s", out)
	}
}

func TestInitWithoutDirUsesTheDefault(t *testing.T) {
	app, cfgPath, _, _ := freshApp(t)
	home := t.TempDir()
	app.Getenv = func(k string) string {
		if k == "HOME" || k == "USERPROFILE" {
			return home
		}
		return ""
	}
	if err := app.Run(context.Background(), []string{"init"}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(home, "journal")); err != nil || !info.IsDir() {
		t.Errorf("default journal dir not created: %v", err)
	}
	if got := read(t, cfgPath); got != config.Example() {
		t.Errorf("config is not the unmodified starter example:\n%s", got)
	}
}

func TestInitRefusesToRepointAnExistingConfig(t *testing.T) {
	app, cfgPath, out, fake := freshApp(t)
	first := filepath.Join(t.TempDir(), "first")
	if err := app.Run(context.Background(), []string{"init", first}); err != nil {
		t.Fatal(err)
	}
	before := read(t, cfgPath)
	out.Reset()

	second := filepath.Join(t.TempDir(), "second")
	err := app.Run(context.Background(), []string{"init", second})
	if err == nil || !strings.Contains(err.Error(), "already sets journal_dir to "+first) || !strings.Contains(err.Error(), second) {
		t.Fatalf("error = %v", err)
	}
	if out.Len() != 0 {
		t.Errorf("init did something before stopping: %s", out)
	}
	if _, err := os.Stat(second); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s was created", second)
	}
	if read(t, cfgPath) != before || len(fake.Find("git", "init")) != 1 {
		t.Error("config or repository was touched")
	}
}

func TestInitInsideExistingRepoSkipsGitInit(t *testing.T) {
	app, _, out, fake := freshApp(t)
	fake.Handler = inRepo
	dir := filepath.Join(t.TempDir(), "journal")
	if err := app.Run(context.Background(), []string{"init", dir}); err != nil {
		t.Fatal(err)
	}
	if len(fake.Find("git", "init")) != 0 {
		t.Error("git init ran inside an existing repository")
	}
	if !strings.Contains(out.String(), "- "+dir+" is already inside a git repository\n") {
		t.Errorf("output =\n%s", out)
	}
}

func TestInitFailures(t *testing.T) {
	t.Run("no git", func(t *testing.T) {
		app, cfgPath, _, fake := freshApp(t)
		fake.NotFound = map[string]bool{"git": true}
		err := app.Run(context.Background(), []string{"init", filepath.Join(t.TempDir(), "j")})
		if err == nil || !strings.Contains(err.Error(), "git not found on PATH") {
			t.Fatalf("error = %v", err)
		}
		if _, err := os.Stat(cfgPath); !errors.Is(err, os.ErrNotExist) {
			t.Error("config written although init failed")
		}
	})
	t.Run("git init fails", func(t *testing.T) {
		app, _, _, fake := freshApp(t)
		fake.Handler = func(run.Call) ([]byte, error) { return []byte("boom"), errors.New("exit status 1") }
		err := app.Run(context.Background(), []string{"init", filepath.Join(t.TempDir(), "j")})
		if err == nil || !strings.Contains(err.Error(), "git init: exit status 1: boom") {
			t.Fatalf("error = %v", err)
		}
	})
	t.Run("broken config", func(t *testing.T) {
		app, cfgPath, _, fake := freshApp(t)
		if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(cfgPath, []byte("nope = 1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		err := app.Run(context.Background(), []string{"init"})
		if err == nil || !strings.Contains(err.Error(), "unknown key: nope") {
			t.Fatalf("error = %v", err)
		}
		if len(fake.Calls) != 0 {
			t.Errorf("init ran commands with a broken config: %v", fake.Calls)
		}
	})
	t.Run("too many args", func(t *testing.T) {
		app, _, _, _ := freshApp(t)
		if err := app.Run(context.Background(), []string{"init", "a", "b"}); err == nil {
			t.Fatal("expected an error")
		}
	})
}
