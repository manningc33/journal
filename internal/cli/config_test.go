package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/manningc33/journal/internal/config"
	"github.com/manningc33/journal/internal/run"
)

// show names the file it reads, whether or not that file exists.
func TestConfigShowNamesTheFile(t *testing.T) {
	app, cfgPath, out, _ := freshApp(t)
	show := func() string {
		t.Helper()
		out.Reset()
		if err := app.Run(context.Background(), []string{"config", "show"}); err != nil {
			t.Fatal(err)
		}
		first, rest, _ := strings.Cut(out.String(), "\n")
		if !strings.HasPrefix(rest, "\njournal_dir = ") {
			t.Errorf("after the first line: %q", rest)
		}
		return first
	}
	missing := " (not found, these are the defaults)"
	if got, want := show(), "# "+cfgPath+missing; got != want {
		t.Errorf("first line = %q, want %q", got, want)
	}
	writeConfig(t, cfgPath, "journal_dir = '"+t.TempDir()+"'\n")
	if got, want := show(), "# "+cfgPath; got != want {
		t.Errorf("first line = %q, want %q", got, want)
	}

	// Without an explicit path it follows XDG_CONFIG_HOME, then the home dir,
	// which is written as ~.
	xdg, home := t.TempDir(), t.TempDir()
	env := map[string]string{"XDG_CONFIG_HOME": xdg, "HOME": home, "USERPROFILE": home}
	app.ConfigPath = ""
	app.Getenv = func(k string) string { return env[k] }
	if got, want := show(), "# "+filepath.Join(xdg, "journal", "config.toml")+missing; got != want {
		t.Errorf("first line = %q, want %q", got, want)
	}
	delete(env, "XDG_CONFIG_HOME")
	if got, want := show(), "# "+filepath.Join("~", ".config", "journal", "config.toml")+missing; got != want {
		t.Errorf("first line = %q, want %q", got, want)
	}
}

func TestConfigShowRoundTrips(t *testing.T) {
	for name, body := range map[string]string{
		"defaults": "",
		"custom": `[editor]
cmd = "code"
args = ["--wait", "{file}:{line}"]
[entry]
header = "# %A, %F"
path_case = "keep"
header_case = "lower"
[commit]
date = "%F:"
append = "\n---\n{message}\n"
numbering = "fraction"
[commit.formatter]
enabled = false
`,
		"empty args": "[editor]\nargs = []\n",
	} {
		t.Run(name, func(t *testing.T) {
			app, cfgPath, out, _ := freshApp(t)
			dir := t.TempDir()
			writeConfig(t, cfgPath, "journal_dir = '"+dir+"'\n"+body)
			want, err := app.config()
			if err != nil {
				t.Fatal(err)
			}
			if err := app.Run(context.Background(), []string{"config", "show"}); err != nil {
				t.Fatal(err)
			}
			shown := out.String()
			if !strings.Contains(shown, `numbering = "`+want.Commit.Numbering+`"`) {
				t.Errorf("show lacks commit.numbering:\n%s", shown)
			}
			again := filepath.Join(t.TempDir(), "config.toml")
			writeConfig(t, again, shown)
			got, err := config.Load(again, func(string) string { return "" })
			if err != nil {
				t.Fatalf("shown config does not load: %v\n%s", err, shown)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("shown config loads as %+v, want %+v\n%s", got, want, shown)
			}
		})
	}
}

func TestConfigShowReportsBrokenConfig(t *testing.T) {
	app, cfgPath, out, _ := freshApp(t)
	writeConfig(t, cfgPath, "nope = 1\n")
	err := app.Run(context.Background(), []string{"config", "show"})
	if err == nil || !strings.Contains(err.Error(), "unknown key: nope") || out.Len() != 0 {
		t.Errorf("error = %v, output %q", err, out)
	}
}

func TestConfigEditCreatesFromTheStarter(t *testing.T) {
	app, cfgPath, out, fake := freshApp(t)
	var seen string
	fake.Handler = func(c run.Call) ([]byte, error) {
		seen = read(t, c.Args[len(c.Args)-1])
		return nil, nil
	}
	if err := app.Run(context.Background(), []string{"config", "edit"}); err != nil {
		t.Fatal(err)
	}
	if seen != config.Example() || read(t, cfgPath) != config.Example() {
		t.Errorf("editor did not open the starter config:\n%s", seen)
	}
	// The config is not an entry, so there is no +3.
	if c := fake.Calls[0]; c.Kind != "interactive" || c.Name != "vi" || len(c.Args) != 1 || c.Args[0] != cfgPath {
		t.Errorf("editor call = %v, want vi %s", c, cfgPath)
	}
	want := "✓ created " + cfgPath + " from the starter config\n✓ config " + cfgPath + " is valid\n"
	if out.String() != want {
		t.Errorf("output = %q, want %q", out.String(), want)
	}
}

func TestConfigEditKeepsAndValidatesEdits(t *testing.T) {
	app, cfgPath, out, fake := freshApp(t)
	original := "journal_dir = '" + t.TempDir() + "'\n[editor]\ncmd = 'code'\nargs = ['--wait']\n"
	writeConfig(t, cfgPath, original)

	// A valid edit: the existing file is opened as it is, with the user's args.
	if err := app.Run(context.Background(), []string{"config", "edit"}); err != nil {
		t.Fatal(err)
	}
	if c := fake.Calls[0]; c.Name != "code" || !reflect.DeepEqual(c.Args, []string{"--wait", cfgPath}) {
		t.Errorf("editor call = %v", c)
	}
	if read(t, cfgPath) != original || strings.Contains(out.String(), "created") {
		t.Errorf("existing config was replaced; output %q", out)
	}

	// A broken edit is reported and kept.
	broken := original + "typo_key = 1\n"
	fake.Handler = func(c run.Call) ([]byte, error) {
		return nil, os.WriteFile(c.Args[len(c.Args)-1], []byte(broken), 0o644)
	}
	err := app.Run(context.Background(), []string{"config", "edit"})
	if err == nil || !strings.Contains(err.Error(), "unknown key: editor.typo_key") || !strings.Contains(err.Error(), "your edits are saved") {
		t.Fatalf("error = %v", err)
	}
	if read(t, cfgPath) != broken {
		t.Error("the broken edit was not kept")
	}

	// A config that does not load can still be opened, to fix it.
	fake.Calls = nil
	fake.Handler = func(c run.Call) ([]byte, error) {
		return nil, os.WriteFile(c.Args[len(c.Args)-1], []byte(original), 0o644)
	}
	if err := app.Run(context.Background(), []string{"config", "edit"}); err != nil {
		t.Fatalf("could not edit a broken config: %v", err)
	}
	if len(fake.Calls) != 1 || fake.Calls[0].Name != "vi" {
		t.Errorf("editor calls = %v, want the default editor", fake.Calls)
	}
}

func TestConfigEditEditorFailure(t *testing.T) {
	app, _, _, fake := freshApp(t)
	fake.Handler = func(run.Call) ([]byte, error) { return nil, errors.New("exit status 1") }
	err := app.Run(context.Background(), []string{"config", "edit"})
	if err == nil || !strings.Contains(err.Error(), "editor: exit status 1") {
		t.Fatalf("error = %v", err)
	}
}

func TestConfigNeedsASubcommand(t *testing.T) {
	app, _, out, _ := freshApp(t)
	if err := app.Run(context.Background(), []string{"config"}); err != nil {
		t.Fatal(err)
	}
	for _, sub := range []string{"show", "edit"} {
		if !strings.Contains(out.String(), "\n  "+sub+" ") {
			t.Errorf("config help lacks %s:\n%s", sub, out)
		}
	}
	if err := app.Run(context.Background(), []string{"config", "bogus"}); err == nil {
		t.Error("expected an error for an unknown subcommand")
	}
}
