package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoadMissingFileUsesDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "nope.toml"), os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	// No editor is named: it is resolved from the environment when opened.
	if cfg.Editor.Cmd != "" || cfg.Editor.Args != nil || cfg.Commit.Formatter.Cmd != "markdownlint-cli2" {
		t.Errorf("defaults not applied: %+v", cfg)
	}
	if cfg.Entry.Dir != "%Y/%m-%b" {
		t.Errorf("default dir format = %q", cfg.Entry.Dir)
	}
}

func TestLoadOverlaysFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	content := `
journal_dir = '` + dir + `'

[editor]
cmd = "vim"

[commit.formatter]
enabled = true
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
	if !cfg.Commit.Formatter.Enabled {
		t.Error("commit.formatter.enabled should be true")
	}
	// Unspecified fields keep their defaults.
	if cfg.Commit.Formatter.Cmd != "markdownlint-cli2" || cfg.Commit.Date != "%Y-%m-%d" {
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
		{"several unknown keys, sorted", "zeta = 1\nalpha = 2\n[commit.formatter]\nargz = []", "unknown keys: alpha, commit.formatter.argz, zeta"},
		{"blank journal_dir", `journal_dir = "  "`, "journal_dir: must be set"},
		{"journal_dir from an unset variable", `journal_dir = "$JOURNAL_TEST_UNSET_VAR"`, "journal_dir: must be set"},
		{"unknown on_failure", "[commit.formatter]\non_failure = \"ignore\"", `commit.formatter.on_failure: must be "abort" or "warn", got "ignore"`},
		{"formatter on with no cmd", "[commit.formatter]\nenabled = true\ncmd = \"\"", "commit.formatter.cmd: must be set when commit.formatter.enabled is true"},
		{"unknown path_case", "[entry]\npath_case = \"upper\"", `entry.path_case: must be "keep" or "lower", got "upper"`},
		{"removed setting", "[editor]\nline = 3", "unknown key: editor.line"},
		{"old section name", "[format]\ndir = \"%Y\"", "unknown key: format"},
		{"unknown numbering", "[commit]\nnumbering = \"count\"", `commit.numbering: must be "off", "index" or "fraction", got "count"`},
		{"empty numbering", "[commit]\nnumbering = \"\"", `commit.numbering: must be "off", "index" or "fraction", got ""`},
		{"path without a year", "[entry]\ndir = \"notes\"", "entry.dir and entry.file must together contain the year, month and day"},
		{"name ending in a digit", "[entry]\nfile = \"%a-%d.md\"", `entry.file: "%a-%d.md" renders names that end in a digit`},
		{"empty file format", "[entry]\nfile = \"\"", "entry.file: must not be empty"},
		{"dir escaping the journal", "[entry]\ndir = \"%Y/../..\"", `entry.dir: must not contain ".."`},
		{"absolute dir", "[entry]\ndir = \"/%Y/%m-%b\"", "entry.dir: must be relative to journal_dir"},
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
		"formatter off with no cmd": "[commit.formatter]\nenabled = false\ncmd = \"\"",
		"empty dir, full name":      "[entry]\ndir = \"\"\nfile = \"%Y-%m-%d-%a.md\"",
		"day of year":               "[entry]\ndir = \"%Y\"\nfile = \"%j-%a.md\"",
		"two digit year":            "[entry]\ndir = \"%y/%m\"\nfile = \"%d-%a.md\"",
		"no extension":              "[entry]\nfile = \"%d-%a\"",
		"case kept":                 "[entry]\npath_case = \"keep\"\nheader_case = \"keep\"",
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

func TestLoadRejectsBadFormats(t *testing.T) {
	cases := map[string]string{
		"[entry]\ndir = \"%Y/%q\"":    `entry.dir: date format "%Y/%q": unexpected format "%q"`,
		"[entry]\nfile = \"%d.md%\"":  `entry.file: date format "%d.md%": stray "%"`,
		"[entry]\nheader = \"# %-d\"": `entry.header: date format "# %-d": unexpected format "%-"`,
		"[commit]\ndate = \"%Y-%E\"":  `commit.date: date format "%Y-%E": unexpected format "%E"`,
	}
	for line, want := range cases {
		path := filepath.Join(t.TempDir(), "config.toml")
		if err := os.WriteFile(path, []byte(line+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := Load(path, os.Getenv)
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), path) {
			t.Errorf("Load with %s: error = %v, want it to name the file and %q", line, err, want)
		}
	}
}

func TestExampleConfigLoads(t *testing.T) {
	cfg, err := Load("config.example.toml", os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Commit.Numbering != NumberingOff || cfg.Commit.Numbering != Defaults().Commit.Numbering {
		t.Errorf("example numbering = %q, want the default %q", cfg.Commit.Numbering, NumberingOff)
	}
}

// The starter config must change nothing until it is edited.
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

// Unset editor args and an empty list must stay distinct.
func TestTOMLRoundTrips(t *testing.T) {
	noEnv := func(string) string { return "" }
	custom := Defaults()
	custom.JournalDir = filepath.Clean(`/srv/my "notes"`)
	custom.Editor = EditorConfig{Cmd: "code", Args: []string{"--wait", "--goto", "{file}:{line}"}}
	custom.Entry.Header = "# %A\t%F"
	custom.Entry.HeaderPast = "# %F"
	custom.Entry.PathCase, custom.Entry.HeaderCase = "keep", "lower"
	custom.Open.CreatePast = true
	custom.Commit = CommitConfig{
		Date:      "%F:",
		Append:    "\n---\n{message}\n",
		Numbering: NumberingFraction,
		Formatter: FormatterConfig{Enabled: false, Cmd: "", Args: []string{}, OnFailure: OnFailureWarn},
	}

	noArgs := Defaults()
	noArgs.JournalDir = filepath.Clean("/srv/notes")
	noArgs.Editor.Args = []string{}

	plain := Defaults()
	plain.JournalDir = filepath.Clean("/srv/notes")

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

func TestLoadCleansAndExpandsPaths(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	path := filepath.Join(t.TempDir(), "config.toml")
	body := "journal_dir = \"/srv//notes/./journal/\"\n[commit.formatter]\ncmd = \"~/bin/fmtr\"\n"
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
	if want := filepath.Join(home, "bin", "fmtr"); cfg.Commit.Formatter.Cmd != want {
		t.Errorf("commit.formatter.cmd = %q, want %q", cfg.Commit.Formatter.Cmd, want)
	}
}

func TestAsWrittenKeepsPathsUnexpanded(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	path := filepath.Join(t.TempDir(), "config.toml")
	body := "journal_dir = \"~/notes/\"\n[commit.formatter]\ncmd = \"~/bin/fmtr\"\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := AsWritten(path, os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	if got.JournalDir != "~/notes/" || got.Commit.Formatter.Cmd != "~/bin/fmtr" {
		t.Errorf("as written = %q, %q", got.JournalDir, got.Commit.Formatter.Cmd)
	}
	if got.Commit.Date != "%Y-%m-%d" {
		t.Errorf("defaults are not filled in: %q", got.Commit.Date)
	}

	// It validates like Load.
	if err := os.WriteFile(path, []byte("nope = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := AsWritten(path, os.Getenv); err == nil || !strings.Contains(err.Error(), "unknown key: nope") {
		t.Errorf("error = %v", err)
	}
}
