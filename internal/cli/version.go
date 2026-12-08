package cli

import (
	"fmt"
	"runtime/debug"

	"github.com/spf13/cobra"
)

// CurrentVersion is the version this binary reports.
func CurrentVersion() string {
	return resolveVersion(Version, debug.ReadBuildInfo)
}

// resolveVersion prefers the ldflags value, then the module version that
// `go install pkg@version` records, then the VCS revision of a local build.
func resolveVersion(ldflags string, read func() (*debug.BuildInfo, bool)) string {
	if ldflags != "" {
		return ldflags
	}
	info, ok := read()
	if !ok || info == nil {
		return "dev"
	}
	if v := info.Main.Version; v != "" && v != "(devel)" {
		return v
	}
	var rev string
	var dirty bool
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	if rev == "" {
		return "dev"
	}
	if len(rev) > 12 {
		rev = rev[:12]
	}
	if dirty {
		rev += "-dirty"
	}
	return rev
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
