// Package update finds and installs newer releases of journal, on top of
// go-selfupdate.
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/Masterminds/semver/v3"
	"github.com/creativeprojects/go-selfupdate"
)

// GoInstall is how a build made with `go install` is updated.
const GoInstall = "go install github.com/manningc33/journal/cmd/journal@latest"

var repo = selfupdate.NewRepositorySlug("manningc33", "journal")

// Client talks to the release host. A nil Source means GitHub.
type Client struct {
	Source selfupdate.Source
}

// The validator makes a release without checksums.txt, or an archive that
// does not match it, an error.
func (c Client) updater() (*selfupdate.Updater, error) {
	return selfupdate.NewUpdater(selfupdate.Config{
		Source:    c.Source,
		Validator: &selfupdate.ChecksumValidator{UniqueFilename: "checksums.txt"},
	})
}

// Latest returns the newest stable release that has an archive for this
// platform.
func (c Client) Latest(ctx context.Context) (*selfupdate.Release, error) {
	up, err := c.updater()
	if err != nil {
		return nil, err
	}
	rel, found, err := up.DetectLatest(ctx, repo)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fmt.Errorf("no release found for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	return rel, nil
}

// Install replaces the binary at exe with the one in rel, after verifying the
// archive's checksum.
func (c Client) Install(ctx context.Context, rel *selfupdate.Release, exe string) error {
	up, err := c.updater()
	if err != nil {
		return err
	}
	return up.UpdateTo(ctx, rel, exe)
}

// Newer reports whether latest is a later version than current. Versions that
// do not parse are never newer.
func Newer(latest, current string) bool {
	l, err := semver.NewVersion(latest)
	if err != nil {
		return false
	}
	c, err := semver.NewVersion(current)
	if err != nil {
		return false
	}
	return l.GreaterThan(c)
}

// State is what the update notice remembers between runs.
type State struct {
	Checked  time.Time `json:"checked"`
	Notified time.Time `json:"notified"`
	Latest   string    `json:"latest"`
}

func statePath(cacheDir string) string {
	return filepath.Join(cacheDir, "journal", "update.json")
}

// LoadState returns the zero State when there is none yet or it is unreadable.
func LoadState(cacheDir string) State {
	var s State
	if b, err := os.ReadFile(statePath(cacheDir)); err == nil {
		_ = json.Unmarshal(b, &s)
	}
	return s
}

func (s State) Save(cacheDir string) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(statePath(cacheDir)), 0o755); err != nil {
		return err
	}
	return os.WriteFile(statePath(cacheDir), b, 0o644)
}
