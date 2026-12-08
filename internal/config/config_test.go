package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestLoadMissingFileUsesDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "nope.toml"), os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	// No editor is named: it is resolved from the environment when opened.
	if cfg.Editor.Cmd != "" || cfg.Editor.Args != nil || cfg.Editor.Line != 3 || cfg.Linter.Cmd != "markdownlint-cli2" {
		t.Errorf("defaults not applied: %+v", cfg)
	}
	if cfg.Format.Dir != "%Y/%m-%b" {
		t.Errorf("default dir format = %q", cfg.Format.Dir)
	}
}

func TestLoadOverlaysFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	content := `
journal_dir = '` + dir + `'

[editor]
cmd = "vim"

[linter]
enabled = false
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path, os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Editor.Cmd != "vim" {
		t.Errorf("editor.cmd = %q, want vim", cfg.Editor.Cmd)
	}
	if cfg.Linter.Enabled {
		t.Error("linter.enabled should be false")
	}
	// Unspecified fields keep their defaults.
	if cfg.Editor.Line != 3 || cfg.Format.Commit != "%Y-%m-%d" {
		t.Errorf("defaults clobbered: %+v", cfg)
	}
}

// setHome points os.UserHomeDir at dir on every OS.
func setHome(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
}

func TestExpandPath(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	t.Setenv("FOO", "bar")
	cases := map[string]string{
		"":          "",
		"~":         home,
		"~/journal": filepath.Join(home, "journal"),
		"$FOO/x":    "bar/x",
		"~/$FOO":    filepath.Join(home, "bar"),
		"/abs/~/x":  "/abs/~/x",
		"~user/x":   "~user/x",
	}
	if filepath.Separator == '\\' {
		cases[`~\journal`] = filepath.Join(home, "journal")
	}
	for in, want := range cases {
		if got := expandPath(in, os.Getenv); got != want {
			t.Errorf("expandPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDefaultPath(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	t.Setenv("XDG_CONFIG_HOME", "")
	if got, want := DefaultPath(os.Getenv), filepath.Join(home, ".config", "journal", "config.toml"); got != want {
		t.Errorf("DefaultPath(os.Getenv) = %q, want %q", got, want)
	}
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	if got, want := DefaultPath(os.Getenv), filepath.Join(xdg, "journal", "config.toml"); got != want {
		t.Errorf("DefaultPath(os.Getenv) with XDG = %q, want %q", got, want)
	}
}

func TestLoadDefaultPathAndHomeExpansion(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	t.Setenv("XDG_CONFIG_HOME", "")
	cfg, err := Load(DefaultPath(os.Getenv), os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, "journal"); cfg.JournalDir != want {
		t.Errorf("journal_dir = %q, want %q", cfg.JournalDir, want)
	}
	if want := filepath.Join(home, ".local", "share", "nvim", "mason", "bin", "markdownlint-cli2"); cfg.Linter.FallbackPath != want {
		t.Errorf("fallback_path = %q, want %q", cfg.Linter.FallbackPath, want)
	}
}

func TestLoadRejectsBadFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("journal_dir = [not toml"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path, os.Getenv); err == nil {
		t.Error("expected an error for invalid TOML")
	}
	if err := os.WriteFile(path, []byte(`journal_dir = ""`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path, os.Getenv); err == nil {
		t.Error("expected an error for an empty journal_dir")
	}
}

func TestLoadValidates(t *testing.T) {
	cases := []struct {
		name, body, want string
	}{
		{"unknown top-level key", `journal_dirr = "x"`, "unknown key: journal_dirr"},
		{"unknown nested key", "[editor]\ncmdd = \"vim\"", "unknown key: editor.cmdd"},
		{"unknown table reported once", "[formt]\ndir = \"%Y\"\nfile = \"x\"", "unknown key: formt"},
		{"several unknown keys, sorted", "zeta = 1\nalpha = 2\n[linter]\nargz = []", "unknown keys: alpha, linter.argz, zeta"},
		{"blank journal_dir", `journal_dir = "  "`, "journal_dir: must be set"},
		{"journal_dir from an unset variable", `journal_dir = "$JOURNAL_TEST_UNSET_VAR"`, "journal_dir: must be set"},
		{"editor line zero", "[editor]\nline = 0", "editor.line: must be 1 or greater, got 0"},
		{"editor line negative", "[editor]\nline = -4", "editor.line: must be 1 or greater, got -4"},
		{"linter on with no cmd", "[linter]\ncmd = \"\"", "linter.cmd: must be set when linter.enabled is true"},
		{"unknown variant_tag", "[commit]\nvariant_tag = \"count\"", `commit.variant_tag: must be "off", "index" or "fraction", got "count"`},
		{"empty variant_tag", "[commit]\nvariant_tag = \"\"", `commit.variant_tag: must be "off", "index" or "fraction", got ""`},
		{"path without a year", "[format]\ndir = \"notes\"", "format.dir and format.file must together contain the year, month and day"},
		{"name ending in a digit", "[format]\nfile = \"%a-%d.md\"", `format.file: "%a-%d.md" renders names that end in a digit`},
		{"empty file format", "[format]\nfile = \"\"", "format.file: must not be empty"},
		{"dir escaping the journal", "[format]\ndir = \"%Y/../..\"", `format.dir: must not contain ".."`},
		{"absolute dir", "[format]\ndir = \"/%Y/%m-%b\"", "format.dir: must be relative to journal_dir"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.toml")
			if err := os.WriteFile(path, []byte(tc.body+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := Load(path, os.Getenv)
			if err == nil {
				t.Fatal("expected an error")
			}
			if want := "config " + path + ": " + tc.want; !strings.HasPrefix(err.Error(), want) {
				t.Errorf("error = %q\nwant prefix %q", err, want)
			}
		})
	}
}

func TestLoadAcceptsValidVariations(t *testing.T) {
	cases := map[string]string{
		"linter off with no cmd": "[linter]\nenabled = false\ncmd = \"\"",
		"empty dir, full name":   "[format]\ndir = \"\"\nfile = \"%Y-%m-%d-%a.md\"",
		"day of year":            "[format]\ndir = \"%Y\"\nfile = \"%j-%a.md\"",
		"two digit year":         "[format]\ndir = \"%y/%m\"\nfile = \"%d-%a.md\"",
		"no extension":           "[format]\nfile = \"%d-%a\"",
		"transforms off":         "[format.transform]\nlowercase = false\nsqueeze_spaces = false",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.toml")
			if err := os.WriteFile(path, []byte(body+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(path, os.Getenv); err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

// args = [] is a deliberate "no arguments", distinct from leaving args out.
func TestLoadEditorArgs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte("[editor]\nargs = []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path, os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Editor.Args == nil || len(cfg.Editor.Args) != 0 {
		t.Errorf("editor.args = %#v, want an empty non-nil list", cfg.Editor.Args)
	}
}

func TestRenderHeaderMatchesExample(t *testing.T) {
	f := Defaults().Format
	d := time.Date(2026, 6, 28, 16, 43, 0, 0, time.UTC)
	if got := f.Render(f.Header, d); got != "# june 28, 2026 (sunday 16:43)" {
		t.Errorf("header = %q", got)
	}
}

func TestRenderSqueezesSinglDigitDay(t *testing.T) {
	f := Defaults().Format
	d := time.Date(2026, 6, 7, 9, 5, 0, 0, time.UTC) // single-digit day -> %e pads with a space
	if got := f.Render(f.Header, d); got != "# june 7, 2026 (sunday 09:05)" {
		t.Errorf("header = %q (spaces not squeezed?)", got)
	}
}

func TestLoadRejectsBadFormats(t *testing.T) {
	cases := map[string]string{
		`dir = "%Y/%q"`:    `format.dir: date format "%Y/%q": unexpected format "%q"`,
		`file = "%d.md%"`:  `format.file: date format "%d.md%": stray "%"`,
		`header = "# %-d"`: `format.header: date format "# %-d": unexpected format "%-"`,
		`commit = "%Y-%E"`: `format.commit: date format "%Y-%E": unexpected format "%E"`,
	}
	for line, want := range cases {
		path := filepath.Join(t.TempDir(), "config.toml")
		if err := os.WriteFile(path, []byte("[format]\n"+line+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := Load(path, os.Getenv)
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), path) {
			t.Errorf("Load with %s: error = %v, want it to name the file and %q", line, err, want)
		}
	}
}

func TestRenderKeepsLiterals(t *testing.T) {
	f := Defaults().Format
	d := time.Date(2026, 6, 28, 16, 43, 0, 0, time.UTC)
	if got := f.Render("# Day 1 of %Y, Monday notes", d); got != "# day 1 of 2026, monday notes" {
		t.Errorf("header = %q", got)
	}
}

func TestExampleConfigLoads(t *testing.T) {
	cfg, err := Load("config.example.toml", os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Commit.VariantTag != VariantTagOff || cfg.Commit.VariantTag != Defaults().Commit.VariantTag {
		t.Errorf("example variant_tag = %q, want the default %q", cfg.Commit.VariantTag, VariantTagOff)
	}
}

// Every value in the example is the built-in default, so init's starter
// config changes nothing until it is edited.
func TestExampleMatchesDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(Example()), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path, os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	want, err := Load(filepath.Join(t.TempDir(), "missing.toml"), os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("example config = %+v, want the defaults %+v", got, want)
	}
}

func TestExampleWithDir(t *testing.T) {
	for _, dir := range []string{"/srv/notes", `C:\Users\me\my "journal"`, "/tmp/it's here"} {
		path := filepath.Join(t.TempDir(), "config.toml")
		if err := os.WriteFile(path, []byte(ExampleWithDir(dir)), 0o644); err != nil {
			t.Fatal(err)
		}
		cfg, err := Load(path, func(string) string { return "" })
		if err != nil {
			t.Fatalf("%s: %v", dir, err)
		}
		if cfg.JournalDir != filepath.Clean(dir) {
			t.Errorf("journal_dir = %q, want %q", cfg.JournalDir, dir)
		}
	}
}

// TOML output must load back to the same config, including the difference
// between unset editor args and an empty list.
func TestTOMLRoundTrips(t *testing.T) {
	noEnv := func(string) string { return "" }
	custom := Defaults()
	custom.JournalDir = filepath.Clean(`/srv/my "notes"`)
	custom.Editor = EditorConfig{Cmd: "code", Args: []string{"--wait", "--goto", "{file}:{line}"}, Line: 7}
	custom.Linter = LinterConfig{Enabled: false, Cmd: "", Args: []string{}, FallbackPath: ""}
	custom.Format.Header = "# %A\t%F"
	custom.Format.Transform = TransformConfig{}
	custom.Commit = CommitConfig{AppendFormat: "\n---\n{message}\n", VariantTag: VariantTagFraction}

	noArgs := Defaults()
	noArgs.JournalDir = filepath.Clean("/srv/notes")
	noArgs.Linter.FallbackPath = ""
	noArgs.Editor.Args = []string{}

	plain := Defaults()
	plain.JournalDir = filepath.Clean("/srv/notes")
	plain.Linter.FallbackPath = filepath.Clean("/opt/lint")

	for name, want := range map[string]Config{"defaults": plain, "custom": custom, "empty args": noArgs} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.toml")
			if err := os.WriteFile(path, []byte(want.TOML()), 0o644); err != nil {
				t.Fatal(err)
			}
			got, err := Load(path, noEnv)
			if err != nil {
				t.Fatalf("%v\n%s", err, want.TOML())
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("loaded %+v, want %+v\n%s", got, want, want.TOML())
			}
		})
	}
}

// Paths come out with the platform's separators however they were written.
func TestLoadCleansPaths(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.toml")
	body := "journal_dir = \"/srv//notes/./journal/\"\n[linter]\nfallback_path = \"/opt/bin/../lint\"\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path, os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.FromSlash("/srv/notes/journal"); cfg.JournalDir != want {
		t.Errorf("journal_dir = %q, want %q", cfg.JournalDir, want)
	}
	if want := filepath.FromSlash("/opt/lint"); cfg.Linter.FallbackPath != want {
		t.Errorf("fallback_path = %q, want %q", cfg.Linter.FallbackPath, want)
	}
}
