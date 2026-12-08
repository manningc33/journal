package config

import (
	"fmt"
	"strings"
)

// TOML renders the config as a TOML document that loads back to the same
// config. Unset editor settings stay unset, with a comment saying what that
// means.
func (c Config) TOML() string {
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }

	line("journal_dir = %s", TOMLString(c.JournalDir))

	line("\n[editor]")
	if c.Editor.Cmd == "" {
		line("# cmd is unset: $VISUAL, then $EDITOR, then nvim")
	} else {
		line("cmd = %s", TOMLString(c.Editor.Cmd))
	}
	if c.Editor.Args == nil {
		line(`# args is unset: "+{line}" for editors that accept it, else just the file`)
	} else {
		line("args = %s", tomlArray(c.Editor.Args))
	}
	line("line = %d", c.Editor.Line)

	line("\n[linter]")
	line("enabled = %t", c.Linter.Enabled)
	line("cmd = %s", TOMLString(c.Linter.Cmd))
	line("args = %s", tomlArray(c.Linter.Args))
	line("fallback_path = %s", TOMLString(c.Linter.FallbackPath))

	line("\n[format]")
	line("dir = %s", TOMLString(c.Format.Dir))
	line("file = %s", TOMLString(c.Format.File))
	line("header = %s", TOMLString(c.Format.Header))
	line("commit = %s", TOMLString(c.Format.Commit))

	line("\n[format.transform]")
	line("lowercase = %t", c.Format.Transform.Lowercase)
	line("squeeze_spaces = %t", c.Format.Transform.SqueezeSpaces)

	line("\n[commit]")
	line("append_format = %s", TOMLString(c.Commit.AppendFormat))
	line("variant_tag = %s", TOMLString(c.Commit.VariantTag))
	return b.String()
}

// TOMLString quotes s as a TOML basic string.
func TOMLString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"':
			b.WriteString(`\"`)
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\r':
			b.WriteString(`\r`)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func tomlArray(items []string) string {
	quoted := make([]string, len(items))
	for i, s := range items {
		quoted[i] = TOMLString(s)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}
