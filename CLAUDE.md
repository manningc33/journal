# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

A Go CLI (`journal`) for terminal journaling - a rewrite of two original Bash
scripts (`today.sh` / `jcommit.sh`). Their on-disk layout and formatting (path,
header, commit message) were deliberate and must be preserved byte-for-byte;
they now live as defaults in `internal/config`, overridable via config.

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

Single binary built on cobra, with `today` / `commit` / `version` subcommands.
The entrypoint (`cmd/journal`) and `internal/cli` only parse args and orchestrate.
`internal/cli` has one file per command, each a `newXCmd(a App)` constructor registered in `NewRootCmd` (`cli.go`).
`today -N` is not a real flag, so `today` disables cobra's flag parsing and handles its args in `today.go`.
All logic lives in small, single-purpose packages:

- `internal/datefmt` - converts strftime patterns (e.g. `%Y/%m-%b`) to Go layouts.
  **One converter serves both formatting and parsing**, which is what makes the
  date↔path round trip exact. Pure, no deps.
- `internal/config` - loads TOML over `Defaults()` (which encodes the original
  scripts' behavior); a missing file is not an error. `FormatConfig.Render`
  applies the strftime format plus the lowercase/squeeze transforms.
- `internal/entry` - pure date↔path mapping. `DateFromPath` validates a path by
  **re-deriving the canonical path from the parsed date and comparing** - this
  is the layout check (Go's `time.Parse` does NOT validate weekday, so don't rely
  on that; see the round-trip instead).
- `internal/editor`, `internal/linter`, `internal/vcs` - the three side effects.
- `internal/run` - `Runner` interface wrapping `os/exec`. `run.Fake` (non-test
  file, so it's shared) records calls; this is how the side-effecting packages
  and `cli` are tested without spawning processes.

## Conventions to preserve

- New external-command interactions go through `run.Runner`, never `os/exec`
  directly outside `internal/run`. This keeps everything testable with `run.Fake`.
- Any change to default formatting must keep parity with the original scripts'
  output (e.g. entry `2026/06-jun/28-sun.md` with header
  `# june 28, 2026 (sunday 16:43)`). Tests in `config`/`entry`/`datefmt` assert
  this exact output - update them deliberately, not to make red go green.
- `commit` must derive its date from the path (validated), commit exactly one
  entry, and mutate the file only after validation succeeds.
- After adding or changing a command, flag or help text, run `make docs` and `go test ./internal/cli -update`.
  Tests fail if `docs/cli` or the help golden files in `internal/cli/testdata` are out of date.
- Module path is `github.com/manningc33/journal`.
