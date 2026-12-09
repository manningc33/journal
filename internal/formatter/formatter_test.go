package formatter

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/manningc33/journal/internal/config"
	"github.com/manningc33/journal/internal/run"
)

func TestRunDisabledIsNoop(t *testing.T) {
	fake := &run.Fake{}
	cfg := config.FormatterConfig{Enabled: false}
	if err := Run(context.Background(), io.Discard, fake, cfg, "x.md"); err != nil {
		t.Fatal(err)
	}
	if len(fake.Calls) != 0 {
		t.Errorf("expected no calls, got %v", fake.Calls)
	}
}

func TestRunRunsWhenFound(t *testing.T) {
	fake := &run.Fake{}
	cfg := config.FormatterConfig{Enabled: true, Cmd: "markdownlint-cli2", Args: []string{"--fix"}}
	if err := Run(context.Background(), io.Discard, fake, cfg, "x.md"); err != nil {
		t.Fatal(err)
	}
	if len(fake.Calls) != 1 {
		t.Fatalf("calls = %v", fake.Calls)
	}
	got := fake.Calls[0]
	if got.Kind != "capture" || got.Args[len(got.Args)-1] != "x.md" {
		t.Errorf("call = %+v", got)
	}
}

func TestRunSkipsWhenMissing(t *testing.T) {
	fake := &run.Fake{NotFound: map[string]bool{"markdownlint-cli2": true}}
	cfg := config.FormatterConfig{Enabled: true, Cmd: "markdownlint-cli2", FallbackPath: "/nonexistent/bin"}
	var buf strings.Builder
	if err := Run(context.Background(), &buf, fake, cfg, "x.md"); err != nil {
		t.Fatal(err)
	}
	if len(fake.Calls) != 0 {
		t.Errorf("expected formatting skipped, got calls %v", fake.Calls)
	}
	if !strings.Contains(buf.String(), "skipping formatting") {
		t.Errorf("expected warning, got %q", buf.String())
	}
}

func TestRunFailure(t *testing.T) {
	failing := func() *run.Fake {
		return &run.Fake{Handler: func(run.Call) ([]byte, error) { return []byte("MD999"), errors.New("exit status 1") }}
	}
	cfg := config.FormatterConfig{Enabled: true, Cmd: "fmtr", OnFailure: config.OnFailureAbort}

	var buf strings.Builder
	err := Run(context.Background(), &buf, failing(), cfg, "x.md")
	if err == nil || err.Error() != "format x.md: exit status 1: MD999" || buf.Len() != 0 {
		t.Errorf("abort: error = %v, output = %q", err, buf.String())
	}

	cfg.OnFailure = config.OnFailureWarn
	if err := Run(context.Background(), &buf, failing(), cfg, "x.md"); err != nil {
		t.Fatalf("warn: %v", err)
	}
	if got, want := buf.String(), "! warning: format x.md: exit status 1: MD999\n"; got != want {
		t.Errorf("warn: output = %q, want %q", got, want)
	}

	// Ctrl-C during the formatter still stops the commit.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Run(ctx, io.Discard, failing(), cfg, "x.md"); err == nil {
		t.Error("warn: a cancelled run was downgraded to a warning")
	}
}

func TestFind(t *testing.T) {
	fallback := filepath.Join(t.TempDir(), "fmtr")
	if err := os.WriteFile(fallback, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := config.FormatterConfig{Enabled: true, Cmd: "fmtr", FallbackPath: fallback}

	if path, fb, ok := Find(&run.Fake{}, cfg); !ok || fb || path != "/fake/bin/fmtr" {
		t.Errorf("on PATH: %q, %v, %v", path, fb, ok)
	}
	missing := &run.Fake{NotFound: map[string]bool{"fmtr": true}}
	if path, fb, ok := Find(missing, cfg); !ok || !fb || path != fallback {
		t.Errorf("fallback: %q, %v, %v", path, fb, ok)
	}
	cfg.FallbackPath = filepath.Join(t.TempDir(), "gone")
	if _, _, ok := Find(missing, cfg); ok {
		t.Error("found a formatter that is nowhere")
	}
}
