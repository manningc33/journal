package cli

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/creativeprojects/go-selfupdate"

	"github.com/manningc33/journal/internal/update"
)

// fakeSource stands in for GitHub, with releases shaped like the ones
// .goreleaser.yaml publishes.
type fakeSource struct {
	releases []selfupdate.SourceRelease
	files    map[int64][]byte
	lists    atomic.Int32
	err      error
}

func (f *fakeSource) ListReleases(context.Context, selfupdate.Repository) ([]selfupdate.SourceRelease, error) {
	f.lists.Add(1)
	return f.releases, f.err
}

func (f *fakeSource) DownloadReleaseAsset(_ context.Context, _ *selfupdate.Release, id int64) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(f.files[id])), nil
}

type fakeRelease struct {
	tag        string
	prerelease bool
	assets     []selfupdate.SourceAsset
}

func (r fakeRelease) GetID() int64                        { return 1 }
func (r fakeRelease) GetTagName() string                  { return r.tag }
func (r fakeRelease) GetDraft() bool                      { return false }
func (r fakeRelease) GetPrerelease() bool                 { return r.prerelease }
func (r fakeRelease) GetPublishedAt() time.Time           { return testNow }
func (r fakeRelease) GetReleaseNotes() string             { return "" }
func (r fakeRelease) GetName() string                     { return r.tag }
func (r fakeRelease) GetURL() string                      { return "" }
func (r fakeRelease) GetAssets() []selfupdate.SourceAsset { return r.assets }

type fakeAsset struct {
	id   int64
	name string
}

func (a fakeAsset) GetID() int64                  { return a.id }
func (a fakeAsset) GetName() string               { return a.name }
func (a fakeAsset) GetSize() int                  { return 0 }
func (a fakeAsset) GetBrowserDownloadURL() string { return "" }

func exeName() string {
	if runtime.GOOS == "windows" {
		return "journal.exe"
	}
	return "journal"
}

// archive packs body as the journal binary, in the format releases use here.
func archive(t *testing.T, body string) (name string, data []byte) {
	t.Helper()
	var buf bytes.Buffer
	name = fmt.Sprintf("journal_%s_%s", runtime.GOOS, runtime.GOARCH)
	if runtime.GOOS == "windows" {
		zw := zip.NewWriter(&buf)
		w, err := zw.Create(exeName())
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		return name + ".zip", buf.Bytes()
	}
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: exeName(), Mode: 0o755, Size: int64(len(body))}); err != nil {
		t.Fatal(err)
	}
	_, _ = tw.Write([]byte(body))
	if err := errors.Join(tw.Close(), gz.Close()); err != nil {
		t.Fatal(err)
	}
	return name + ".tar.gz", buf.Bytes()
}

// source publishes one release whose binary holds "new". sums is "ok", "bad"
// for a wrong checksums file, or "" for none.
func source(t *testing.T, tag, sums string) *fakeSource {
	t.Helper()
	name, data := archive(t, "new")
	rel := fakeRelease{tag: tag, prerelease: strings.Contains(tag, "-"), assets: []selfupdate.SourceAsset{fakeAsset{1, name}}}
	files := map[int64][]byte{1: data}
	sum := fmt.Sprintf("%x", sha256.Sum256(data))
	if sums == "bad" {
		sum = strings.Repeat("0", 64)
	}
	if sums != "" {
		rel.assets = append(rel.assets, fakeAsset{2, "checksums.txt"})
		files[2] = []byte(sum + "  " + name + "\n")
	}
	return &fakeSource{releases: []selfupdate.SourceRelease{rel}, files: files}
}

// asBuild makes the binary look like a release (ldflags set) or, with ldflags
// empty, like whatever module version Go would have stamped.
func asBuild(t *testing.T, ldflags, module string) {
	t.Helper()
	oldVersion, oldRead := Version, readBuildInfo
	t.Cleanup(func() { Version, readBuildInfo = oldVersion, oldRead })
	Version = ldflags
	readBuildInfo = func() (*debug.BuildInfo, bool) {
		return &debug.BuildInfo{Main: debug.Module{Version: module}}, true
	}
}

// updateApp is an App whose binary is a temp file holding "old".
func updateApp(t *testing.T, src *fakeSource) (app App, exe string, out *bytes.Buffer) {
	t.Helper()
	app, _, _ = newApp(t)
	out = &bytes.Buffer{}
	exe = filepath.Join(t.TempDir(), exeName())
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	app.Out, app.Update, app.Executable = out, update.Client{Source: src}, exe
	return app, exe, out
}

func installed(t *testing.T, exe string) string {
	t.Helper()
	b, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestUpdate(t *testing.T) {
	cases := []struct {
		name        string
		ldflags     string
		module      string
		args        []string
		src         func(t *testing.T) *fakeSource
		wantOut     string
		wantErr     string
		wantInstall string
	}{
		{
			name: "installs a newer release", ldflags: "v0.1.0", args: []string{"update"},
			src: func(t *testing.T) *fakeSource { return source(t, "v0.2.0", "ok") }, wantOut: "from v0.1.0 to v0.2.0", wantInstall: "new",
		},
		{
			name: "already up to date", ldflags: "v0.2.0", args: []string{"update"},
			src: func(t *testing.T) *fakeSource { return source(t, "v0.2.0", "ok") }, wantOut: "journal v0.2.0 is up to date", wantInstall: "old",
		},
		{
			name: "never downgrades", ldflags: "v0.3.0", args: []string{"update"},
			src: func(t *testing.T) *fakeSource { return source(t, "v0.2.0", "ok") }, wantOut: "is up to date", wantInstall: "old",
		},
		{
			name: "prereleases are not offered", ldflags: "v0.1.0", args: []string{"update"},
			src: func(t *testing.T) *fakeSource { return source(t, "v0.2.0-rc1", "ok") }, wantErr: "no release found", wantInstall: "old",
		},
		{
			name: "check only reports", ldflags: "v0.1.0", args: []string{"update", "--check"},
			src: func(t *testing.T) *fakeSource { return source(t, "v0.2.0", "ok") }, wantOut: "journal v0.2.0 is available (you have v0.1.0)", wantInstall: "old",
		},
		{
			name: "wrong checksum is rejected", ldflags: "v0.1.0", args: []string{"update"},
			src: func(t *testing.T) *fakeSource { return source(t, "v0.2.0", "bad") }, wantErr: "installing v0.2.0", wantInstall: "old",
		},
		{
			name: "missing checksums are rejected", ldflags: "v0.1.0", args: []string{"update"},
			src: func(t *testing.T) *fakeSource { return source(t, "v0.2.0", "") }, wantErr: "checksums.txt", wantInstall: "old",
		},
		{
			name: "go install build gets the command", module: "v0.1.0", args: []string{"update"},
			src: func(t *testing.T) *fakeSource { return source(t, "v0.2.0", "ok") }, wantOut: update.GoInstall, wantInstall: "old",
		},
		{
			name: "development build is refused", module: "v0.1.1-0.20261208184101-2ac0dd3149ee", args: []string{"update"},
			src: func(t *testing.T) *fakeSource { return source(t, "v0.2.0", "ok") }, wantErr: "development build", wantInstall: "old",
		},
		{
			name: "release host failure", ldflags: "v0.1.0", args: []string{"update"},
			src: func(*testing.T) *fakeSource { return &fakeSource{err: errors.New("offline")} }, wantErr: "offline", wantInstall: "old",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			asBuild(t, tc.ldflags, tc.module)
			app, exe, out := updateApp(t, tc.src(t))
			err := app.Run(context.Background(), tc.args)
			if tc.wantErr == "" && err != nil {
				t.Fatal(err)
			}
			if tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("error = %v, want one containing %q", err, tc.wantErr)
			}
			if !strings.Contains(out.String(), tc.wantOut) {
				t.Errorf("output = %q, want it to contain %q", out, tc.wantOut)
			}
			if got := installed(t, exe); got != tc.wantInstall {
				t.Errorf("binary holds %q, want %q", got, tc.wantInstall)
			}
		})
	}
}

func TestBuildKindOf(t *testing.T) {
	info := func(v string) func() (*debug.BuildInfo, bool) {
		return func() (*debug.BuildInfo, bool) { return &debug.BuildInfo{Main: debug.Module{Version: v}}, true }
	}
	cases := []struct {
		ldflags, module string
		want            buildKind
	}{
		{"v0.1.0", "v9.9.9", releaseBuild},
		{"v0.0.0-SNAPSHOT-de74e6e", "", releaseBuild},
		{"", "v0.1.0", goInstallBuild},
		{"", "v1.0.0-rc1", goInstallBuild},
		{"", "v0.1.1-0.20261208184101-2ac0dd3149ee", devBuild},
		{"", "v0.0.0-20261208184101-2ac0dd3149ee", devBuild},
		{"", "v0.1.0+dirty", devBuild},
		{"", "(devel)", devBuild},
		{"", "", devBuild},
	}
	for _, tc := range cases {
		if got := buildKindOf(tc.ldflags, info(tc.module)); got != tc.want {
			t.Errorf("buildKindOf(%q, %q) = %d, want %d", tc.ldflags, tc.module, got, tc.want)
		}
	}
}

// noticeApp is an App in a terminal, on release v0.1.0, with v0.2.0 published.
func noticeApp(t *testing.T) (app App, src *fakeSource, stderr *bytes.Buffer) {
	t.Helper()
	asBuild(t, "v0.1.0", "")
	src = source(t, "v0.2.0", "ok")
	app, _, _ = updateApp(t, src)
	stderr = &bytes.Buffer{}
	app.Err, app.Interactive, app.CacheDir, app.noticeWait = stderr, true, t.TempDir(), time.Minute
	return app, src, stderr
}

func TestUpdateNoticeOncePerDay(t *testing.T) {
	app, src, stderr := noticeApp(t)
	now := testNow
	app.Now = func() time.Time { return now }
	run := func() string {
		t.Helper()
		stderr.Reset()
		if err := app.Run(context.Background(), []string{"today"}); err != nil {
			t.Fatal(err)
		}
		return stderr.String()
	}

	if got := run(); !strings.Contains(got, "journal v0.2.0 is available (you have v0.1.0). Update with: journal update") {
		t.Errorf("first run printed %q", got)
	}
	now = now.Add(23 * time.Hour)
	if got := run(); got != "" {
		t.Errorf("second run the same day printed %q", got)
	}
	if n := src.lists.Load(); n != 1 {
		t.Errorf("checked %d times in one day, want 1", n)
	}
	now = now.Add(2 * time.Hour)
	if got := run(); !strings.Contains(got, "v0.2.0 is available") {
		t.Errorf("run a day later printed %q", got)
	}
	if n := src.lists.Load(); n != 2 {
		t.Errorf("checked %d times over two days, want 2", n)
	}
}

func TestUpdateNoticeNamesGoInstall(t *testing.T) {
	app, _, stderr := noticeApp(t)
	asBuild(t, "", "v0.1.0")
	if err := app.Run(context.Background(), []string{"today"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stderr.String(), update.GoInstall) {
		t.Errorf("printed %q", stderr)
	}
}

func TestUpdateNoticeSkipped(t *testing.T) {
	cases := []struct {
		name  string
		args  []string
		setup func(t *testing.T, app *App)
	}{
		{"not a terminal", []string{"today"}, func(_ *testing.T, app *App) { app.Interactive = false }},
		{"in CI", []string{"today"}, func(_ *testing.T, app *App) {
			app.Getenv = func(k string) string { return map[string]string{"CI": "true"}[k] }
		}},
		{"turned off in the config", []string{"today"}, func(t *testing.T, app *App) {
			f, err := os.OpenFile(app.ConfigPath, os.O_APPEND|os.O_WRONLY, 0o644)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close() //nolint:errcheck // test file
			if _, err := f.WriteString("[update]\nnotify = false\n"); err != nil {
				t.Fatal(err)
			}
		}},
		{"development build", []string{"today"}, func(t *testing.T, _ *App) { asBuild(t, "", "(devel)") }},
		{"version", []string{"version"}, nil},
		{"version flag", []string{"--version"}, nil},
		{"update", []string{"update", "--check"}, nil},
		{"help flag", []string{"today", "--help"}, nil},
		{"help command", []string{"help", "today"}, nil},
		{"completion", []string{"completion", "bash"}, nil},
		{"bare journal", nil, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app, src, stderr := noticeApp(t)
			if tc.setup != nil {
				tc.setup(t, &app)
			}
			checks := src.lists.Load()
			if err := app.Run(context.Background(), tc.args); err != nil {
				t.Fatal(err)
			}
			if stderr.Len() != 0 {
				t.Errorf("printed %q", stderr)
			}
			// `update --check` asks the release host itself, once.
			if got := src.lists.Load() - checks; got != 0 && tc.name != "update" {
				t.Errorf("checked for a release %d times", got)
			}
		})
	}
}

// A check that fails, or that is still running when the command ends, must
// not fail the command or print anything.
func TestUpdateNoticeNeverGetsInTheWay(t *testing.T) {
	app, src, stderr := noticeApp(t)
	src.err = errors.New("offline")
	if err := app.Run(context.Background(), []string{"today"}); err != nil {
		t.Fatal(err)
	}
	if stderr.Len() != 0 {
		t.Errorf("printed %q", stderr)
	}
	if s := update.LoadState(app.CacheDir); s.Checked.IsZero() {
		t.Error("a failed check was not recorded, so every command would retry it")
	}

	app, _, stderr = noticeApp(t)
	app.CacheDir = filepath.Join(app.CacheDir, "file")
	if err := os.WriteFile(app.CacheDir, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := app.Run(context.Background(), []string{"today"}); err != nil {
		t.Fatalf("an unwritable cache dir failed the command: %v", err)
	}
	if !strings.Contains(stderr.String(), "v0.2.0 is available") {
		t.Errorf("printed %q", stderr)
	}
}
