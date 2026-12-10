// Package config loads journal settings from TOML over built-in defaults.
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

	"github.com/manningc33/journal/internal/datefmt"
	"github.com/manningc33/journal/internal/entry"
)

type Config struct {
	JournalDir string       `toml:"journal_dir"`
	Editor     EditorConfig `toml:"editor"`
	Entry      EntryConfig  `toml:"entry"`
	Open       OpenConfig   `toml:"open"`
	Commit     CommitConfig `toml:"commit"`
	Update     UpdateConfig `toml:"update"`
}

type EditorConfig struct {
	// Empty means $VISUAL, then $EDITOR, then nvim.
	Cmd string `toml:"cmd,omitempty"`
	// {line} and {file} are placeholders; the file is appended if {file} is absent.
	// Nil means "+{line}" for editors that understand it.
	Args []string `toml:"args"`
}

type FormatterConfig struct {
	Enabled bool     `toml:"enabled"`
	Cmd     string   `toml:"cmd"`
	Args    []string `toml:"args"`
	// One of the OnFailure* values.
	OnFailure string `toml:"on_failure"`
}

const (
	OnFailureAbort = "abort" // restore the entry, commit nothing
	OnFailureWarn  = "warn"  // commit the entry as the formatter left it
)

type OpenConfig struct {
	// Whether `open` creates a missing entry for a past day without -n.
	CreatePast bool `toml:"create_past"`
}

// EntryConfig is the [entry] table. It is defined in entry, which owns the
// date<->path layout.
type EntryConfig = entry.Format

type UpdateConfig struct {
	// Notify prints a line, at most once a day, when a newer release exists.
	Notify bool `toml:"notify"`
}

type CommitConfig struct {
	// Date prefix of the commit message.
	Date string `toml:"date"`
	// Appended to the entry; {message} is replaced with the commit message.
	Append string `toml:"append"`
	// One of the Numbering* presets.
	Numbering string `toml:"numbering"`
	// Runs on the entry between the append and the commit.
	Formatter FormatterConfig `toml:"formatter"`
}

const (
	NumberingOff      = "off"      // 2026-06-28 msg
	NumberingIndex    = "index"    // 2026-06-28 [2] msg
	NumberingFraction = "fraction" // 2026-06-28 [2/2] msg
)

// Defaults is what a missing config file means, and what config.example.toml spells out.
func Defaults() Config {
	return Config{
		JournalDir: "~/journal",
		Entry:      entry.DefaultFormat(),
		Commit: CommitConfig{
			Date:      "%Y-%m-%d",
			Append:    "\n\n> {message}\n",
			Numbering: NumberingOff,
			Formatter: FormatterConfig{
				Enabled:   false,
				Cmd:       "markdownlint-cli2",
				Args:      []string{"--fix"},
				OnFailure: OnFailureAbort,
			},
		},
		Update: UpdateConfig{Notify: true},
	}
}

//go:embed config.example.toml
var example string

// Example is the commented starter config. Every value in it is the built-in default.
func Example() string { return example }

func DefaultPath(getenv func(string) string) string {
	dir := getenv("XDG_CONFIG_HOME")
	if dir == "" {
		dir = filepath.Join(home(getenv), ".config")
	}
	return filepath.Join(dir, "journal", "config.toml")
}

// A missing file is not an error: the defaults are used.
func Load(path string, getenv func(string) string) (Config, error) {
	_, cfg, err := load(path, getenv)
	return cfg, err
}

// AsWritten is Load with the paths left as the file has them: ~ and $ENV are
// not expanded. The config is validated all the same.
func AsWritten(path string, getenv func(string) string) (Config, error) {
	written, _, err := load(path, getenv)
	return written, err
}

func load(path string, getenv func(string) string) (written, cfg Config, err error) {
	cfg = Defaults()
	fail := func(err error) (Config, Config, error) {
		return cfg, cfg, fmt.Errorf("config %s: %w", path, err)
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
	written = cfg

	// Expand first, so a journal_dir that is only an unset $VAR is caught.
	cfg.JournalDir = cleanPath(expandPath(cfg.JournalDir, getenv))
	cfg.Commit.Formatter.Cmd = expandPath(cfg.Commit.Formatter.Cmd, getenv)
	if err := cfg.validate(); err != nil {
		return fail(err)
	}
	return written, cfg, nil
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
	case c.Commit.Formatter.Enabled && strings.TrimSpace(c.Commit.Formatter.Cmd) == "":
		return errors.New("commit.formatter.cmd: must be set when commit.formatter.enabled is true")
	}
	switch c.Commit.Formatter.OnFailure {
	case OnFailureAbort, OnFailureWarn:
	default:
		return fmt.Errorf("commit.formatter.on_failure: must be %q or %q, got %q", OnFailureAbort, OnFailureWarn, c.Commit.Formatter.OnFailure)
	}
	switch c.Commit.Numbering {
	case NumberingOff, NumberingIndex, NumberingFraction:
	default:
		return fmt.Errorf("commit.numbering: must be %q, %q or %q, got %q",
			NumberingOff, NumberingIndex, NumberingFraction, c.Commit.Numbering)
	}
	if err := datefmt.Validate(c.Commit.Date); err != nil {
		return fmt.Errorf("commit.date: %w", err)
	}
	return c.Entry.Validate()
}

// cleanPath normalises separators, so paths print and compare consistently on Windows.
func cleanPath(p string) string {
	if strings.TrimSpace(p) == "" {
		return p
	}
	return filepath.Clean(p)
}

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
