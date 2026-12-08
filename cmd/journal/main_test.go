package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rogpeppe/go-internal/testscript"
)

// Only this test entry point reads clockEnv; the real binary never does.
const clockEnv = "JOURNAL_TEST_NOW"

// defaultNow is the parity example from the original scripts.
const defaultNow = "2026-06-28T16:43:00-07:00"

func TestMain(m *testing.M) {
	testscript.Main(m, map[string]func(){
		"journal": func() {
			os.Exit(realMain(os.Args[1:], os.Stdout, os.Stderr, os.Getenv, scriptClock()))
		},
		// nvim is the default editor, so scripts with no [editor] section
		// exercise the default path; fake-editor is one journal knows nothing about.
		"nvim":        func() { record("editor"); writeIfAsked() },
		"fake-editor": func() { record("editor"); writeIfAsked() },
		"fake-linter": func() {
			record("linter")
			failIfAsked()
		},
	})
}

// Run one with: go test ./cmd/journal -run 'TestScripts/<name>'
func TestScripts(t *testing.T) {
	testscript.Run(t, testscript.Params{
		Dir:                 filepath.Join("testdata", "script"),
		RequireExplicitExec: true,
		RequireUniqueNames:  true,
		Setup: func(env *testscript.Env) error {
			env.Setenv("JOURNAL_CONFIG", filepath.Join(env.WorkDir, "config.toml"))
			env.Setenv(clockEnv, defaultNow)
			// Keep git away from the machine's config and give it an identity.
			env.Setenv("GIT_CONFIG_NOSYSTEM", "1")
			env.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
			env.Setenv("GIT_AUTHOR_NAME", "Test")
			env.Setenv("GIT_AUTHOR_EMAIL", "test@example.com")
			env.Setenv("GIT_COMMITTER_NAME", "Test")
			env.Setenv("GIT_COMMITTER_EMAIL", "test@example.com")
			return nil
		},
	})
}

func scriptClock() func() time.Time {
	v := os.Getenv(clockEnv)
	if v == "" {
		return nil
	}
	now, err := time.Parse(time.RFC3339, v)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", clockEnv, err)
		os.Exit(2)
	}
	return func() time.Time { return now }
}

// With FAKE_LINTER_FAIL set, the fake linter rewrites part of the file, then fails.
func failIfAsked() {
	if os.Getenv("FAKE_LINTER_FAIL") == "" {
		return
	}
	file := os.Args[len(os.Args)-1]
	if err := os.WriteFile(file, []byte("half linted\n"), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	fmt.Fprintln(os.Stderr, "fake-linter: MD999 something is wrong")
	os.Exit(1)
}

// writeIfAsked makes the fake editor save the contents of the file named by
// FAKE_EDITOR_SAVES over the file it was opened on, the way a user typing a
// commit message or a config would.
func writeIfAsked() {
	src := os.Getenv("FAKE_EDITOR_SAVES")
	if src == "" {
		return
	}
	text, err := os.ReadFile(src)
	if err == nil {
		err = os.WriteFile(os.Args[len(os.Args)-1], text, 0o644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}

// record stands in for an external tool: it appends its arguments, one per
// line, to $WORK/<name>.log so a script can assert how it was invoked.
func record(name string) {
	f, err := os.OpenFile(filepath.Join(os.Getenv("WORK"), name+".log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	for _, arg := range os.Args[1:] {
		fmt.Fprintln(f, arg)
	}
	if err := f.Close(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}

func TestRealMain(t *testing.T) {
	noEnv := func(string) string { return "" }

	var out, errOut bytes.Buffer
	if code := realMain([]string{"version"}, &out, &errOut, noEnv, nil); code != 0 {
		t.Errorf("version exit code = %d, stderr %q", code, errOut.String())
	}
	if out.String() != "dev\n" || errOut.Len() != 0 {
		t.Errorf("version wrote stdout %q, stderr %q", out.String(), errOut.String())
	}

	out.Reset()
	errOut.Reset()
	if code := realMain([]string{"frobnicate"}, &out, &errOut, noEnv, nil); code != 1 {
		t.Errorf("unknown command exit code = %d, want 1", code)
	}
	if got := errOut.String(); !strings.HasPrefix(got, "error: ") || strings.Count(got, "\n") != 1 || out.Len() != 0 {
		t.Errorf("unknown command wrote stdout %q, stderr %q; want one error line on stderr", out.String(), got)
	}
}

func TestRealMainReadsConfigFromEnv(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(cfg, []byte("journal_dir = [broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	getenv := func(k string) string {
		if k == "JOURNAL_CONFIG" {
			return cfg
		}
		return ""
	}
	var out, errOut bytes.Buffer
	if code := realMain([]string{"today"}, &out, &errOut, getenv, nil); code != 1 || !strings.Contains(errOut.String(), cfg) {
		t.Errorf("exit code %d, stderr %q; want the broken config named", code, errOut.String())
	}
}
