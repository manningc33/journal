package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/manningc33/journal/internal/editor"
	"github.com/manningc33/journal/internal/entry"
)

var offsetRe = regexp.MustCompile(`^-(\d+)$`)

func newTodayCmd(a App) *cobra.Command {
	var forceNew bool
	cmd := &cobra.Command{
		Use:   "today [-N] [-n]",
		Short: "Open today's entry (or the one from N days ago)",
		Long: `Opens today's entry, creating it if needed.

  -N   open the entry from N days ago (e.g. -1 = yesterday)`,
		Example: `  journal today        open today's entry
  journal today -1     open yesterday's entry
  journal today -n     add another entry for today`,
		// -N is not a flag pflag can express, so the args are parsed by hand
		// in RunE: offsets are pulled out first, the rest goes through pflag.
		DisableFlagParsing:    true,
		DisableFlagsInUseLine: true,
		ValidArgsFunction: func(_ *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			if strings.HasPrefix(toComplete, "-") {
				return []string{"-n\tcreate an additional entry for the day", "--new\tcreate an additional entry for the day"}, cobra.ShellCompDirectiveNoFileComp
			}
			return nil, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, raw []string) error {
			days, rest, err := splitOffset(raw)
			if err != nil {
				return err
			}
			if err := parseFlags(cmd, rest); err != nil {
				return fmt.Errorf("%w (run `journal today -h`)", err)
			}
			if help, _ := cmd.Flags().GetBool("help"); help {
				return cmd.Help()
			}
			if extra := cmd.Flags().Args(); len(extra) > 0 {
				return fmt.Errorf("unexpected argument %q (run `journal today -h`)", extra[0])
			}
			return a.today(cmd.Context(), days, forceNew)
		},
	}
	cmd.Flags().BoolVarP(&forceNew, "new", "n", false, "create an additional new entry for the day (28-sun2.md, 28-sun3.md, ...)")
	return cmd
}

// splitOffset pulls `-N` day offsets out of args. The last offset wins.
func splitOffset(args []string) (days int, rest []string, err error) {
	for _, arg := range args {
		m := offsetRe.FindStringSubmatch(arg)
		if m == nil {
			rest = append(rest, arg)
			continue
		}
		if days, err = strconv.Atoi(m[1]); err != nil {
			return 0, nil, fmt.Errorf("day offset %s is out of range", arg)
		}
	}
	return days, rest, nil
}

// parseFlags runs cobra's normal flag parsing for a command that sets
// DisableFlagParsing, so inherited flags and --help behave as usual.
func parseFlags(cmd *cobra.Command, args []string) error {
	cmd.DisableFlagParsing = false
	defer func() { cmd.DisableFlagParsing = true }()
	return cmd.ParseFlags(args)
}

// today opens (creating if needed) the entry for today, or the one from days
// ago. forceNew creates an additional same-day entry instead.
func (a App) today(ctx context.Context, days int, forceNew bool) error {
	cfg, err := a.config()
	if err != nil {
		return err
	}

	date := time.Now().AddDate(0, 0, -days)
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
	return editor.Open(ctx, a.Runner, cfg.Editor, target)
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
