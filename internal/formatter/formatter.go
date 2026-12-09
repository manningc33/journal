// Package formatter runs the markdown formatter over an entry. A disabled or
// missing formatter is skipped with a warning, as in the original script.
package formatter

import (
	"context"
	"fmt"
	"io"
	"os"

	"github.com/manningc33/journal/internal/config"
	"github.com/manningc33/journal/internal/run"
)

// Run formats file in place. Formatting is optional: it does nothing unless
// cfg.Enabled, and a formatter that is not installed is skipped with a warning.
func Run(ctx context.Context, w io.Writer, r run.Runner, cfg config.FormatterConfig, file string) error {
	if !cfg.Enabled {
		return nil
	}

	bin, _, ok := Find(r, cfg)
	if !ok {
		fmt.Fprintf(w, "! warning: %s not found; skipping formatting\n", cfg.Cmd)
		return nil
	}

	args := append(append([]string{}, cfg.Args...), file)
	if out, err := r.Capture(ctx, bin, args...); err != nil {
		return fmt.Errorf("format %s: %w: %s", file, err, out)
	}
	fmt.Fprintf(w, "✓ formatted with %s\n", cfg.Cmd)
	return nil
}

// Find looks on PATH, then at the configured fallback path.
func Find(r run.Runner, cfg config.FormatterConfig) (path string, fallback, ok bool) {
	if path, err := r.LookPath(cfg.Cmd); err == nil {
		return path, false, true
	}
	if cfg.FallbackPath != "" {
		if _, err := os.Stat(cfg.FallbackPath); err == nil {
			return cfg.FallbackPath, true, true
		}
	}
	return "", false, false
}
