package cli

import (
	"fmt"
	"runtime/debug"

	"github.com/spf13/cobra"
)

func CurrentVersion() string {
	return resolveVersion(Version, debug.ReadBuildInfo)
}

// Go stamps the tag for `go install pkg@version` and a pseudo-version for a
// build from a checkout.
func resolveVersion(ldflags string, read func() (*debug.BuildInfo, bool)) string {
	if ldflags != "" {
		return ldflags
	}
	if info, ok := read(); ok && info != nil && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

func newVersionCmd(a App) *cobra.Command {
	return &cobra.Command{
		Use:               "version",
		Short:             "Print the version",
		Args:              cobra.NoArgs,
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(*cobra.Command, []string) error {
			fmt.Fprintln(a.Out, CurrentVersion())
			return nil
		},
	}
}
