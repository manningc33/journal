// Package datefmt formats and parses dates with strftime patterns, the same
// ones the original shell scripts fed to date(1). It is a thin layer over
// timefmt-go. One pattern serves both directions, which is what lets entry map
// a date to a path and back.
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

// Validate reports whether pattern can be used. Formatting writes out what it
// does not understand verbatim and only parsing rejects it, so a sample date
// is formatted and parsed back.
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

// Format renders t with pattern. It never fails, so check patterns with
// Validate first (config.Load does).
func Format(pattern string, t time.Time) string {
	return timefmt.Format(t, pattern)
}

var (
	// A specifier, or a run of literal text.
	token  = regexp.MustCompile(`(?s)%.|[^%]+`)
	spaces = regexp.MustCompile(` +`)
)

// Parse extracts a UTC time from value, which must match the whole pattern.
//
// It tolerates what config's transforms do to formatted text: case is
// ignored and a run of spaces matches any run of spaces. It also accepts
// impossible dates such as June 31 and a weekday that contradicts the date.
// Callers that need exactness re-format the result and compare
// (entry.DateFromPath does).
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
