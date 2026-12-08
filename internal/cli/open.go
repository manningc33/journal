package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/manningc33/journal/internal/editor"
	"github.com/manningc33/journal/internal/entry"
)

const newFlagUsage = "create an additional new entry for the day (28-sun2.md, 28-sun3.md, ...)"

// dateForms is the list of accepted <date> arguments, for help and errors.
const dateForms = "today, yesterday, tomorrow, YYYY-MM-DD, or -N for N days ago"

var dateKeywords = []string{
	"today\ttoday's entry",
	"yesterday\tyesterday's entry",
	"tomorrow\ttomorrow's entry",
}

func newOpenCmd(a App) *cobra.Command {
	var forceNew bool
	cmd := &cobra.Command{
		Use:   "open <date> [-n]",
		Short: "Open the entry for any date",
		Long: `Opens the entry for <date>, creating it if needed.

<date> is one of:
  today, yesterday, tomorrow
  YYYY-MM-DD   a calendar date, e.g. 2026-06-28
  -N           N days ago (e.g. -3)`,
		Example: `  journal open yesterday
  journal open 2026-06-28
  journal open -3
  journal open tomorrow -n   add another entry for tomorrow`,
		// -N is not a flag pflag can express; see today.go.
		DisableFlagParsing:    true,
		DisableFlagsInUseLine: true,
		ValidArgsFunction: func(_ *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			if strings.HasPrefix(toComplete, "-") {
				return []string{"-n\tcreate an additional entry for the day", "--new\tcreate an additional entry for the day"}, cobra.ShellCompDirectiveNoFileComp
			}
			return dateKeywords, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, raw []string) error {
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

// parseDate resolves a <date> argument against now. The result keeps now's
// time of day and zone, which is what a new entry's header shows.
func parseDate(arg string, now time.Time) (time.Time, error) {
	switch strings.ToLower(arg) {
	case "today":
		return now, nil
	case "yesterday":
		return now.AddDate(0, 0, -1), nil
	case "tomorrow":
		return now.AddDate(0, 0, 1), nil
	}
	if offsetRe.MatchString(arg) {
		days, _, err := splitOffset([]string{arg})
		if err != nil {
			return time.Time{}, err
		}
		return now.AddDate(0, 0, -days), nil
	}
	d, err := time.Parse("2006-01-02", arg)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid date %q: use %s", arg, dateForms)
	}
	return time.Date(d.Year(), d.Month(), d.Day(), now.Hour(), now.Minute(), now.Second(), now.Nanosecond(), now.Location()), nil
}

// openEntry opens (creating if needed) the entry for date. forceNew creates
// an additional same-day entry instead.
func (a App) openEntry(ctx context.Context, date time.Time, forceNew bool) error {
	cfg, err := a.config()
	if err != nil {
		return err
	}

	e := entry.For(cfg.JournalDir, date, cfg.Format)
	if err := os.MkdirAll(e.Dir, 0o755); err != nil {
		return err
	}

	target := e.Path
	if forceNew {
		target = nextVariant(e.Dir, filepath.Base(e.Path))
	}
	if _, err := os.Stat(target); errors.Is(err, os.ErrNotExist) {
		if err := os.WriteFile(target, []byte(e.NewContents(cfg.Format)), 0o644); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	return editor.Open(ctx, a.Runner, cfg.Editor, a.getenv, target)
}

// nextVariant returns the first same-day entry path that does not yet exist,
// starting at the canonical name then 28-sun2.md, 28-sun3.md, ...
func nextVariant(dir, canonicalBase string) string {
	for n := 1; ; n++ {
		p := filepath.Join(dir, entry.VariantName(canonicalBase, n))
		if _, err := os.Stat(p); errors.Is(err, os.ErrNotExist) {
			return p
		}
	}
}

// dayEntries lists the existing entries for the day whose canonical entry is
// canonicalBase in dir, ordered by variant number. A missing dir is no entries.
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
