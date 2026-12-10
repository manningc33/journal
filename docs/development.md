# Development

`journal` is a Go rewrite of two Bash scripts, `today.sh` and `jcommit.sh`.
The default entry path and commit message are the scripts', byte for byte.
The deliberate departures: headers keep their capitalization unless `header_case = "lower"`, formatting the entry on `commit` is optional and off by default, `today` takes no day offset, and `open` creates a past day's entry only when asked (`-n` or `create_past`).

## Building and checking

```bash
make tools       # install the pinned golangci-lint (once)
make check       # everything CI runs: format check, lint, vet, tidy check, race tests, build, govulncheck
make fmt         # gofumpt + goimports via golangci-lint
make test        # go test ./...
make cover       # coverage report (coverage.out)
make build       # -> bin/journal
make install     # install the binary to GOBIN
make docs        # regenerate docs/cli (committed) and man pages (bin/man)
make help        # list all targets
go test ./internal/entry -run TestDateFromPath   # a single package / test
```

A change is done when `make check` is green.
CI (`.github/workflows/ci.yml`) runs the same make targets, with the tests on Linux, macOS and Windows, so green locally means green in CI.

The golangci-lint version is pinned in `.golangci-lint-version`, read by both the Makefile and CI.
`make lint` fails if the tool is missing or is a different version.

After adding or changing a command, flag or help text, run `make docs` and `go test ./internal/cli -update`.
Tests fail if `docs/cli` or the help golden files in `internal/cli/testdata` are out of date.

The rules a change must not break are in [`CLAUDE.md`](../CLAUDE.md), under "Rules".
Releases are covered in [releasing.md](releasing.md).

## Architecture

A single binary built on cobra.
The entrypoint (`cmd/journal`) and `internal/cli` only parse arguments and orchestrate; the logic lives in small, single-purpose packages.

```
cmd/journal        entrypoint, wires the real clock, environment and runner into cli.App
internal/cli       one file per command
internal/config    TOML config over built-in defaults, and all validation
internal/entry     date <-> path mapping, owner of the [entry] settings
internal/datefmt   strftime formatting and parsing
internal/editor    side effect: open the editor
internal/formatter side effect: run the optional formatter
internal/vcs       side effect: git
internal/update    self-update and the update notice
internal/run       the Runner interface every external command goes through
internal/tools     gendocs, which writes docs/cli and the man pages
```

### `internal/cli`

Each command is a `newXCmd(a App)` constructor in its own file, registered in `NewRootCmd` (`cli.go`).

- `-N` is not a real flag, so `open` disables cobra's flag parsing and handles its arguments itself.
- `today` is a shortcut over `App.openEntry` in `open.go`; `today` and `open today` must stay byte-identical.
- `openEntry` decides whether a missing entry may be created: always for today, for a past day only with `-n` or `[open] create_past`, never for a future date.
- `commit [file] [message]`: `splitCommitArgs` decides whether the first argument is the file, `todaysEntry` picks the default entry, and `editMessage` reads the message from the editor.
- `buildKindOf` decides what kind of build is running.
  Only release builds set `cli.Version` through ldflags, and only those are replaced by `journal update`.

### `internal/datefmt`

A thin wrapper over `github.com/itchyny/timefmt-go`.
Do not hand-roll date code here.

One pattern (for example `%Y/%m-%b`) serves both formatting and parsing, which is what makes the date to path round trip possible.
`Format(pattern, t)` never fails, because unknown specifiers render verbatim, so patterns are checked once with `Validate`, at config load.
It always collapses runs of spaces, which is what hides the padding `%e` adds to single-digit days.
`Parse` is deliberately tolerant of case and space runs and does not reject impossible dates or a wrong weekday; exactness comes from the round trip in `entry`.

### `internal/entry`

Pure date to path mapping, and the owner of the `[entry]` settings (`entry.Format`, aliased as `config.EntryConfig`).

- `path_case` applies to the directory and file name, `header_case` to the two headers.
- `DateFromPath` validates a path by re-deriving the canonical path from the parsed date and comparing.
  This is the layout check: `datefmt.Parse` is lenient, so do not rely on it alone.
- `Format.Validate` runs that same check over sample dates, so a format that loads is one every date round-trips through.

### `internal/config`

Loads TOML over `Defaults()`.
A missing file is not an error.

- `config.example.toml` lives here and is embedded (`config.Example`).
  It is the reference the docs link to and the starter config `config edit` writes, and a test asserts it equals the defaults.
- `Config.TOML` renders the config for `config show`.
- The schema is a contract with existing config files: never rename or remove a key.
  When adding one, add it to the struct, to `Defaults()` and to the example, then run `go test ./internal/config -update` to re-pin `testdata/schema.golden`.
- All config validation happens in `config.Load`: unknown keys, the sanity checks in `Config.validate`, and `entry.Format.Validate`.
  Errors read `config <path>: <key>: <problem>`.
- `config` imports `entry`, never the other way round.

### `internal/editor`, `internal/formatter`, `internal/vcs`

The three side effects.

- `editor.Command` picks the editor and its arguments; the order is in [configuration.md](configuration.md).
  With `[editor] args` unset, only editors in its `plusLine` list get `+{line}`.
- Files that are not entries (the commit message, the config) open through `editor.OpenPlain`, which adds no cursor line.
- `vcs.Repo.CommitFile` uses `git commit --only -- <file>`, so nothing else staged is swept into the commit.

### `internal/update`

Release lookup and binary replacement on top of `github.com/creativeprojects/go-selfupdate`, plus the update notice's state file.
Checksum verification is not optional: `Client.updater` always sets the validator.

### `internal/run`

The `Runner` interface wraps `os/exec`.
`run.Fake` lives in a non-test file so every package can share it; it records calls, which is how the side-effecting packages and `cli` are tested without spawning processes.
`run.SignalContext` cancels on Ctrl-C, except while `OS.Interactive` (the editor) is running.

## Testing

### Unit tests

Unit tests sit next to the code and never spawn real tools or reach the network.

- **Side effects** go through `run.Fake`.
  `Fake.Handler` scripts the result of each call (for example git add succeeds, git commit fails), and `Fake.Find` picks out recorded calls.
- **The environment** is `App.Getenv` (nil means empty), passed down from `main`.
  Read variables through it, not `os.Getenv`; `config.Load` and `config.DefaultPath` take it as a parameter.
- **The clock** is `App.Now`.
  Tests fix it (`testNow` in `internal/cli/cli_test.go` is the example used throughout, 2026-06-28 16:43), so no test may call `time.Now` to work out an expected path.
- **Releases** come from a fake `selfupdate.Source` injected through `App.Update`.

### End-to-end scripts

Scripts in `cmd/journal/testdata/script/*.txtar` run the real CLI against real git through testscript.
To cover a new behavior, add a `.txtar` file there: commands at the top, input and expected files below.
Run one with `go test ./cmd/journal -run 'TestScripts/<file name without .txtar>'`.

In a script:

- `journal` is the real CLI with its clock read from `JOURNAL_TEST_NOW` (RFC 3339, defaults to that same example).
- `vi` (the default editor, faked), `fake-editor` and `fake-formatter` record their arguments to `$WORK/editor.log` and `$WORK/formatter.log`.
- Set `FAKE_EDITOR_SAVES` to a file and the fake editors save its contents over the file they are opened on, which is how a script "types" a commit message or a config.

### Cross-platform

The tests also run on Windows, so:

- Build paths with `filepath.Join`.
- Write paths into TOML test configs as literal strings (single quotes).
- In scripts, write expected paths with `${/}` and compare with `cmpenv`.
