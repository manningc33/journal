# journal

A small terminal journaling tool. It opens dated markdown entries in your editor
and records them as git commits.

## Install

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

## License

[MIT](LICENSE)
