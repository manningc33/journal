package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newTodayCmd(a App) *cobra.Command {
	var forceNew bool
	cmd := &cobra.Command{
		Use:   "today [-n]",
		Short: "Open today's entry",
		Long: `Opens today's entry, creating it if needed.

For any other day, use ` + "`journal open`" + `.`,
		Example: `  journal today        open today's entry
  journal today -n     add another entry for today`,
		Args:                  cobra.NoArgs,
		DisableFlagsInUseLine: true,
		ValidArgsFunction:     cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.openEntry(cmd.Context(), a.now(), forceNew)
		},
	}
	cmd.Flags().BoolVarP(&forceNew, "new", "n", false, newFlagUsage)
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return fmt.Errorf("%w (for another day use `journal open`, e.g. `journal open -1`)", err)
	})
	return cmd
}
