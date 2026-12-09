package entry

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func date() time.Time { return time.Date(2026, 6, 28, 16, 43, 0, 0, time.UTC) }

// scriptFormat is the layout of the original today.sh / jcommit.sh: the
// defaults with lowercase headers.
func scriptFormat() Format {
	f := DefaultFormat()
	f.HeaderCase = CaseLower
	return f
}

// By default paths are lowercase and headers keep the case strftime renders;
// the two settings are independent.
func TestCaseSettings(t *testing.T) {
	d := time.Date(2026, 6, 7, 9, 5, 0, 0, time.UTC)
	cases := []struct {
		pathCase, headerCase string
		rel, header, past    string
	}{
		{CaseLower, CaseKeep, "2026/06-jun/07-sun.md", "# June 7, 2026 (Sunday 09:05)", "# June 7, 2026 (Sunday)"},
		{CaseLower, CaseLower, "2026/06-jun/07-sun.md", "# june 7, 2026 (sunday 09:05)", "# june 7, 2026 (sunday)"},
		{CaseKeep, CaseKeep, "2026/06-Jun/07-Sun.md", "# June 7, 2026 (Sunday 09:05)", "# June 7, 2026 (Sunday)"},
		{CaseKeep, CaseLower, "2026/06-Jun/07-Sun.md", "# june 7, 2026 (sunday 09:05)", "# june 7, 2026 (sunday)"},
	}
	if f := DefaultFormat(); f.PathCase != cases[0].pathCase || f.HeaderCase != cases[0].headerCase {
		t.Errorf("defaults = %q, %q", f.PathCase, f.HeaderCase)
	}
	for _, tc := range cases {
		f := DefaultFormat()
		f.PathCase, f.HeaderCase = tc.pathCase, tc.headerCase
		if err := f.Validate(); err != nil {
			t.Fatalf("%+v: %v", tc, err)
		}
		e := For("/root", d, f)
		if want := filepath.FromSlash("/root/" + tc.rel); e.Path != want {
			t.Errorf("path = %q, want %q", e.Path, want)
		}
		if got := e.NewContents(f, false); got != tc.header+"\n\n\n" {
			t.Errorf("header = %q, want %q", got, tc.header)
		}
		if got := e.NewContents(f, true); got != tc.past+"\n\n\n" {
			t.Errorf("past header = %q, want %q", got, tc.past)
		}
		if got, err := DateFromPath("/root", e.Path, f); err != nil || got.YearDay() != d.YearDay() {
			t.Errorf("DateFromPath(%q) = %v, %v", e.Path, got, err)
		}
	}
}

func TestForLayout(t *testing.T) {
	f := scriptFormat()
	e := For("/root", date(), f)
	if want := filepath.FromSlash("/root/2026/06-jun"); e.Dir != want {
		t.Errorf("dir = %q, want %q", e.Dir, want)
	}
	if want := filepath.FromSlash("/root/2026/06-jun/28-sun.md"); e.Path != want {
		t.Errorf("path = %q, want %q", e.Path, want)
	}
}

func TestNewContents(t *testing.T) {
	f := scriptFormat()
	e := For("/root", date(), f)
	if got, want := e.NewContents(f, false), "# june 28, 2026 (sunday 16:43)\n\n\n"; got != want {
		t.Errorf("contents = %q, want %q", got, want)
	}
	if got, want := e.NewContents(f, true), "# june 28, 2026 (sunday)\n\n\n"; got != want {
		t.Errorf("past contents = %q, want %q", got, want)
	}
}

func TestDateFromPathRoundTrips(t *testing.T) {
	f := scriptFormat()
	root := t.TempDir()
	path := filepath.Join(root, "2026", "06-jun", "28-sun.md")
	got, err := DateFromPath(root, path, f)
	if err != nil {
		t.Fatal(err)
	}
	if got.Format("2006-01-02") != "2026-06-28" {
		t.Errorf("date = %s", got.Format("2006-01-02"))
	}
}

func TestVariantName(t *testing.T) {
	cases := map[int]string{1: "28-sun.md", 2: "28-sun2.md", 3: "28-sun3.md", 10: "28-sun10.md"}
	for n, want := range cases {
		if got := VariantName("28-sun.md", n); got != want {
			t.Errorf("VariantName(n=%d) = %q, want %q", n, got, want)
		}
	}
}

func TestVariantNum(t *testing.T) {
	cases := []struct {
		name string
		n    int
		ok   bool
	}{
		{"28-sun.md", 1, true},
		{"28-sun2.md", 2, true},
		{"28-sun10.md", 10, true},
		{"28-mon.md", 0, false},  // different day
		{"28-sun.txt", 0, false}, // different extension
		{"28-sunx.md", 0, false}, // non-numeric suffix
	}
	for _, c := range cases {
		if n, ok := VariantNum(c.name, "28-sun.md"); n != c.n || ok != c.ok {
			t.Errorf("VariantNum(%q) = (%d,%v), want (%d,%v)", c.name, n, ok, c.n, c.ok)
		}
	}
}

func TestDateFromPathVariant(t *testing.T) {
	f := scriptFormat()
	root := t.TempDir()
	path := filepath.Join(root, "2026", "06-jun", "28-sun2.md")
	got, err := DateFromPath(root, path, f)
	if err != nil {
		t.Fatal(err)
	}
	if got.Format("2006-01-02") != "2026-06-28" {
		t.Errorf("date = %s", got.Format("2006-01-02"))
	}
}

func TestDateFromPathRejectsWrongWeekday(t *testing.T) {
	f := scriptFormat()
	root := t.TempDir()
	// 28th June 2026 is a Sunday; "mon" is inconsistent.
	path := filepath.Join(root, "2026", "06-jun", "28-mon.md")
	if _, err := DateFromPath(root, path, f); err == nil {
		t.Error("expected error for inconsistent weekday")
	}
}

func TestDateFromPathRejectsOutsideRoot(t *testing.T) {
	f := scriptFormat()
	if _, err := DateFromPath(t.TempDir(), "/elsewhere/2026/06-jun/28-sun.md", f); err == nil {
		t.Error("expected error for path outside root")
	}
}

func TestCustomFormatRoundTrips(t *testing.T) {
	f := scriptFormat()
	f.Dir = "Log 1/%Y/Monday notes %m"
	f.File = "Day 1 - %e %B.md"
	root := t.TempDir()
	for _, day := range []int{7, 28} {
		d := time.Date(2026, 6, day, 0, 0, 0, 0, time.UTC)
		for _, tr := range []string{CaseLower, CaseKeep} {
			f.PathCase = tr
			e := For(root, d, f)
			got, err := DateFromPath(root, e.Path, f)
			if err != nil {
				t.Errorf("%+v: DateFromPath(%q): %v", tr, e.Path, err)
				continue
			}
			if !got.Equal(d) {
				t.Errorf("%+v: DateFromPath(%q) = %s, want %s", tr, e.Path, got, d)
			}
		}
	}

	f.PathCase = CaseLower
	if want := filepath.Join(root, "log 1", "2026", "monday notes 06", "day 1 - 7 june.md"); For(root, time.Date(2026, 6, 7, 0, 0, 0, 0, time.UTC), f).Path != want {
		t.Errorf("path = %q, want %q", For(root, time.Date(2026, 6, 7, 0, 0, 0, 0, time.UTC), f).Path, want)
	}
	// Parse is lenient about case and spaces; the round trip is not.
	for _, name := range []string{"Day 1 - 7 June.md", "day 1 -  7 june.md", "day 2 - 7 june.md", "day 1 - 07 june.md"} {
		path := filepath.Join(root, "log 1", "2026", "monday notes 06", name)
		if _, err := DateFromPath(root, path, f); err == nil {
			t.Errorf("DateFromPath(%q): expected an error", path)
		}
	}
}

func TestValidateAcceptsDefaults(t *testing.T) {
	if err := scriptFormat().Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestValidate(t *testing.T) {
	with := func(edit func(*Format)) Format {
		f := scriptFormat()
		edit(&f)
		return f
	}
	cases := []struct {
		name string
		f    Format
		want string // empty means valid
	}{
		{"year only in the file", with(func(f *Format) { f.Dir, f.File = "", "%Y-%m-%d-%a.md" }), ""},
		{"literal words and digits", with(func(f *Format) { f.Dir, f.File = "Log 1/%Y/Monday %m", "Day 1 - %d %B.md" }), ""},
		{"time of day in the name", with(func(f *Format) { f.File = "%d-%H%M-%a.md" }), ""},
		{"case kept", with(func(f *Format) { f.PathCase = CaseKeep; f.File = "%e %B, %a.md" }), ""},
		{"unknown path_case", with(func(f *Format) { f.PathCase = "upper" }), `entry.path_case: must be "keep" or "lower", got "upper"`},
		{"empty header_case", with(func(f *Format) { f.HeaderCase = "" }), `entry.header_case: must be "keep" or "lower", got ""`},

		{"no year", with(func(f *Format) { f.Dir = "notes" }), "entry.dir and entry.file must together contain the year, month and day"},
		{"no month", with(func(f *Format) { f.Dir = "%Y" }), "entry.dir and entry.file must together contain"},
		{"no day", with(func(f *Format) { f.File = "entry-%a.md" }), "entry.dir and entry.file must together contain"},
		{"weekday only", with(func(f *Format) { f.Dir, f.File = "%Y", "%A.md" }), "entry.dir and entry.file must together contain"},
		{"digit before the extension", with(func(f *Format) { f.File = "%Y-%m-%d.md" }), "entry.file: \"%Y-%m-%d.md\" renders names that end in a digit"},
		{"digit with no extension", with(func(f *Format) { f.File = "%a-%d" }), "renders names that end in a digit"},
		{"literal digit ending", with(func(f *Format) { f.File = "%d-%a v2.md" }), "renders names that end in a digit"},
		{"empty file", with(func(f *Format) { f.File = "" }), "entry.file: must not be empty"},
		{"slash in file", with(func(f *Format) { f.File = "%m/%d-%a.md" }), "entry.file: must not contain a path separator"},
		{"backslash in file", with(func(f *Format) { f.File = `%m\%d-%a.md` }), "entry.file: must not contain a path separator"},
		{"backslash in dir", with(func(f *Format) { f.Dir = `%Y\%m-%b` }), "entry.dir: use / between directories"},
		{"absolute dir", with(func(f *Format) { f.Dir = "/%Y/%m-%b" }), "entry.dir: must be relative to journal_dir"},
		{"parent dir", with(func(f *Format) { f.Dir = "../%Y/%m-%b" }), `entry.dir: must not contain ".."`},
		{"parent dir inside", with(func(f *Format) { f.Dir = "%Y/../../%m-%b" }), `entry.dir: must not contain ".."`},
		{"bad header specifier", with(func(f *Format) { f.Header = "# %Q" }), `entry.header: date format "# %Q": unexpected format "%Q"`},
		{"bad header_past specifier", with(func(f *Format) { f.HeaderPast = "# %Q" }), `entry.header_past: date format "# %Q": unexpected format "%Q"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.f.Validate()
			switch {
			case tc.want == "" && err != nil:
				t.Errorf("unexpected error: %v", err)
			case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
				t.Errorf("error = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestValidatedFormatsRoundTripWithVariants(t *testing.T) {
	root := t.TempDir()
	f := scriptFormat()
	f.Dir, f.File = "", "%Y-%m-%d-%a.md"
	if err := f.Validate(); err != nil {
		t.Fatal(err)
	}
	d := time.Date(2026, 6, 28, 0, 0, 0, 0, time.UTC)
	e := For(root, d, f)
	if want := filepath.Join(root, "2026-06-28-sun.md"); e.Path != want {
		t.Fatalf("path = %q, want %q", e.Path, want)
	}
	for _, name := range []string{"2026-06-28-sun.md", "2026-06-28-sun2.md", "2026-06-28-sun13.md"} {
		got, err := DateFromPath(root, filepath.Join(root, name), f)
		if err != nil || !got.Equal(d) {
			t.Errorf("DateFromPath(%s) = %v, %v", name, got, err)
		}
	}
	if _, err := DateFromPath(root, filepath.Join(root, "sub", "2026-06-28-sun.md"), f); err == nil {
		t.Error("an entry in a subdirectory should not match a format with no dir")
	}
}
