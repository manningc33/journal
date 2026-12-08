package config

import (
	"strings"

	"github.com/BurntSushi/toml"
)

// TOML renders the config as a TOML document that loads back to the same
// config. Unset editor settings are left out.
func (c Config) TOML() string {
	var b strings.Builder
	enc := toml.NewEncoder(&b)
	enc.Indent = ""
	// Encoding a struct of strings, bools and ints into memory cannot fail.
	_ = enc.Encode(c)
	return b.String()
}

// tomlLine renders one `key = "value"` line, without the newline.
func tomlLine(key, value string) string {
	var b strings.Builder
	_ = toml.NewEncoder(&b).Encode(map[string]string{key: value})
	return strings.TrimSuffix(b.String(), "\n")
}
