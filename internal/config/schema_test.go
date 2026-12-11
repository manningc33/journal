package config

import (
	"flag"
	"os"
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

// The README shows the defaults; this keeps its copy from going stale.
func TestReadmeShowsTheDefaults(t *testing.T) {
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	if want := "```toml\n" + Defaults().TOML() + "```"; !strings.Contains(string(readme), want) {
		t.Errorf("README.md does not show the current defaults; its toml block should be:\n%s", want)
	}
}
