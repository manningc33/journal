package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenDateForms(t *testing.T) {
	// testNow is Sunday 2026-06-28.
	cases := []struct {
		args []string
		want string // relative entry path
	}{
		{[]string{"today"}, "2026/06-jun/28-sun.md"},
		{[]string{"yesterday"}, "2026/06-jun/27-sat.md"},
		{[]string{"tomorrow"}, "2026/06-jun/29-mon.md"},
		{[]string{"TODAY"}, "2026/06-jun/28-sun.md"},
		{[]string{"2026-06-28"}, "2026/06-jun/28-sun.md"},
		{[]string{"2024-02-29"}, "2024/02-feb/29-thu.md"},
		{[]string{"2027-01-01"}, "2027/01-jan/01-fri.md"},
		{[]string{"-3"}, "2026/06-jun/25-thu.md"},
		{[]string{"-n", "yesterday"}, "2026/06-jun/27-sat.md"},
		{[]string{"-3", "--new"}, "2026/06-jun/25-thu.md"},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			app, dir, fake := newApp(t)
			if err := app.Run(context.Background(), append([]string{"open"}, tc.args...)); err != nil {
				t.Fatal(err)
			}
			want := filepath.Join(dir, filepath.FromSlash(tc.want))
			if _, err := os.Stat(want); err != nil {
				t.Fatalf("entry not created: %v", err)
			}
			if len(fake.Calls) != 1 || fake.Calls[0].Args[len(fake.Calls[0].Args)-1] != want {
				t.Errorf("editor not opened on %s: %v", want, fake.Calls)
			}
		})
	}
}

// The header of an entry for another day uses that day's date and the
// current time, exactly as `today -N` does.
func TestOpenMatchesTodayOffset(t *testing.T) {
	read := func(args ...string) string {
		app, dir, _ := newApp(t)
		if err := app.Run(context.Background(), args); err != nil {
			t.Fatal(err)
		}
		body, err := os.ReadFile(filepath.Join(dir, "2026", "06-jun", "26-fri.md"))
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	viaToday := read("today", "-2")
	if viaToday != "# june 26, 2026 (friday 16:43)\n\n\n" {
		t.Fatalf("today -2 wrote %q", viaToday)
	}
	for _, args := range [][]string{{"open", "-2"}, {"open", "2026-06-26"}} {
		if got := read(args...); got != viaToday {
			t.Errorf("journal %v wrote %q, want %q", args, got, viaToday)
		}
	}
}

func TestOpenNewAddsVariant(t *testing.T) {
	app, dir, fake := newApp(t)
	for range 2 {
		if err := app.Run(context.Background(), []string{"open", "yesterday", "-n"}); err != nil {
			t.Fatal(err)
		}
	}
	want := filepath.Join(dir, "2026", "06-jun", "27-sat2.md")
	if got := fake.Calls[1].Args[len(fake.Calls[1].Args)-1]; got != want {
		t.Errorf("second open -n used %s, want %s", got, want)
	}
}

func TestOpenRejectsBadDates(t *testing.T) {
	cases := map[string][]string{
		"no date":         {},
		"two dates":       {"today", "yesterday"},
		"offset and date": {"-1", "today"},
		"word":            {"someday"},
		"impossible":      {"2026-06-31"},
		"not a leap year": {"2026-02-29"},
		"month 13":        {"2026-13-01"},
		"short form":      {"2026-6-28"},
		"slashes":         {"2026/06/28"},
		"plus offset":     {"+3"},
		"huge offset":     {"-99999999999999999999"},
		"unknown flag":    {"today", "-x"},
	}
	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			app, dir, fake := newApp(t)
			err := app.Run(context.Background(), append([]string{"open"}, args...))
			if err == nil {
				t.Fatal("expected an error")
			}
			if len(fake.Calls) != 0 {
				t.Errorf("editor launched: %v", fake.Calls)
			}
			if ents, _ := os.ReadDir(dir); len(ents) != 0 {
				t.Errorf("journal dir was written to: %v", ents)
			}
			if name == "word" || name == "impossible" {
				if !strings.Contains(err.Error(), "YYYY-MM-DD") || !strings.Contains(err.Error(), "yesterday") {
					t.Errorf("error %q does not list the accepted forms", err)
				}
			}
		})
	}
}

func TestOpenCompletion(t *testing.T) {
	got := complete(t, "open", "")
	for _, word := range []string{"today", "yesterday", "tomorrow"} {
		if !strings.Contains(got, word) {
			t.Errorf("open completion = %q, want %s", got, word)
		}
	}
	if got := complete(t, "open", "-"); !strings.Contains(got, "--new") {
		t.Errorf("open flag completion = %q, want --new", got)
	}
}
