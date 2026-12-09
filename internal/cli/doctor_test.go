package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/manningc33/journal/internal/run"
)

func freshApp(t *testing.T) (app App, cfgPath string, out *bytes.Buffer, fake *run.Fake) {
	t.Helper()
	cfgPath = filepath.Join(t.TempDir(), "conf", "journal", "config.toml")
	out = &bytes.Buffer{}
	fake = &run.Fake{}
	app = App{Out: out, Err: out, Runner: fake, ConfigPath: cfgPath, Now: func() time.Time { return testNow }}
	return app, cfgPath, out, fake
}

func writeConfig(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDoctorHealthy(t *testing.T) {
	app, cfgPath, out, fake := freshApp(t)
	dir := t.TempDir()
	writeConfig(t, cfgPath, "journal_dir = '"+dir+"'\n")
	fake.Handler = func(c run.Call) ([]byte, error) {
		if slices.Contains(c.Args, "--is-inside-work-tree") {
			return []byte("true\n"), nil
		}
		return nil, nil
	}
	if err := app.Run(context.Background(), []string{"doctor"}); err != nil {
		t.Fatalf("doctor failed: %v\n%s", err, out)
	}
	want := "✓ config: " + cfgPath + "\n" +
		"✓ git: found on PATH\n" +
		"✓ git identity: set\n" +
		"✓ journal dir: " + dir + "\n" +
		"✓ git repository: " + dir + "\n" +
		"✓ editor: nvim (the fallback, since the config, $VISUAL and $EDITOR name none)\n" +
		"✓ formatter: disabled\n"
	if out.String() != want {
		t.Errorf("output =\n%s\nwant\n%s", out, want)
	}
}

func TestDoctorWithoutConfigUsesDefaults(t *testing.T) {
	app, cfgPath, out, _ := freshApp(t)
	home := t.TempDir()
	app.Getenv = func(k string) string {
		if k == "HOME" || k == "USERPROFILE" {
			return home
		}
		return ""
	}
	err := app.Run(context.Background(), []string{"doctor"})
	if err == nil || err.Error() != "1 check failed" {
		t.Fatalf("error = %v, want one failed check\n%s", err, out)
	}
	for _, want := range []string{
		"✓ config: " + cfgPath + " not found, using the defaults\n",
		"✗ journal dir: " + filepath.Join(home, "journal") + " does not exist (run `git init " + filepath.Join(home, "journal") + "`)\n",
		"! git repository: not checked, the journal dir is missing\n",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestDoctorBrokenSetup(t *testing.T) {
	app, cfgPath, out, fake := freshApp(t)
	dir := t.TempDir()
	writeConfig(t, cfgPath, "journal_dir = '"+dir+"'\n[editor]\ncmd = 'no-such-editor'\n[formatter]\nenabled = true\nfallback_path = ''\n")
	fake.NotFound = map[string]bool{"no-such-editor": true, "markdownlint-cli2": true}
	app.Getenv = func(string) string { return "" }

	err := app.Run(context.Background(), []string{"doctor"})
	if err == nil || err.Error() != "2 checks failed" {
		t.Fatalf("error = %v, want two failed checks\n%s", err, out)
	}
	want := "✓ config: " + cfgPath + "\n" +
		"✓ git: found on PATH\n" +
		"✓ git identity: set\n" +
		"✓ journal dir: " + dir + "\n" +
		"✗ git repository: " + dir + " is not a git repository (run `git init` there first)\n" +
		"✗ editor: no-such-editor (from the config) not found on PATH\n" +
		"! formatter: markdownlint-cli2 not found on PATH or at the fallback path; commit will skip formatting\n"
	if out.String() != want {
		t.Errorf("output =\n%s\nwant\n%s", out, want)
	}
}

// A config that does not load must not hide the checks that do not need it.
func TestDoctorBrokenConfig(t *testing.T) {
	app, cfgPath, out, fake := freshApp(t)
	writeConfig(t, cfgPath, "journal_dirr = 'x'\n")
	fake.NotFound = map[string]bool{"git": true}

	err := app.Run(context.Background(), []string{"doctor"})
	if err == nil || err.Error() != "2 checks failed" {
		t.Fatalf("error = %v\n%s", err, out)
	}
	want := "✗ config: config " + cfgPath + ": unknown key: journal_dirr\n" +
		"✗ git: not found on PATH\n" +
		"! git identity: not checked, git is missing\n" +
		"! journal dir: not checked, the config does not load\n" +
		"! git repository: not checked, the config does not load\n" +
		"! editor: not checked, the config does not load\n" +
		"! formatter: not checked, the config does not load\n"
	if out.String() != want {
		t.Errorf("output =\n%s\nwant\n%s", out, want)
	}
}

func TestDoctorEditorSources(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"visual", map[string]string{"VISUAL": "code --wait", "EDITOR": "vi"}, "✓ editor: code (from $VISUAL)\n"},
		{"editor", map[string]string{"EDITOR": "vi"}, "✓ editor: vi (from $EDITOR)\n"},
		{"unparsable", map[string]string{"VISUAL": `vi "oops`}, "✗ editor: $VISUAL: unterminated"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app, _, _ := newApp(t)
			var out strings.Builder
			app.Out = &out
			app.Getenv = func(k string) string { return tc.env[k] }
			_ = app.Run(context.Background(), []string{"doctor"})
			if !strings.Contains(out.String(), tc.want) {
				t.Errorf("output lacks %q:\n%s", tc.want, out.String())
			}
		})
	}
}

func TestDoctorFormatterStates(t *testing.T) {
	fallback := filepath.Join(t.TempDir(), "markdownlint-cli2")
	if err := os.WriteFile(fallback, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, formatter, want string
		missing               bool
	}{
		{"disabled by default", "", "✓ formatter: disabled\n", false},
		{"fallback", "enabled = true\nfallback_path = '" + fallback + "'", "✓ formatter: markdownlint-cli2 (at the fallback path " + fallback + ")\n", true},
		{"journal dir is a file", "", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app, cfgPath, out, fake := freshApp(t)
			dir := t.TempDir()
			if tc.want == "" {
				dir = fallback
				tc.want = "✗ journal dir: " + fallback + " is not a directory\n"
			}
			writeConfig(t, cfgPath, "journal_dir = '"+dir+"'\n[formatter]\n"+tc.formatter+"\n")
			if tc.missing {
				fake.NotFound = map[string]bool{"markdownlint-cli2": true}
			}
			_ = app.Run(context.Background(), []string{"doctor"})
			if !strings.Contains(out.String(), tc.want) {
				t.Errorf("output lacks %q:\n%s", tc.want, out)
			}
		})
	}
}

func TestDoctorTakesNoArgs(t *testing.T) {
	app, _, _, fake := freshApp(t)
	if err := app.Run(context.Background(), []string{"doctor", "x"}); err == nil {
		t.Fatal("expected an error")
	}
	if len(fake.Calls) != 0 {
		t.Errorf("doctor ran: %v", fake.Calls)
	}
}
