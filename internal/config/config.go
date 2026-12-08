// Package config loads journal settings from TOML over defaults that reproduce
// the original shell scripts.
package config

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/manningc33/journal/internal/entry"
)

type Config struct {
	JournalDir string       `toml:"journal_dir"`
	Editor     EditorConfig `toml:"editor"`
	Linter     LinterConfig `toml:"linter"`
	Format     FormatConfig `toml:"format"`
	Commit     CommitConfig `toml:"commit"`
}

type EditorConfig struct {
	// Cmd is the editor to run. Empty means $VISUAL, then $EDITOR, then nvim.
	Cmd string `toml:"cmd,omitempty"`
	// Args may contain the {line} and {file} placeholders. If {file} is
	// absent the file path is appended as the final argument. Nil means the
	// default for the editor: "+{line}" where that is understood.
	Args []string `toml:"args"`
	Line int      `toml:"line"`
}

type LinterConfig struct {
	Enabled bool     `toml:"enabled"`
	Cmd     string   `toml:"cmd"`
	Args    []string `toml:"args"`
	// Used when Cmd is not on PATH.
	FallbackPath string `toml:"fallback_path"`
}

// FormatConfig is the [format] table. It is defined in entry, which owns the
// date<->path layout.
type FormatConfig = entry.Format

type TransformConfig = entry.Transform

type CommitConfig struct {
	// {message} is replaced with the commit message.
	AppendFormat string `toml:"append_format"`
	// One of the VariantTag* presets.
	VariantTag string `toml:"variant_tag"`
}

const (
	VariantTagOff      = "off"      // 2026-06-28 msg
	VariantTagIndex    = "index"    // 2026-06-28 [2] msg
	VariantTagFraction = "fraction" // 2026-06-28 [2/2] msg
)

// Defaults returns a Config equivalent to the original today.sh / jcommit.sh.
func Defaults() Config {
	return Config{
		JournalDir: "~/journal",
		Editor:     EditorConfig{Line: 3},
		Linter: LinterConfig{
			Enabled:      true,
			Cmd:          "markdownlint-cli2",
			Args:         []string{"--fix"},
			FallbackPath: "~/.local/share/nvim/mason/bin/markdownlint-cli2",
		},
		Format: entry.DefaultFormat(),
		Commit: CommitConfig{AppendFormat: "\n\n> {message}\n", VariantTag: VariantTagOff},
	}
}

//go:embed config.example.toml
var example string

// Example returns the commented starter config. Every value in it is the
// built-in default.
func Example() string { return example }

// ExampleWithDir is Example with journal_dir set to dir.
func ExampleWithDir(dir string) string {
	return strings.Replace(example, `journal_dir = "~/journal"`, tomlLine("journal_dir", dir), 1)
}

// DefaultPath returns the XDG-aware config location.
func DefaultPath(getenv func(string) string) string {
	dir := getenv("XDG_CONFIG_HOME")
	if dir == "" {
		dir = filepath.Join(home(getenv), ".config")
	}
	return filepath.Join(dir, "journal", "config.toml")
}

// Load reads configuration from path, layering it over Defaults. A missing
// file is not an error (defaults are used). getenv expands ~ and $VARS in
// paths. Every problem is reported here, prefixed with the file and the key.
func Load(path string, getenv func(string) string) (Config, error) {
	cfg := Defaults()
	fail := func(err error) (Config, error) {
		return cfg, fmt.Errorf("config %s: %w", path, err)
	}
	if _, err := os.Stat(path); err == nil {
		md, err := toml.DecodeFile(path, &cfg)
		if err != nil {
			return fail(err)
		}
		if keys := unknownKeys(md.Undecoded()); len(keys) > 0 {
			noun := "key"
			if len(keys) > 1 {
				noun = "keys"
			}
			return fail(fmt.Errorf("unknown %s: %s", noun, strings.Join(keys, ", ")))
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fail(err)
	}

	// Expand first, so a journal_dir that is only an unset $VAR is caught.
	cfg.JournalDir = cleanPath(expandPath(cfg.JournalDir, getenv))
	cfg.Linter.FallbackPath = cleanPath(expandPath(cfg.Linter.FallbackPath, getenv))
	if err := cfg.validate(); err != nil {
		return fail(err)
	}
	return cfg, nil
}

// A misspelt table is reported once, not again for each key inside it.
func unknownKeys(undecoded []toml.Key) []string {
	seen := map[string]bool{}
	for _, k := range undecoded {
		seen[k.String()] = true
	}
	var keys []string
next:
	for _, k := range undecoded {
		for i := 1; i < len(k); i++ {
			if seen[k[:i].String()] {
				continue next
			}
		}
		keys = append(keys, k.String())
	}
	sort.Strings(keys)
	return keys
}

func (c Config) validate() error {
	switch {
	case strings.TrimSpace(c.JournalDir) == "":
		return errors.New("journal_dir: must be set")
	case c.Editor.Line < 1:
		return fmt.Errorf("editor.line: must be 1 or greater, got %d", c.Editor.Line)
	case c.Linter.Enabled && strings.TrimSpace(c.Linter.Cmd) == "":
		return errors.New("linter.cmd: must be set when linter.enabled is true")
	}
	switch c.Commit.VariantTag {
	case VariantTagOff, VariantTagIndex, VariantTagFraction:
	default:
		return fmt.Errorf("commit.variant_tag: must be %q, %q or %q, got %q",
			VariantTagOff, VariantTagIndex, VariantTagFraction, c.Commit.VariantTag)
	}
	return c.Format.Validate()
}

// cleanPath gives a path the platform's separators ("C:/a/b" and "C:\\a\\b"
// are the same on Windows), so paths print and compare consistently.
func cleanPath(p string) string {
	if strings.TrimSpace(p) == "" {
		return p
	}
	return filepath.Clean(p)
}

// expandPath resolves a leading ~ and any $ENV references.
func expandPath(p string, getenv func(string) string) string {
	if p == "" {
		return p
	}
	p = os.Expand(p, getenv)
	switch {
	case p == "~":
		return home(getenv)
	case strings.HasPrefix(p, "~/"), filepath.Separator == '\\' && strings.HasPrefix(p, `~\`):
		return filepath.Join(home(getenv), p[2:])
	}
	return p
}

// home is the user's home directory, read from the same variables
// os.UserHomeDir uses, with that function as the fallback.
func home(getenv func(string) string) string {
	key := "HOME"
	if runtime.GOOS == "windows" {
		key = "USERPROFILE"
	}
	if h := getenv(key); h != "" {
		return h
	}
	h, _ := os.UserHomeDir()
	return h
}
