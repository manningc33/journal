package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadMissingFileUsesDefaults(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "nope.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Editor.Cmd != "nvim" || cfg.Linter.Cmd != "markdownlint-cli2" {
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
	cfg, err := Load(path)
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
		if got := expandPath(in); got != want {
			t.Errorf("expandPath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDefaultPath(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	t.Setenv("XDG_CONFIG_HOME", "")
	if got, want := DefaultPath(), filepath.Join(home, ".config", "journal", "config.toml"); got != want {
		t.Errorf("DefaultPath() = %q, want %q", got, want)
	}
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	if got, want := DefaultPath(), filepath.Join(xdg, "journal", "config.toml"); got != want {
		t.Errorf("DefaultPath() with XDG = %q, want %q", got, want)
	}
}

func TestLoadDefaultPathAndHomeExpansion(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	t.Setenv("XDG_CONFIG_HOME", "")
	cfg, err := Load("")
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
	if _, err := Load(path); err == nil {
		t.Error("expected an error for invalid TOML")
	}
	if err := os.WriteFile(path, []byte(`journal_dir = ""`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Error("expected an error for an empty journal_dir")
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
		_, err := Load(path)
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), path) {
			t.Errorf("Load with %s: error = %v, want it to name the file and %q", line, err, want)
		}
	}
}

// Literal text in a format is rendered as written, then transformed.
func TestRenderKeepsLiterals(t *testing.T) {
	f := Defaults().Format
	d := time.Date(2026, 6, 28, 16, 43, 0, 0, time.UTC)
	if got := f.Render("# Day 1 of %Y, Monday notes", d); got != "# day 1 of 2026, monday notes" {
		t.Errorf("header = %q", got)
	}
}
