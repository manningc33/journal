package cli

import (
	"context"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/creativeprojects/go-selfupdate"
	"github.com/spf13/cobra"

	"github.com/manningc33/journal/internal/update"
)

func newUpdateCmd(a App) *cobra.Command {
	var check bool
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Update journal to the latest release",
		Long: `Downloads the latest release for this system, verifies it against the
release's checksums and replaces the journal binary.

A copy installed with ` + "`go install`" + ` is not replaced: update prints the
command that updates it. A development build is left alone.`,
		Args:              cobra.NoArgs,
		ValidArgsFunction: cobra.NoFileCompletions,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return a.update(cmd.Context(), check)
		},
	}
	cmd.Flags().BoolVar(&check, "check", false, "only report whether a newer release exists")
	return cmd
}

func (a App) update(ctx context.Context, check bool) error {
	current := CurrentVersion()
	kind := buildKindOf(Version, readBuildInfo)
	if kind == devBuild {
		return fmt.Errorf("this is a development build (%s), which update does not replace; install a release, or rebuild from source", current)
	}

	rel, err := a.Update.Latest(ctx)
	if err != nil {
		return fmt.Errorf("checking for a newer release: %w", err)
	}
	latest := "v" + rel.Version()
	switch {
	case !update.Newer(latest, current):
		fmt.Fprintf(a.Out, "journal %s is up to date\n", current)
	case kind == goInstallBuild:
		fmt.Fprintf(a.Out, "journal %s is available (you have %s).\nThis copy was installed with go install, so update it with:\n  %s\n", latest, current, update.GoInstall)
	case check:
		fmt.Fprintf(a.Out, "journal %s is available (you have %s); run `journal update` to install it\n", latest, current)
	default:
		exe := a.Executable
		if exe == "" {
			if exe, err = selfupdate.ExecutablePath(); err != nil {
				return err
			}
		}
		if err := a.Update.Install(ctx, rel, exe); err != nil {
			return fmt.Errorf("installing %s: %w", latest, err)
		}
		a.done("updated %s from %s to %s", exe, current, latest)
	}
	return nil
}

const noticeEvery = 24 * time.Hour

// updateNotice starts the daily check for a newer release in the background
// and returns the function that prints the notice once the command is done.
// It never fails or delays the command: a check that has not finished by then
// is dropped and tried again on the next run.
func (a App) updateNotice(ctx context.Context, root *cobra.Command, args []string) func() {
	none := func() {}
	kind := buildKindOf(Version, readBuildInfo)
	if !a.Interactive || a.getenv("CI") != "" || kind == devBuild {
		return none
	}
	// Help and completion are added to the tree only on Execute, so they
	// resolve to the root here like a bare `journal` does.
	cmd, _, err := root.Find(args)
	if err != nil || cmd == root || cmd.Name() == "update" || cmd.Name() == "version" ||
		slices.Contains(args, "-h") || slices.Contains(args, "--help") {
		return none
	}
	cfg, err := a.config()
	if err != nil || !cfg.Update.Notify {
		return none
	}
	dir := a.CacheDir
	if dir == "" {
		if dir, err = os.UserCacheDir(); err != nil {
			return none
		}
	}

	state, now := update.LoadState(dir), a.now()
	var checked chan string
	if now.Sub(state.Checked) >= noticeEvery {
		checked = make(chan string, 1)
		go func() {
			ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			defer cancel()
			latest := ""
			if rel, err := a.Update.Latest(ctx); err == nil {
				latest = "v" + rel.Version()
			}
			checked <- latest
		}()
	}

	return func() {
		before := state
		if checked != nil {
			select {
			case latest := <-checked:
				// A failed check counts too, so being offline does not mean one per command.
				state.Checked = now
				if latest != "" {
					state.Latest = latest
				}
			case <-time.After(a.noticeWait):
			}
		}
		if current := CurrentVersion(); update.Newer(state.Latest, current) && now.Sub(state.Notified) >= noticeEvery {
			how := "journal update"
			if kind == goInstallBuild {
				how = update.GoInstall
			}
			fmt.Fprintf(a.Err, "\njournal %s is available (you have %s). Update with: %s\n", state.Latest, current, how)
			state.Notified = now
		}
		if state != before {
			_ = state.Save(dir)
		}
	}
}
