# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

A Go CLI (`journal`) for terminal journaling - a rewrite of two original Bash
scripts (`today.sh` / `jcommit.sh`). Their on-disk layout and formatting (path,
header, commit message) were deliberate and must be preserved byte-for-byte;
they now live as defaults in `internal/config`, overridable via config.
The one deliberate departure: formatting the entry on `commit` is off by default.

## Commands

```bash
make check       # everything CI runs: format check, lint, vet, tidy check, race tests, build, govulncheck
make fmt         # gofumpt + goimports via golangci-lint
make test        # go test ./...
make cover       # coverage report (coverage.out)
make build       # -> bin/journal
make tools       # install the pinned golangci-lint
make docs        # regenerate docs/cli (committed) and man pages (bin/man)
make help        # list all targets
go test ./internal/entry -run TestDateFromPath   # a single package / test
```

**A change is done when `make check` is green.**
CI (`.github/workflows/ci.yml`) runs the same make targets, so green locally means green in CI.

The golangci-lint version is pinned in `.golangci-lint-version`, read by both the Makefile and CI.
`make lint` fails if the tool is missing or is a different version.

## Architecture

Single binary built on cobra, with `today` / `open` / `commit` / `doctor` / `config` / `update` / `version` subcommands.
The entrypoint (`cmd/journal`) and `internal/cli` only parse args and orchestrate.
`internal/cli` has one file per command (`today.go`, `open.go`, `commit.go`, `doctor.go`, `config.go`, `update.go`, `version.go`), each a `newXCmd(a App)` constructor registered in `NewRootCmd` (`cli.go`).
`-N` is not a real flag, so `today` and `open` disable cobra's flag parsing and handle their args themselves.
`today` is a shortcut over `App.openEntry` in `open.go`; the two must stay byte-identical for the same day.
`commit [file] [message]`: `splitCommitArgs` decides whether the first argument is the file, `todaysEntry` picks the default entry, and `editMessage` reads the message from the editor.
All logic lives in small, single-purpose packages:

- `internal/datefmt` - strftime formatting and parsing, a thin wrapper over `github.com/itchyny/timefmt-go`. Do not hand-roll date code here.
  **One pattern (e.g. `%Y/%m-%b`) serves both formatting and parsing**, which is what makes the date↔path round trip possible.
  `Format(pattern, t)` never fails (unknown specifiers render verbatim), so patterns are checked once with `Validate`, at config load.
  `Parse` is deliberately tolerant of the config transforms (case, space runs, `%e` padding) and does not reject impossible dates or a wrong weekday; exactness comes from the round trip in `entry`.
- `internal/entry` - pure date↔path mapping, and the owner of the `[format]` settings (`entry.Format`, aliased as `config.FormatConfig`).
  `Format.Render` applies the strftime format plus the lowercase/squeeze transforms.
  `DateFromPath` validates a path by **re-deriving the canonical path from the parsed date and comparing** - this is the layout check (`datefmt.Parse` is lenient about case, spaces and impossible dates, so don't rely on it alone; see the round-trip instead).
  `Format.Validate` runs that same check over sample dates, so a format that loads is one every date round-trips through.
- `internal/config` - loads TOML over `Defaults()` (which encodes the original scripts' behavior); a missing file is not an error.
  `config.example.toml` lives here and is embedded (`config.Example`): it is the README's reference, the starter config `config edit` writes, and a test asserts it equals the defaults.
  `Config.TOML` renders the config for `config show`; when adding a setting, add it there, to the example and to the struct.
  **All config validation happens in `config.Load`**: unknown keys, the sanity checks in `Config.validate`, and `entry.Format.Validate`.
  Errors read `config <path>: <key>: <problem>`.
  `config` imports `entry`, never the other way round.
- `internal/editor`, `internal/formatter`, `internal/vcs` - the three side effects.
  `editor.Command` picks the editor: `[editor] cmd`, then `$VISUAL`, then `$EDITOR`, then `nvim`.
  With `[editor] args` unset, only editors in its `plusLine` list get `+{line}`.
  Files that are not entries (the commit message, the config) open through `editor.OpenPlain`, which adds no cursor line.
- `internal/update` - release lookup and binary replacement on top of `go-selfupdate`, plus the update notice's state file.
  Checksum verification is not optional: `Client.updater` always sets the validator.
  `cli` decides what kind of build is running (`buildKindOf`): only release builds set `cli.Version` through ldflags, and only those are replaced.
  Tests inject a fake `selfupdate.Source` through `App.Update`; nothing in the test suite talks to GitHub.
- `internal/run` - `Runner` interface wrapping `os/exec`. `run.Fake` (non-test
  file, so it's shared) records calls; this is how the side-effecting packages
  and `cli` are tested without spawning processes.
  `run.SignalContext` cancels on Ctrl-C, except while `OS.Interactive` (the editor) is running.

## Testing

- **Unit tests** sit next to the code and never spawn real tools: side effects go through `run.Fake`.
  `Fake.Handler` scripts the result of each call (for example git add succeeds, git commit fails), and `Fake.Find` picks out recorded calls.
- **The environment** is `App.Getenv` (nil means empty), passed down from `main`.
  Read variables through it, not `os.Getenv`; `config.Load` and `config.DefaultPath` take it as a parameter.
- **The clock** is `App.Now`.
  Tests fix it (`testNow` in `internal/cli/cli_test.go` is the parity example, 2026-06-28 16:43), so no test may call `time.Now` to work out an expected path.
- **End-to-end scripts** live in `cmd/journal/testdata/script/*.txtar` and run the real CLI against real git through testscript.
  To cover a new behavior, add a `.txtar` file there: commands at the top, input and expected files below.
  Run one with `go test ./cmd/journal -run 'TestScripts/<file name without .txtar>'`.
- In a script, `journal` is the real CLI with its clock read from `JOURNAL_TEST_NOW` (RFC 3339, defaults to the parity example).
  `nvim` (the default editor, faked), `fake-editor` and `fake-formatter` record their arguments to `$WORK/editor.log` and `$WORK/formatter.log`.
  Set `FAKE_EDITOR_SAVES` to a file and the fake editors save its contents over the file they are opened on, which is how a script "types" a commit message or a config.
  Write expected paths with `${/}` and compare with `cmpenv`, because CI also runs on Windows.
- CI runs the tests on Linux, macOS and Windows.
  Build paths with `filepath.Join`, and write paths into TOML test configs as literal strings (single quotes).

## Conventions to preserve

- New external-command interactions go through `run.Runner`, never `os/exec`
  directly outside `internal/run`. This keeps everything testable with `run.Fake`.
- Any change to default formatting must keep parity with the original scripts'
  output (e.g. entry `2026/06-jun/28-sun.md` with header
  `# june 28, 2026 (sunday 16:43)`). Tests in `config`/`entry`/`datefmt` assert
  this exact output - update them deliberately, not to make red go green.
- `commit` must derive its date from the path (validated), commit exactly one
  entry, and mutate the file only after validation succeeds.
  "Exactly one" means the named file only: never same-day variants, never whatever else is staged (`vcs.Repo.CommitFile` uses `git commit --only -- <file>`).
  Any failure after the append must restore the file's original bytes and leave the index as it was, so a rerun appends the message once.
  Add a case to `commit_scope.txtar` or `commit_retry.txtar` when touching this.
  The message, when it comes from the editor, is read before the append.
- `config edit` never overwrites an existing config.
- After adding or changing a command, flag or help text, run `make docs` and `go test ./internal/cli -update`.
  Tests fail if `docs/cli` or the help golden files in `internal/cli/testdata` are out of date.
- Module path is `github.com/manningc33/journal`.
