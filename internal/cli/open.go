package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/manningc33/journal/internal/editor"
	"github.com/manningc33/journal/internal/entry"
)

const newFlagUsage = "create a new entry for the day, in addition to any it has (28-sun2.md, 28-sun3.md, ...)"

const dateForms = "today, yesterday, YYYY-MM-DD, or -N for N days ago"

var dateKeywords = []string{
	"today\ttoday's entry",
	"yesterday\tyesterday's entry",
}

var offsetRe = regexp.MustCompile(`^-(\d+)$`)

func newOpenCmd(a App) *cobra.Command {
	var forceNew bool
	cmd := &cobra.Command{
		Use:   "open [date] [-n]",
		Short: "Open the entry for a date, or the journal directory",
		Long: `Opens the entry for <date>, or the journal directory when no date is given.

<date> is one of:
  today, yesterday
  YYYY-MM-DD   a calendar date, e.g. 2026-06-28
  -N           N days ago (e.g. -3)

A past day that has no entry is reported, not created: pass -n to create it,
or set [open] create_past = true to always create. An entry created for a
past day gets the [entry] header_past header, which by default has no time
of day. Entries are never created for a future date.`,
		Example: `  journal open             the journal directory
  journal open yesterday
  journal open 2026-06-28
  journal open -3
  journal open -3 -n   create an entry for that day, or add another to it`,
		// -N is not a flag pflag can express, so offsets are pulled out before pflag runs.
		DisableFlagParsing:    true,
		DisableFlagsInUseLine: true,
		ValidArgsFunction: func(_ *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			if strings.HasPrefix(toComplete, "-") {
				return []string{"-n\tcreate an additional entry for the day", "--new\tcreate an additional entry for the day"}, cobra.ShellCompDirectiveNoFileComp
			}
			return dateKeywords, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, raw []string) error {
			if len(raw) == 0 {
				cfg, err := a.config()
				if err != nil {
					return err
				}
				return editor.OpenPlain(cmd.Context(), a.Runner, cfg.Editor, a.getenv, cfg.JournalDir)
			}
			// Offsets look like flags, so they are set aside before pflag runs.
			var offsets, rest []string
			for _, arg := range raw {
				if offsetRe.MatchString(arg) {
					offsets = append(offsets, arg)
				} else {
					rest = append(rest, arg)
				}
			}
			if err := parseFlags(cmd, rest); err != nil {
				return fmt.Errorf("%w (run `journal open -h`)", err)
			}
			if help, _ := cmd.Flags().GetBool("help"); help {
				return cmd.Help()
			}
			dates := slices.Concat(offsets, cmd.Flags().Args())
			if len(dates) != 1 {
				return fmt.Errorf("open takes one date: %s (run `journal open -h`)", dateForms)
			}
			date, err := parseDate(dates[0], a.now())
			if err != nil {
				return err
			}
			return a.openEntry(cmd.Context(), date, forceNew)
		},
	}
	cmd.Flags().BoolVarP(&forceNew, "new", "n", false, newFlagUsage)
	return cmd
}

// The result keeps now's time of day and zone, which a new entry's header shows.
func parseDate(arg string, now time.Time) (time.Time, error) {
	switch strings.ToLower(arg) {
	case "today":
		return now, nil
	case "yesterday":
		return now.AddDate(0, 0, -1), nil
	}
	if m := offsetRe.FindStringSubmatch(arg); m != nil {
		days, err := strconv.Atoi(m[1])
		if err != nil {
			return time.Time{}, fmt.Errorf("day offset %s is out of range", arg)
		}
		return now.AddDate(0, 0, -days), nil
	}
	d, err := time.Parse("2006-01-02", arg)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid date %q: use %s", arg, dateForms)
	}
	return time.Date(d.Year(), d.Month(), d.Day(), now.Hour(), now.Minute(), now.Second(), now.Nanosecond(), now.Location()), nil
}

func (a App) openEntry(ctx context.Context, date time.Time, forceNew bool) error {
	cfg, err := a.config()
	if err != nil {
		return err
	}

	e := entry.For(cfg.JournalDir, date, cfg.Entry)
	target := e.Path
	if forceNew {
		target = nextVariant(e.Dir, filepath.Base(e.Path))
	}
	if _, err := os.Stat(target); errors.Is(err, os.ErrNotExist) {
		when := compareDays(date, a.now())
		switch {
		case when > 0:
			return fmt.Errorf("%s is in the future: entries are only created for today and earlier", date.Format("2006-01-02"))
		case when < 0 && !cfg.Open.CreatePast && !forceNew:
			return fmt.Errorf("no entry for %s (use -n to create it)", date.Format("2006-01-02"))
		}
		if err := os.MkdirAll(e.Dir, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(target, []byte(e.NewContents(cfg.Entry, when < 0)), 0o644); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	return editor.Open(ctx, a.Runner, cfg.Editor, a.getenv, target)
}

// compareDays compares calendar days, ignoring the time of day.
func compareDays(a, b time.Time) int {
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }
	return day(a).Compare(day(b))
}

// parseFlags runs normal flag parsing (inherited flags, --help) for a command
// that sets DisableFlagParsing.
func parseFlags(cmd *cobra.Command, args []string) error {
	cmd.DisableFlagParsing = false
	defer func() { cmd.DisableFlagParsing = true }()
	return cmd.ParseFlags(args)
}

func nextVariant(dir, canonicalBase string) string {
	for n := 1; ; n++ {
		p := filepath.Join(dir, entry.VariantName(canonicalBase, n))
		if _, err := os.Stat(p); errors.Is(err, os.ErrNotExist) {
			return p
		}
	}
}

// Ordered by variant number. A missing dir is no entries.
func dayEntries(dir, canonicalBase string) (paths []string, nums []int, err error) {
	ents, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	byNum := map[int]string{}
	for _, e := range ents {
		if e.IsDir() {
			continue
		}
		if n, ok := entry.VariantNum(e.Name(), canonicalBase); ok {
			byNum[n] = filepath.Join(dir, e.Name())
			nums = append(nums, n)
		}
	}
	slices.Sort(nums)
	for _, n := range nums {
		paths = append(paths, byNum[n])
	}
	return paths, nums, nil
}
