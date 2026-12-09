package entry

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/manningc33/journal/internal/datefmt"
)

// Format holds the strftime patterns for paths, the header and the commit date.
type Format struct {
	Dir        string    `toml:"dir"`         // directory under the journal root, e.g. "%Y/%m-%b"
	File       string    `toml:"file"`        // filename, e.g. "%d-%a.md"
	Header     string    `toml:"header"`      // first line of a new entry
	HeaderPast string    `toml:"header_past"` // the same for an entry created for a past day
	Commit     string    `toml:"commit"`      // date prefix of the commit message
	Transform  Transform `toml:"transform"`
}

// Transform matches the original scripts' `tr -s ' '` and lowercasing.
type Transform struct {
	Lowercase     bool `toml:"lowercase"`
	SqueezeSpaces bool `toml:"squeeze_spaces"`
}

// DefaultFormat returns the layout of the original today.sh / jcommit.sh.
func DefaultFormat() Format {
	return Format{
		Dir:        "%Y/%m-%b",
		File:       "%d-%a.md",
		Header:     "# %B %e, %Y (%A %H:%M)",
		HeaderPast: "# %B %e, %Y (%A)",
		Commit:     "%Y-%m-%d",
		Transform:  Transform{Lowercase: true, SqueezeSpaces: true},
	}
}

// Render does not validate: a bad specifier is rendered verbatim.
func (f Format) Render(pattern string, t time.Time) string {
	return f.Transform.apply(datefmt.Format(pattern, t))
}

var multiSpace = regexp.MustCompile(` +`)

func (t Transform) apply(s string) string {
	if t.SqueezeSpaces {
		s = multiSpace.ReplaceAllString(s, " ")
	}
	if t.Lowercase {
		s = strings.ToLower(s)
	}
	return s
}

// RelPath is slash-separated.
func (f Format) RelPath(date time.Time) string {
	return path.Join(filepath.ToSlash(f.Render(f.Dir, date)), f.Render(f.File, date))
}

func (f Format) pathPattern() string {
	if f.Dir == "" {
		return f.File
	}
	return f.Dir + "/" + f.File
}

// Errors start with the offending config key.
func (f Format) Validate() error {
	for _, p := range []struct{ key, pattern string }{
		{"format.dir", f.Dir},
		{"format.file", f.File},
		{"format.header", f.Header},
		{"format.header_past", f.HeaderPast},
		{"format.commit", f.Commit},
	} {
		if err := datefmt.Validate(p.pattern); err != nil {
			return fmt.Errorf("%s: %w", p.key, err)
		}
	}

	switch {
	case f.File == "":
		return errors.New("format.file: must not be empty")
	case strings.ContainsAny(f.File, `/\`):
		return errors.New("format.file: must not contain a path separator; put directories in format.dir")
	case strings.Contains(f.Dir, `\`):
		return errors.New(`format.dir: use / between directories, not \`)
	case strings.HasPrefix(f.Dir, "/") || filepath.VolumeName(f.Dir) != "":
		return errors.New("format.dir: must be relative to journal_dir, not an absolute path")
	}
	for _, seg := range strings.Split(f.Dir, "/") {
		if strings.TrimSpace(seg) == ".." {
			return errors.New(`format.dir: must not contain ".." (entries have to stay inside journal_dir)`)
		}
	}

	for _, d := range sampleDates() {
		rel := f.RelPath(d)
		got, err := dateFromRel(rel, f)
		if err != nil || got.Year() != d.Year() || got.YearDay() != d.YearDay() {
			return fmt.Errorf("format.dir and format.file must together contain the year, month and day "+
				`(as in "%%Y/%%m-%%b" and "%%d-%%a.md"): %s renders as %q, which does not read back as that date`,
				d.Format("2006-01-02"), rel)
		}
		name := path.Base(rel)
		stem := strings.TrimSuffix(name, path.Ext(name))
		if stem != "" && isDigit(stem[len(stem)-1]) {
			return fmt.Errorf("format.file: %q renders names that end in a digit before the extension (%s), "+
				"so an extra same-day entry (%s) could not be told apart from another date; "+
				"end the name with a non-digit such as %%a",
				f.File, name, VariantName(name, 2))
		}
	}
	return nil
}

// Every day of a leap year, plus the year boundaries around it.
func sampleDates() []time.Time {
	at := func(y int, m time.Month, d int) time.Time {
		return time.Date(y, m, d, 16, 43, 9, 0, time.UTC)
	}
	var dates []time.Time
	for d := at(2024, 1, 1); d.Year() == 2024; d = d.AddDate(0, 0, 1) {
		dates = append(dates, d)
	}
	for _, y := range []int{1999, 2000, 2025, 2026, 2027} {
		dates = append(dates, at(y, 1, 1), at(y, 12, 31))
	}
	return dates
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }
