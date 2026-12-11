package config

import (
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

var updateSchema = flag.Bool("update", false, "rewrite testdata/schema.golden")

// The config schema is a contract with every existing config file: renaming or
// removing a key breaks them. Adding one is safe. If this fails, make sure the
// change is meant, then run `go test ./internal/config -update`.
func TestSchemaIsStable(t *testing.T) {
	const golden = "testdata/schema.golden"
	got := Defaults().TOML()
	if *updateSchema {
		if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("the config keys or defaults changed\n--- got\n%s\n--- want\n%s", got, want)
	}
}

// The README shows the defaults, with comments; this keeps its copy from going stale.
func TestReadmeShowsTheDefaults(t *testing.T) {
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, _ := strings.Cut(string(readme), "```toml\n")
	block, _, found := strings.Cut(rest, "```")
	if !found {
		t.Fatal("README.md has no toml block")
	}
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(block), 0o644); err != nil {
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
		t.Errorf("README.md's config block is not the defaults:\ngot  %+v\nwant %+v", got, want)
	}
	// Every key is shown, counting the two commented-out editor settings.
	for line := range strings.SplitSeq(Defaults().TOML(), "\n") {
		if key, _, ok := strings.Cut(line, " = "); ok && !strings.Contains(block, key) {
			t.Errorf("README.md's config block lacks %s", key)
		}
	}
}
