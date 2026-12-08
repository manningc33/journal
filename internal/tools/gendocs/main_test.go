package main

import (
	"os"
	"path/filepath"
	"testing"
)

// committedDocs is the markdown reference checked into the repo.
const committedDocs = "../../../docs/cli"

// TestDocsUpToDate fails when docs/cli no longer matches the command tree.
func TestDocsUpToDate(t *testing.T) {
	fresh := t.TempDir()
	if err := generate(fresh, ""); err != nil {
		t.Fatal(err)
	}
	want := readDir(t, fresh)
	got := readDir(t, committedDocs)
	for name, body := range want {
		if got[name] != body {
			t.Errorf("docs/cli/%s is out of date (run `make docs`)", name)
		}
	}
	for name := range got {
		if _, ok := want[name]; !ok {
			t.Errorf("docs/cli/%s is stale (run `make docs`)", name)
		}
	}
}

func TestManPages(t *testing.T) {
	dir := t.TempDir()
	if err := generate("", dir); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"journal.1", "journal-today.1", "journal-commit.1"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("man page %s not generated: %v", name, err)
		}
	}
}

func readDir(t *testing.T, dir string) map[string]string {
	t.Helper()
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	files := make(map[string]string, len(ents))
	for _, e := range ents {
		body, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files[e.Name()] = string(body)
	}
	return files
}
