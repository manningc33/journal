# journal

A small terminal journaling tool. It opens dated markdown entries in your editor
and records them as git commits.

## Install

Download the archive for your system from the [latest release](https://github.com/manningc33/journal/releases/latest), unpack it and put `journal` on your `PATH`:

```bash
# Linux and macOS: pick linux or darwin, and amd64 or arm64
curl -sSL https://github.com/manningc33/journal/releases/latest/download/journal_linux_amd64.tar.gz | tar xz journal
install -m 755 journal ~/.local/bin/
```

Windows archives are `journal_windows_amd64.zip` and `journal_windows_arm64.zip`.
Each archive also holds man pages (`man/`) and shell completions (`completions/`).
`checksums.txt` on the release page lists the SHA-256 of every archive, and each release carries a build attestation you can check with `gh attestation verify <archive> --repo manningc33/journal`.

With Go installed:

```bash
go install github.com/manningc33/journal/cmd/journal@latest
# or, from a checkout:
make install
```

## Usage

```bash
journal init [dir]            # one-time setup: journal dir, git repo, starter config
journal today                 # open today's entry (creating it if needed)
journal today -1              # open yesterday's entry (-N = N days ago)
journal today -n              # add another entry for today (28-sun2.md, ...)
journal open <date>           # any day: yesterday, tomorrow, 2026-06-28, -3
journal commit <msg>          # append <msg> to today's entry, lint, and git-commit it
journal commit <file> <msg>   # the same for the entry you name
journal commit                # write the message in your editor
journal doctor                # check the config, journal dir, git, editor and linter
journal config path|show|edit # locate, print or edit the configuration
journal update                # install the latest release (--check only reports)
journal version
journal help [command]
```

### Getting started

```bash
journal init ~/journal   # creates the directory, runs git init, writes a commented config
journal doctor           # confirms the editor, git and linter are found
journal today            # write
journal commit first entry
```

`init` skips whatever is already in place, so it is safe to run again.
It never overwrites a config or re-initializes a repository.

The full command reference is in [`docs/cli`](docs/cli/journal.md).

### Shell completion

```bash
journal completion bash > ~/.local/share/bash-completion/completions/journal
journal completion zsh  > "${fpath[1]}/_journal"
journal completion fish > ~/.config/fish/completions/journal.fish
```

Run `journal completion <shell> --help` for details, including PowerShell.

Entries are stored as `<journal_dir>/<YYYY>/<MM-mon>/<DD-day>.md`, e.g.
`2026/06-jun/28-sun.md`. New entries start with a header line and open with the
cursor on line 3. `commit` derives the commit date from the file's path,
validates the path matches the layout, and commits one entry at a time as
`YYYY-MM-DD <msg>`.

`commit` with no file records today's entry.
If today has several entries, it takes the one with uncommitted changes, and stops with a list if that does not single one out.
The first argument counts as the file only if it names an existing file; a missing one that looks like a path (it has a path separator or ends in `.md`) is an error, and anything else is message text.
With no message, `commit` opens your editor to write one: lines starting with `#` are dropped, the rest is joined into one line, and an empty message cancels.

`commit` records only that one file.
Other entries for the same day (`today -n` variants) and anything else staged or modified in the journal repository are left as they are.
If the linter or git fails, the entry is put back as it was, so you can run the same command again.

With `variant_tag` set in the `[commit]` section, commits on a day with more than one entry are numbered:

| `variant_tag` | Commit message for `28-sun2.md` |
|---|---|
| `"off"` (default) | `2026-06-28 notes from call` |
| `"index"` | `2026-06-28 [2] notes from call` |
| `"fraction"` | `2026-06-28 [2/2] notes from call` |

The total in `fraction` counts the entries that exist for that day when you commit.
If you commit the first entry before creating the second, the first commit has no tag.

## Configuration

Optional, at `~/.config/journal/config.toml` (or `$XDG_CONFIG_HOME/journal/`).
Without it, the built-in defaults reproduce the original scripts exactly - only
`journal_dir` (default `~/journal`) typically needs setting. See
[`config.example.toml`](internal/config/config.example.toml) for every option, including the
strftime-style date formats and the editor/linter commands.
`journal init` and `journal config edit` write that file as your starter config.
`journal config show` prints the configuration in effect, and `journal config path` says which file is read.
In a date format, only `%` specifiers are replaced.
Any other text, digits and words like "Monday" included, is kept as written.

The config is checked when it loads.
A misspelt key, or a path format that could not be mapped back to a date, is an error that names the file and the setting.

Set `JOURNAL_CONFIG` to point at a config file in a non-standard location.

### Updating

`journal update` downloads the latest release for your system, checks it against the release's `checksums.txt` and replaces the binary.
`journal update --check` only says whether a newer release exists.
A copy installed with `go install` is not replaced: `update` prints the `go install` command to run instead.

When a newer release is out, `journal` says so in one line after a command, at most once a day.
The check runs in the background, so it never delays a command, and it only happens in a terminal and outside CI.
Turn it off with:

```toml
[update]
notify = false
```

### Editor

The editor is the first of these that is set:

1. `[editor] cmd` in the config
2. `$VISUAL`
3. `$EDITOR`
4. `nvim`

`$VISUAL` and `$EDITOR` may include arguments, such as `code --wait`.
Editors that understand `+N` (vim, nvim, nano, emacs, helix, micro, kakoune and a few more) open with the cursor on line 3.
Any other editor is given just the file; set `[editor] args` to tell it how to open at a line.

## Development

```bash
make tools       # install the pinned golangci-lint (once)
make check       # everything CI runs: format, lint, vet, tidy, race tests, build, vuln scan
make fmt         # format the code
make docs        # regenerate docs/cli and man pages after changing a command
make help        # list all targets
```

### Releasing

A release is built by the `Release` workflow, which publishes the archives, checksums, SBOMs and a build attestation.
There are two ways to start it:

1. On GitHub, open Actions, pick `Release`, press "Run workflow" on `main` and choose `patch`, `minor` or `major`.
   The workflow works out the next version from the latest `vX.Y.Z` tag, tags that commit and publishes the release.
   With no tags yet, `minor` gives `v0.1.0`.
2. Push a tag yourself: `git tag v1.0.0-rc1 && git push origin v1.0.0-rc1`.
   This is the way to cut a prerelease.

The workflow refuses to run from a branch other than `main`, or when there are no commits since the last release.
If it fails after the tag was pushed, delete the tag (`git push --delete origin vX.Y.Z`), fix the problem and run it again.

`make snapshot` builds the same archives into `dist/` without publishing anything.

## License

[MIT](LICENSE)
