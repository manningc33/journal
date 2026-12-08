package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func newVersionCmd(a App) *cobra.Command {
	return &cobra.Command{
		Use:               "version",
		Short:             "Print the version",
		Args:              cobra.NoArgs,
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(*cobra.Command, []string) error {
			fmt.Fprintln(a.Out, Version)
			return nil
		},
	}
}
