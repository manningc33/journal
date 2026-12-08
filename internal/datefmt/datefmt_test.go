package datefmt

import (
	"strings"
	"testing"
	"time"
)

// ref is the parity example from the original scripts: Sunday afternoon.
var ref = time.Date(2026, 6, 28, 16, 43, 9, 0, time.UTC)

func TestFormatMatchesOriginalScripts(t *testing.T) {
	d := time.Date(2026, 6, 28, 16, 43, 0, 0, time.UTC)
	if got := Format("%Y/%m-%b", d); got != "2026/06-Jun" {
		t.Errorf("dir = %q", got)
	}
	if got := Format("%d-%a.md", d); got != "28-Sun.md" {
		t.Errorf("file = %q", got)
	}
	if got := Format("%Y-%m-%d", d); got != "2026-06-28" {
		t.Errorf("commit = %q", got)
	}
	if got := Format("# %B %e, %Y (%A %H:%M)", d); got != "# June 28, 2026 (Sunday 16:43)" {
		t.Errorf("header = %q", got)
	}
}

// Literal text that looks like a Go layout token must come out untouched.
func TestFormatLeavesLiteralsAlone(t *testing.T) {
	cases := map[string]string{
		"# Day 1 of %Y, Monday notes": "# Day 1 of 2026, Monday notes",
		"2006-01-02 15:04:05 PM %Y":   "2006-01-02 15:04:05 PM 2026",
		"%Y年%m月%d日":                   "2026年06月28日",
		"%e|%I %p|%j|100%%":           "28|04 PM|179|100%",
	}
	for pattern, want := range cases {
		if err := Validate(pattern); err != nil {
			t.Errorf("Validate(%q): %v", pattern, err)
		}
		if got := Format(pattern, ref); got != want {
			t.Errorf("Format(%q) = %q, want %q", pattern, got, want)
		}
	}
}

func TestValidateErrors(t *testing.T) {
	cases := map[string]string{
		"%Y-%q-%d":  `date format "%Y-%q-%d": unexpected format "%q"`,
		"%-d":       `date format "%-d": unexpected format "%-"`,
		"trailing%": `date format "trailing%": stray "%"`,
	}
	for pattern, want := range cases {
		err := Validate(pattern)
		if err == nil || err.Error() != want {
			t.Errorf("Validate(%q) = %v, want %s", pattern, err, want)
		}
	}
}

func TestParse(t *testing.T) {
	day := time.Date(2026, 6, 28, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		pattern, value string
		want           time.Time
	}{
		{"%Y-%m-%d", "2026-06-28", day},
		{"%F %T", "2026-06-28 16:43:09", ref},
		// The lowercased on-disk form of the default layout.
		{"%Y/%m-%b/%d-%a.md", "2026/06-jun/28-sun.md", day},
		// %e with its padding, and with the padding squeezed away.
		{"%B %e, %Y", "March  7, 2005", time.Date(2005, 3, 7, 0, 0, 0, 0, time.UTC)},
		{"%B %e, %Y", "march 7, 2005", time.Date(2005, 3, 7, 0, 0, 0, 0, time.UTC)},
		// Literals survive the lowercase and squeeze transforms too.
		{"Notes  ÉTÉ/%F", "notes été/2026-06-28", day},
		{"Jan 2006 PM %F", "jan 2006 pm 2026-06-28", day},
	}
	for _, c := range cases {
		got, err := Parse(c.pattern, c.value)
		if err != nil {
			t.Errorf("Parse(%q, %q): %v", c.pattern, c.value, err)
			continue
		}
		if !got.Equal(c.want) {
			t.Errorf("Parse(%q, %q) = %s, want %s", c.pattern, c.value, got, c.want)
		}
	}
}

func TestParseRejects(t *testing.T) {
	cases := []struct{ pattern, value string }{
		{"%Y-%m-%d", "2026-06-28x"}, // trailing input
		{"%Y-%m-%d", " 2026-06-28"}, // leading input
		{"%Y-%m-%d", "2026_06_28"},  // wrong literal
		{"%Y-%m-%d", "2026-13-01"},  // month 13
		{"%Y-%m-%d", ""},
		{"%d-%a.md", "28-sux.md"},
		{"a b", "ab"}, // a space needs a space
		{"%q", "x"},   // bad pattern
	}
	for _, c := range cases {
		if got, err := Parse(c.pattern, c.value); err == nil {
			t.Errorf("Parse(%q, %q) = %s, want an error", c.pattern, c.value, got)
		}
	}
}

// Every day of a leap year and a common year survives format then parse, in
// the default path layout and the header's long form, whatever the case.
func TestRoundTripEveryDay(t *testing.T) {
	for _, pattern := range []string{"%Y/%m-%b/%d-%a.md", "%B %e, %Y (%A)"} {
		for _, year := range []int{2024, 2026} {
			for d := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC); d.Year() == year; d = d.AddDate(0, 0, 1) {
				text := Format(pattern, d)
				for _, text := range []string{text, strings.ToLower(text), strings.ToUpper(text)} {
					got, err := Parse(pattern, text)
					if err != nil {
						t.Fatalf("Parse(%q, %q): %v", pattern, text, err)
					}
					if !got.Equal(d) {
						t.Fatalf("Parse(%q, %q) = %s, want %s", pattern, text, got, d)
					}
				}
			}
		}
	}
}
