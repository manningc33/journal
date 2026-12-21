package cli

import (
	"context"
	"os"
	"path/filepath"
	"slices"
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
		{[]string{"yesterday", "-n"}, "2026/06-jun/27-sat.md"},
		{[]string{"TODAY"}, "2026/06-jun/28-sun.md"},
		{[]string{"2026-06-28"}, "2026/06-jun/28-sun.md"},
		{[]string{"2024-02-29", "-n"}, "2024/02-feb/29-thu.md"},
		{[]string{"-n", "-3"}, "2026/06-jun/25-thu.md"},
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

// today's entry carries the time, a past one does not, and open today is the
// same as today.
func TestOpenHeaders(t *testing.T) {
	read := func(rel string, args ...string) string {
		app, dir, _ := newApp(t)
		if err := app.Run(context.Background(), args); err != nil {
			t.Fatal(err)
		}
		body, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	const today, past = "# June 28, 2026 (Sunday 16:43)\n\n\n", "# June 26, 2026 (Friday)\n\n\n"
	for _, args := range [][]string{{"today"}, {"open", "today"}, {"open", "-0"}, {"open", "2026-06-28"}} {
		if got := read("2026/06-jun/28-sun.md", args...); got != today {
			t.Errorf("journal %v wrote %q, want %q", args, got, today)
		}
	}
	for _, args := range [][]string{{"open", "-2", "-n"}, {"open", "2026-06-26", "-n"}} {
		if got := read("2026/06-jun/26-fri.md", args...); got != past {
			t.Errorf("journal %v wrote %q, want %q", args, got, past)
		}
	}
}

func TestOpenNeverCreatesFutureEntries(t *testing.T) {
	for _, args := range [][]string{{"2026-06-29"}, {"2027-01-01"}, {"2026-06-29", "-n"}} {
		app, dir, fake := newApp(t)
		err := app.Run(context.Background(), append([]string{"open"}, args...))
		if err == nil || !strings.Contains(err.Error(), "is in the future") {
			t.Errorf("open %v: error = %v", args, err)
		}
		if ents, _ := os.ReadDir(dir); len(ents) != 0 || len(fake.Calls) != 0 {
			t.Errorf("open %v: wrote %v, ran %v", args, ents, fake.Calls)
		}
	}

	// One that already exists still opens.
	app, dir, fake := newApp(t)
	file := writeEntry(t, dir, "29-mon.md")
	if err := app.Run(context.Background(), []string{"open", "2026-06-29"}); err != nil {
		t.Fatal(err)
	}
	if len(fake.Calls) != 1 || fake.Calls[0].Args[len(fake.Calls[0].Args)-1] != file {
		t.Errorf("editor not opened on %s: %v", file, fake.Calls)
	}
}

// A past day with no entry is reported, unless -n or create_past says to create it.
func TestOpenPastEntries(t *testing.T) {
	app, dir, fake := newApp(t)
	file := filepath.Join(dir, "2026", "06-jun", "27-sat.md")

	err := app.Run(context.Background(), []string{"open", "yesterday"})
	if err == nil || err.Error() != "no entry for 2026-06-27 (use -n to create it)" {
		t.Fatalf("error = %v", err)
	}
	if ents, _ := os.ReadDir(dir); len(ents) != 0 || len(fake.Calls) != 0 {
		t.Fatalf("wrote %v, ran %v", ents, fake.Calls)
	}

	// -n creates it, and after that plain open finds it.
	for _, args := range [][]string{{"open", "yesterday", "-n"}, {"open", "yesterday"}} {
		if err := app.Run(context.Background(), args); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		if got := fake.Calls[len(fake.Calls)-1]; got.Args[len(got.Args)-1] != file {
			t.Errorf("%v: editor not opened on %s: %v", args, file, got)
		}
	}

	// Today's entry never needs -n.
	if err := app.Run(context.Background(), []string{"open", "today"}); err != nil {
		t.Fatal(err)
	}

	cfg := "journal_dir = '" + dir + "'\n[open]\ncreate_past = true\n"
	if err := os.WriteFile(app.ConfigPath, []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := app.Run(context.Background(), []string{"open", "-3"}); err != nil {
		t.Fatalf("create_past = true: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "2026", "06-jun", "25-thu.md")); err != nil {
		t.Errorf("create_past = true: %v", err)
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

func TestOpenWithoutDateOpensJournalDir(t *testing.T) {
	app, dir, fake := newApp(t)
	if err := app.Run(context.Background(), []string{"open"}); err != nil {
		t.Fatal(err)
	}
	if len(fake.Calls) != 1 || !slices.Equal(fake.Calls[0].Args, []string{dir}) {
		t.Errorf("editor calls = %v, want one with only %s", fake.Calls, dir)
	}
}

func TestOpenRejectsBadDates(t *testing.T) {
	cases := map[string][]string{
		"flag, no date":   {"-n"},
		"two dates":       {"today", "yesterday"},
		"offset and date": {"-1", "today"},
		"word":            {"someday"},
		"tomorrow":        {"tomorrow"},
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
	for _, word := range []string{"today", "yesterday"} {
		if !strings.Contains(got, word) {
			t.Errorf("open completion = %q, want %s", got, word)
		}
	}
	if got := complete(t, "open", "-"); !strings.Contains(got, "--new") {
		t.Errorf("open flag completion = %q, want --new", got)
	}
}
