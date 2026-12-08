// Package run puts external programs behind an interface, so callers can be
// tested without spawning processes.
package run

import (
	"context"
	"os"
	"os/exec"
)

type Runner interface {
	// Interactive attaches the command to the terminal, for the editor.
	Interactive(ctx context.Context, name string, args ...string) error
	// Capture returns combined stdout and stderr.
	Capture(ctx context.Context, name string, args ...string) ([]byte, error)
	LookPath(name string) (string, error)
}

type OS struct{}

// Interactive implements Runner.
func (OS) Interactive(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func (OS) Capture(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}

func (OS) LookPath(name string) (string, error) {
	return exec.LookPath(name)
}
