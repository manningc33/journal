package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newDirCmd(a App) *cobra.Command {
	return &cobra.Command{
		Use:   "dir",
		Short: "Print the journal directory",
		Long: `Prints the journal directory, the journal_dir setting as an absolute path.

A program cannot change your shell's directory, so to go there:

  cd "$(journal dir)"`,
		Example: `  cd "$(journal dir)"
  grep -ri "trip" "$(journal dir)"`,
		Args:              cobra.NoArgs,
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(*cobra.Command, []string) error {
			cfg, err := a.config()
			if err != nil {
				return err
			}
			fmt.Fprintln(a.Out, cfg.JournalDir)
			return nil
		},
	}
}
