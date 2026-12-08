// Command gendocs writes the CLI reference (markdown) and man pages from the
// cobra command tree. Run it through `make docs`.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/spf13/cobra/doc"

	"github.com/manningc33/journal/internal/cli"
)

func main() {
	md := flag.String("md", "", "directory for the markdown reference")
	man := flag.String("man", "", "directory for the man pages")
	flag.Parse()

	if err := generate(*md, *man); err != nil {
		fmt.Fprintln(os.Stderr, "gendocs:", err)
		os.Exit(1)
	}
}

// generate writes each format whose directory is non-empty, replacing the
// files an earlier run generated there.
func generate(mdDir, manDir string) error {
	if mdDir != "" {
		if err := reset(mdDir, ".md"); err != nil {
			return err
		}
		if err := doc.GenMarkdownTree(root(), mdDir); err != nil {
			return err
		}
	}
	if manDir != "" {
		if err := reset(manDir, ".1"); err != nil {
			return err
		}
		header := &doc.GenManHeader{Title: "JOURNAL", Section: "1", Source: "journal"}
		if err := doc.GenManTree(root(), header, manDir); err != nil {
			return err
		}
	}
	return nil
}

// root returns the command tree with cobra's lazily added commands in place
// and the "auto generated on <date>" footer off, so output is deterministic.
func root() *cobra.Command {
	r := cli.NewRootCmd(cli.App{})
	r.InitDefaultHelpCmd()
	r.InitDefaultCompletionCmd()
	disableAutoGenTag(r)
	return r
}

func disableAutoGenTag(c *cobra.Command) {
	c.DisableAutoGenTag = true
	for _, sub := range c.Commands() {
		disableAutoGenTag(sub)
	}
}

// reset clears the files a previous run generated, leaving anything else in
// dir alone.
func reset(dir, ext string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	old, err := filepath.Glob(filepath.Join(dir, "journal*"+ext))
	if err != nil {
		return err
	}
	for _, f := range old {
		if err := os.Remove(f); err != nil {
			return err
		}
	}
	return nil
}
