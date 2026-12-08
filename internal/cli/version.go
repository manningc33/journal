package cli

import (
	"fmt"
	"regexp"
	"runtime/debug"

	"github.com/spf13/cobra"
)

// Swapped by tests.
var readBuildInfo = debug.ReadBuildInfo

func CurrentVersion() string {
	return resolveVersion(Version, readBuildInfo)
}

type buildKind int

const (
	devBuild       buildKind = iota // built from a checkout
	goInstallBuild                  // go install pkg@version
	releaseBuild                    // a release archive
)

// The tail of a pseudo-version, or the mark of uncommitted changes.
var checkoutVersion = regexp.MustCompile(`\d{14}-[0-9a-f]{12}|\+dirty`)

// Only release builds set the version through ldflags.
func buildKindOf(ldflags string, read func() (*debug.BuildInfo, bool)) buildKind {
	if ldflags != "" {
		return releaseBuild
	}
	if v := resolveVersion("", read); v == "dev" || checkoutVersion.MatchString(v) {
		return devBuild
	}
	return goInstallBuild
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
