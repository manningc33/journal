package run

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// helperEnv makes the test binary act as a tiny external program, so the OS
// runner is tested without depending on sh or any other tool.
const helperEnv = "JOURNAL_RUN_HELPER"

func TestMain(m *testing.M) {
	switch os.Getenv(helperEnv) {
	case "":
		os.Exit(m.Run())
	case "echo":
		fmt.Println(strings.Join(os.Args[1:], " "))
		fmt.Fprintln(os.Stderr, "to stderr")
		os.Exit(0)
	case "fail":
		fmt.Println("partial output")
		os.Exit(3)
	case "sleep":
		time.Sleep(300 * time.Millisecond)
		os.Exit(0)
	}
	os.Exit(2)
}

func TestOSCapture(t *testing.T) {
	t.Setenv(helperEnv, "echo")
	out, err := OS{}.Capture(context.Background(), os.Args[0], "a", "b c")
	if err != nil {
		t.Fatal(err)
	}
	got := strings.ReplaceAll(string(out), "\r\n", "\n")
	if !strings.Contains(got, "a b c\n") || !strings.Contains(got, "to stderr\n") {
		t.Errorf("combined output = %q, want stdout and stderr", got)
	}
}

func TestOSCaptureFailure(t *testing.T) {
	t.Setenv(helperEnv, "fail")
	out, err := OS{}.Capture(context.Background(), os.Args[0])
	if err == nil {
		t.Fatal("expected an error for a non-zero exit")
	}
	if !strings.Contains(string(out), "partial output") {
		t.Errorf("output lost on failure: %q", out)
	}
}

func TestOSInteractive(t *testing.T) {
	t.Setenv(helperEnv, "echo")
	if err := (OS{}).Interactive(context.Background(), os.Args[0], "hi"); err != nil {
		t.Fatal(err)
	}
	t.Setenv(helperEnv, "fail")
	if err := (OS{}).Interactive(context.Background(), os.Args[0]); err == nil {
		t.Error("expected an error for a non-zero exit")
	}
}

func TestOSCancelledContext(t *testing.T) {
	t.Setenv(helperEnv, "echo")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := (OS{}).Capture(ctx, os.Args[0]); err == nil {
		t.Error("expected an error for a cancelled context")
	}
	if err := (OS{}).Interactive(ctx, os.Args[0]); !errors.Is(err, context.Canceled) {
		t.Errorf("Interactive on a cancelled context: err = %v", err)
	}
}

func TestOSLookPath(t *testing.T) {
	if _, err := (OS{}).LookPath("go"); err != nil {
		t.Errorf("go not found on PATH: %v", err)
	}
	if _, err := (OS{}).LookPath("journal-no-such-binary"); err == nil {
		t.Error("expected an error for a missing binary")
	}
}

func TestFakeDefaults(t *testing.T) {
	boom := errors.New("boom")
	f := &Fake{CaptureOut: []byte("out"), CaptureErr: boom, InteractiveErr: boom, NotFound: map[string]bool{"gone": true}}
	if out, err := f.Capture(context.Background(), "git", "status"); string(out) != "out" || !errors.Is(err, boom) {
		t.Errorf("Capture = %q, %v", out, err)
	}
	if err := f.Interactive(context.Background(), "nvim", "x.md"); !errors.Is(err, boom) {
		t.Errorf("Interactive = %v", err)
	}
	if _, err := f.LookPath("gone"); err == nil {
		t.Error("LookPath(gone) should fail")
	}
	if p, err := f.LookPath("git"); err != nil || !strings.HasSuffix(p, "git") {
		t.Errorf("LookPath(git) = %q, %v", p, err)
	}
	if len(f.Calls) != 2 || f.Calls[0].Kind != "capture" || f.Calls[1].Kind != "interactive" {
		t.Errorf("calls = %+v", f.Calls)
	}
}

func TestFakeHandlerScriptsEachCall(t *testing.T) {
	boom := errors.New("boom")
	f := &Fake{Handler: func(c Call) ([]byte, error) {
		if c.Name == "git" && c.Args[0] == "commit" {
			return []byte("nothing to commit"), boom
		}
		return nil, nil
	}}
	if _, err := f.Capture(context.Background(), "git", "add", "x.md"); err != nil {
		t.Errorf("add should succeed: %v", err)
	}
	if out, err := f.Capture(context.Background(), "git", "commit", "-m", "m"); !errors.Is(err, boom) || string(out) != "nothing to commit" {
		t.Errorf("commit = %q, %v", out, err)
	}
	if err := f.Interactive(context.Background(), "nvim"); err != nil {
		t.Errorf("interactive should succeed: %v", err)
	}
	if got := f.Find("git", "commit"); len(got) != 1 || got[0].Args[2] != "m" {
		t.Errorf("Find(git, commit) = %+v", got)
	}
	if got := f.Find("git"); len(got) != 2 {
		t.Errorf("Find(git) = %+v", got)
	}
}
