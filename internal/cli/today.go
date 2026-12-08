package cli

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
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
		// -N is not a flag pflag can express, so offsets are pulled out before pflag runs.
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
			return a.openEntry(cmd.Context(), a.now().AddDate(0, 0, -days), forceNew)
		},
	}
	cmd.Flags().BoolVarP(&forceNew, "new", "n", false, newFlagUsage)
	return cmd
}

// The last offset wins.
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

// parseFlags runs normal flag parsing (inherited flags, --help) for a command
// that sets DisableFlagParsing.
func parseFlags(cmd *cobra.Command, args []string) error {
	cmd.DisableFlagParsing = false
	defer func() { cmd.DisableFlagParsing = true }()
	return cmd.ParseFlags(args)
}
