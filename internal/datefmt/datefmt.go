// Package datefmt formats and parses dates with strftime patterns, on top of
// timefmt-go.
package datefmt

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/itchyny/timefmt-go"
)

var sample = time.Date(2026, 6, 28, 16, 43, 9, 0, time.UTC)

// Formatting prints unknown specifiers verbatim and only parsing rejects them,
// so a sample date is formatted and parsed back.
func Validate(pattern string) error {
	_, err := timefmt.Parse(timefmt.Format(sample, pattern), pattern)
	if err == nil {
		return nil
	}
	// The library's outer error repeats the sample text; keep the reason.
	if reason := errors.Unwrap(err); reason != nil {
		err = reason
	}
	return fmt.Errorf("date format %q: %w", pattern, err)
}

var (
	token  = regexp.MustCompile(`(?s)%.|[^%]+`)
	spaces = regexp.MustCompile(` +`)
)

// Format never fails; check patterns with Validate first. Runs of spaces are
// collapsed, so %e leaves no double space on single-digit days.
func Format(pattern string, t time.Time) string {
	return spaces.ReplaceAllString(timefmt.Format(t, pattern), " ")
}

// Parse ignores case and runs of spaces, matching what Format and the case
// settings do to rendered text. It accepts impossible dates and wrong weekdays; callers
// re-format the result and compare (entry.DateFromPath).
func Parse(pattern, value string) (time.Time, error) {
	pattern = token.ReplaceAllStringFunc(pattern, func(s string) string {
		if s[0] == '%' {
			return s
		}
		return strings.ToLower(s)
	})
	squeeze := func(s string) string { return spaces.ReplaceAllString(s, " ") }
	return timefmt.Parse(squeeze(strings.ToLower(value)), squeeze(pattern))
}
