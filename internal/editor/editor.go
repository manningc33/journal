// Package editor resolves and launches the editor on a journal file.
package editor

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/manningc33/journal/internal/config"
	"github.com/manningc33/journal/internal/run"
)

// Fallback is what the original today.sh ran.
const Fallback = "nvim"

// plusLine lists editors (by base name) that open at line N when given +N.
var plusLine = map[string]bool{
	"vi": true, "vim": true, "nvim": true, "gvim": true, "mvim": true,
	"nano": true, "pico": true,
	"emacs": true, "emacsclient": true, "mg": true,
	"micro": true, "kak": true, "hx": true, "helix": true,
	"joe": true, "mcedit": true, "gedit": true,
}

func Open(ctx context.Context, r run.Runner, cfg config.EditorConfig, getenv func(string) string, file string) error {
	name, args, err := Command(cfg, getenv, file)
	if err != nil {
		return err
	}
	return r.Interactive(ctx, name, args...)
}

// OpenPlain launches the editor on a file that is not an entry, such as a
// commit message or the config. See PlainCommand.
func OpenPlain(ctx context.Context, r run.Runner, cfg config.EditorConfig, getenv func(string) string, file string) error {
	name, args, err := PlainCommand(cfg, getenv, file)
	if err != nil {
		return err
	}
	return r.Interactive(ctx, name, args...)
}

// Command returns the editor invocation for file.
//
// The editor is cfg.Cmd, else $VISUAL, else $EDITOR, else Fallback. The
// environment variables may carry arguments ("code --wait").
//
// cfg.Args, when set, is used as written: {line} becomes the cursor line and
// {file} the path, which is appended if no argument mentions it. When unset,
// editors known to accept +N get "+{line}" and any other gets just the file.
func Command(cfg config.EditorConfig, getenv func(string) string, file string) (name string, args []string, err error) {
	name, _, args, err = Resolve(cfg, getenv)
	if err != nil {
		return "", nil, err
	}
	tmpl := cfg.Args
	if tmpl == nil && plusLine[baseName(name)] {
		tmpl = []string{"+{line}"}
	}
	return name, append(args, fill(tmpl, cfg.Line, file)...), nil
}

// PlainCommand is Command without the cursor line: unset args mean just the
// file, and explicit args (which may carry flags like --wait) see {line} as 1.
func PlainCommand(cfg config.EditorConfig, getenv func(string) string, file string) (name string, args []string, err error) {
	name, _, args, err = Resolve(cfg, getenv)
	if err != nil {
		return "", nil, err
	}
	return name, append(args, fill(cfg.Args, 1, file)...), nil
}

// fill substitutes the placeholders in tmpl, appending file if none names it.
func fill(tmpl []string, line int, file string) []string {
	var args []string
	hasFile := false
	for _, a := range tmpl {
		a = strings.ReplaceAll(a, "{line}", strconv.Itoa(line))
		if strings.Contains(a, "{file}") {
			a = strings.ReplaceAll(a, "{file}", file)
			hasFile = true
		}
		args = append(args, a)
	}
	if !hasFile {
		args = append(args, file)
	}
	return args
}

// Where an editor came from, as reported by Resolve.
const (
	SourceConfig   = "config"
	SourceVisual   = "$VISUAL"
	SourceEditor   = "$EDITOR"
	SourceFallback = "fallback"
)

// Resolve picks the editor, says where it came from (a Source constant) and
// returns any arguments its environment variable carries.
func Resolve(cfg config.EditorConfig, getenv func(string) string) (name, source string, args []string, err error) {
	if cfg.Cmd != "" {
		return cfg.Cmd, SourceConfig, nil, nil
	}
	for _, key := range []string{"VISUAL", "EDITOR"} {
		words, err := split(getenv(key), runtime.GOOS != "windows")
		if err != nil {
			return "", "", nil, fmt.Errorf("$%s: %w", key, err)
		}
		if len(words) > 0 {
			return words[0], "$" + key, words[1:], nil
		}
	}
	return Fallback, SourceFallback, nil, nil
}

func baseName(name string) string {
	base := filepath.Base(strings.ReplaceAll(name, `\`, "/"))
	if ext := filepath.Ext(base); strings.EqualFold(ext, ".exe") {
		base = base[:len(base)-len(ext)]
	}
	return strings.ToLower(base)
}

// split is a minimal shell word splitter: single quotes are literal, double
// quotes group. backslashEscapes is off on Windows, where backslashes are path
// separators.
func split(s string, backslashEscapes bool) ([]string, error) {
	var (
		words  []string
		cur    strings.Builder
		inWord bool
		quote  rune // 0, '\'' or '"'
	)
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		switch {
		case quote == '\'':
			if c == '\'' {
				quote = 0
			} else {
				cur.WriteRune(c)
			}
		case c == '\\' && backslashEscapes:
			if i+1 == len(rs) {
				return nil, fmt.Errorf("trailing backslash in %q", s)
			}
			i++
			cur.WriteRune(rs[i])
			inWord = true
		case quote == '"':
			if c == '"' {
				quote = 0
			} else {
				cur.WriteRune(c)
			}
		case c == '\'' || c == '"':
			quote = c
			inWord = true
		case c == ' ' || c == '\t' || c == '\n':
			if inWord {
				words = append(words, cur.String())
				cur.Reset()
				inWord = false
			}
		default:
			cur.WriteRune(c)
			inWord = true
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("unterminated %c quote in %q", quote, s)
	}
	if inWord {
		words = append(words, cur.String())
	}
	return words, nil
}
