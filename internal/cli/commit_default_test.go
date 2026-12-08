package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/manningc33/journal/internal/run"
)

// gitStatus makes the fake report the named entries (by base name) as having
// uncommitted changes, on top of newApp's defaults.
func gitStatus(fake *run.Fake, changed ...string) {
	next := fake.Handler
	fake.Handler = func(c run.Call) ([]byte, error) {
		if c.Name == "git" && slices.Contains(c.Args, "status") {
			for _, name := range changed {
				if strings.HasSuffix(c.Args[len(c.Args)-1], "/"+name) {
					return []byte(" M " + name + "\n"), nil
				}
			}
			return nil, nil
		}
		return next(c)
	}
}

// editorWrites makes the fake editor save body into the file it is opened on.
func editorWrites(t *testing.T, fake *run.Fake, body string) {
	t.Helper()
	next := fake.Handler
	fake.Handler = func(c run.Call) ([]byte, error) {
		if c.Kind == "interactive" {
			if err := os.WriteFile(c.Args[len(c.Args)-1], []byte(body), 0o644); err != nil {
				t.Error(err)
			}
			return nil, nil
		}
		return next(c)
	}
}

func read(t *testing.T, file string) string {
	t.Helper()
	body, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestCommitDefaultsToTodaysOnlyEntry(t *testing.T) {
	app, dir, fake := newApp(t)
	file := writeEntry(t, dir, "28-sun.md")
	if err := app.Run(context.Background(), []string{"commit", "wrote", "about", "the", "trip"}); err != nil {
		t.Fatal(err)
	}
	if got := commitMessages(fake); !slices.Equal(got, []string{"2026-06-28 wrote about the trip"}) {
		t.Errorf("commit messages = %q", got)
	}
	if got := read(t, file); got != entryBody+"\n\n> wrote about the trip\n" {
		t.Errorf("entry = %q", got)
	}
	// One entry needs no status check.
	if calls := fake.Find("git", "status"); len(calls) != 0 {
		t.Errorf("unexpected git status calls: %v", calls)
	}
}

func TestCommitDefaultPicksTheChangedVariant(t *testing.T) {
	app, dir, fake := newApp(t)
	first := writeEntry(t, dir, "28-sun.md")
	second := writeEntry(t, dir, "28-sun2.md")
	gitStatus(fake, "28-sun2.md")
	if err := app.Run(context.Background(), []string{"commit", "notes"}); err != nil {
		t.Fatal(err)
	}
	if got := read(t, first); got != entryBody {
		t.Errorf("unchanged entry was modified: %q", got)
	}
	if got := read(t, second); got != entryBody+"\n\n> notes\n" {
		t.Errorf("changed entry = %q", got)
	}
	commits := fake.Find("git", "commit")
	if len(commits) != 1 || commits[0].Args[len(commits[0].Args)-1] != "2026/06-jun/28-sun2.md" {
		t.Errorf("commits = %v", commits)
	}
}

func TestCommitDefaultStopsWhenAmbiguous(t *testing.T) {
	cases := map[string]struct {
		changed []string
		want    string
	}{
		"several changed": {[]string{"28-sun.md", "28-sun3.md"}, "today has 2 entries with uncommitted changes; name the one to commit:"},
		"none changed":    {nil, "today has 3 entries and none has uncommitted changes; name the one to commit:"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			app, dir, fake := newApp(t)
			files := []string{
				writeEntry(t, dir, "28-sun.md"),
				writeEntry(t, dir, "28-sun2.md"),
				writeEntry(t, dir, "28-sun3.md"),
			}
			gitStatus(fake, tc.changed...)
			err := app.Run(context.Background(), []string{"commit", "notes"})
			if err == nil || !strings.HasPrefix(err.Error(), tc.want) {
				t.Fatalf("error = %v, want prefix %q", err, tc.want)
			}
			listed := tc.changed
			if listed == nil {
				listed = []string{"28-sun.md", "28-sun2.md", "28-sun3.md"}
			}
			for _, base := range listed {
				if !strings.Contains(err.Error(), "\n  "+filepath.Join(dir, "2026", "06-jun", base)) {
					t.Errorf("error does not list %s:\n%v", base, err)
				}
			}
			if strings.Count(err.Error(), "\n") != len(listed) {
				t.Errorf("error lists the wrong entries:\n%v", err)
			}
			for _, f := range files {
				if got := read(t, f); got != entryBody {
					t.Errorf("%s was modified: %q", f, got)
				}
			}
			if len(fake.Find("git", "commit")) != 0 {
				t.Error("something was committed")
			}
		})
	}
}

func TestCommitDefaultWithNoEntryToday(t *testing.T) {
	app, dir, fake := newApp(t)
	writeEntry(t, dir, "27-sat.md")
	err := app.Run(context.Background(), []string{"commit", "notes"})
	if err == nil || !strings.Contains(err.Error(), "no entry for today") || !strings.Contains(err.Error(), "journal today") {
		t.Fatalf("error = %v", err)
	}
	if len(fake.Find("git", "commit")) != 0 {
		t.Error("something was committed")
	}
}

func TestCommitDefaultNeedsARepo(t *testing.T) {
	app, dir, fake := newApp(t)
	file := writeEntry(t, dir, "28-sun.md")
	fake.Handler = func(run.Call) ([]byte, error) {
		return []byte("fatal: not a git repository"), errors.New("exit status 128")
	}
	err := app.Run(context.Background(), []string{"commit", "notes"})
	if err == nil || !strings.Contains(err.Error(), "is not a git repository") {
		t.Fatalf("error = %v", err)
	}
	if got := read(t, file); got != entryBody {
		t.Errorf("entry was modified: %q", got)
	}
}

// The first argument is the file only if it exists; a missing path-like word
// is an error, and anything else is message text.
func TestCommitFileOrMessageRule(t *testing.T) {
	app, dir, fake := newApp(t)
	today := writeEntry(t, dir, "28-sun.md")
	other := writeEntry(t, dir, "27-sat.md")

	run := func(args ...string) error {
		return app.Run(context.Background(), append([]string{"commit"}, args...))
	}
	if err := run(other, "named", "file"); err != nil {
		t.Fatal(err)
	}
	if err := run("fixed", "a", "typo"); err != nil {
		t.Fatal(err)
	}
	if got := commitMessages(fake); !slices.Equal(got, []string{"2026-06-27 named file", "2026-06-28 fixed a typo"}) {
		t.Errorf("commit messages = %q", got)
	}

	before := read(t, today)
	for _, missing := range []string{"nope.md", "NOPE.MD", filepath.Join("some", "dir"), "a/b"} {
		err := run(missing, "msg")
		if err == nil || !strings.HasPrefix(err.Error(), "file "+missing+": ") {
			t.Errorf("commit %s msg: error = %v, want file not found", missing, err)
		}
	}
	// A directory is never the file.
	if err := run(dir, "msg"); err == nil || !strings.Contains(err.Error(), "is a directory") {
		t.Errorf("commit <dir> msg: error = %v", err)
	}
	if got := read(t, today); got != before {
		t.Errorf("today's entry changed on a failed commit: %q", got)
	}
}

func TestCommitMessageFromEditor(t *testing.T) {
	app, dir, fake := newApp(t)
	file := writeEntry(t, dir, "28-sun.md")
	editorWrites(t, fake, "# a comment\n\n  went for a walk  \n# another\nand slept early\n")

	// Both forms: no arguments at all, and the file alone.
	if err := app.Run(context.Background(), []string{"commit"}); err != nil {
		t.Fatal(err)
	}
	if err := app.Run(context.Background(), []string{"commit", file}); err != nil {
		t.Fatal(err)
	}
	want := "2026-06-28 went for a walk and slept early"
	if got := commitMessages(fake); !slices.Equal(got, []string{want, want}) {
		t.Errorf("commit messages = %q", got)
	}
	if got := read(t, file); got != entryBody+strings.Repeat("\n\n> went for a walk and slept early\n", 2) {
		t.Errorf("entry = %q", got)
	}

	var edits []run.Call
	for _, c := range fake.Calls {
		if c.Kind == "interactive" {
			edits = append(edits, c)
		}
	}
	if len(edits) != 2 {
		t.Fatalf("editor ran %d times, want 2", len(edits))
	}
	for _, c := range edits {
		// nvim on a message file: just the file, no +3.
		if c.Name != "nvim" || len(c.Args) != 1 {
			t.Errorf("editor call = %v, want nvim <message file>", c)
		}
		if _, err := os.Stat(c.Args[0]); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("message file %s was not removed", c.Args[0])
		}
	}
}

func TestCommitMessageTemplateNamesTheEntry(t *testing.T) {
	app, dir, fake := newApp(t)
	writeEntry(t, dir, "28-sun.md")
	var template string
	next := fake.Handler
	fake.Handler = func(c run.Call) ([]byte, error) {
		if c.Kind == "interactive" {
			template = read(t, c.Args[len(c.Args)-1])
			return nil, os.WriteFile(c.Args[len(c.Args)-1], []byte("ok\n"), 0o644)
		}
		return next(c)
	}
	if err := app.Run(context.Background(), []string{"commit"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(template, "# Commit message for 2026/06-jun/28-sun.md.") {
		t.Errorf("template = %q", template)
	}
	if cleanMessage(template) != "" {
		t.Errorf("an untouched template is not an empty message: %q", cleanMessage(template))
	}
}

func TestCommitEmptyEditorMessageAborts(t *testing.T) {
	for name, body := range map[string]string{"untouched": "", "only comments": "# nothing\n\n   \n#\n"} {
		t.Run(name, func(t *testing.T) {
			app, dir, fake := newApp(t)
			file := writeEntry(t, dir, "28-sun.md")
			if body != "" {
				editorWrites(t, fake, body)
			}
			err := app.Run(context.Background(), []string{"commit"})
			if err == nil || !strings.Contains(err.Error(), "empty commit message") {
				t.Fatalf("error = %v", err)
			}
			if got := read(t, file); got != entryBody {
				t.Errorf("entry was modified: %q", got)
			}
			if len(fake.Find("git", "commit"))+len(fake.Find("git", "add")) != 0 {
				t.Error("git was asked to record something")
			}
		})
	}
}

func TestCommitEditorFailureAborts(t *testing.T) {
	app, dir, fake := newApp(t)
	file := writeEntry(t, dir, "28-sun.md")
	fake.InteractiveErr = errors.New("exit status 1")
	err := app.Run(context.Background(), []string{"commit"})
	if err == nil || !strings.Contains(err.Error(), "editor: exit status 1") {
		t.Fatalf("error = %v", err)
	}
	if got := read(t, file); got != entryBody {
		t.Errorf("entry was modified: %q", got)
	}
}

// The entry is checked before the editor opens, so nobody writes a message
// for an entry that cannot be committed.
func TestCommitChecksBeforeAskingForMessage(t *testing.T) {
	app, dir, fake := newApp(t)
	bad := filepath.Join(dir, "notanentry.md")
	if err := os.WriteFile(bad, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := app.Run(context.Background(), []string{"commit", bad}); err == nil {
		t.Fatal("expected an error")
	}
	for _, c := range fake.Calls {
		if c.Kind == "interactive" {
			t.Errorf("editor opened for an invalid entry: %v", c)
		}
	}
}

// A failure after an editor-written message restores the entry like any other.
func TestCommitFromEditorRestoresOnFailure(t *testing.T) {
	app, dir, fake := newApp(t)
	file := writeEntry(t, dir, "28-sun.md")
	editorWrites(t, fake, "msg\n")
	next := fake.Handler
	fake.Handler = func(c run.Call) ([]byte, error) {
		if c.Name == "git" && slices.Contains(c.Args, "commit") {
			return []byte("hook said no"), errors.New("exit status 1")
		}
		return next(c)
	}
	if err := app.Run(context.Background(), []string{"commit"}); err == nil {
		t.Fatal("expected an error")
	}
	if got := read(t, file); got != entryBody {
		t.Errorf("entry not restored: %q", got)
	}
}

func TestCleanMessage(t *testing.T) {
	cases := map[string]string{
		"one line\n":               "one line",
		"  padded  \n":             "padded",
		"two\nlines\n":             "two lines",
		"# c\nkept\n  # c2\nalso":  "kept also",
		"\r\nwindows\r\nlines\r\n": "windows lines",
		"#only":                    "",
		"":                         "",
	}
	for in, want := range cases {
		if got := cleanMessage(in); got != want {
			t.Errorf("cleanMessage(%q) = %q, want %q", in, got, want)
		}
	}
}
