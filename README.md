# journal

A small terminal journaling tool: one markdown file per day, written in your own editor and saved as a git commit.

Your journal is a plain folder of files in a git repository.
There is no app, account or database, so it works with `grep`, backs up with `git push`, and stays readable without `journal` installed.

![journal today opens an entry in the editor, journal commit records it in git](docs/demo.gif)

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
```

## Setup

You need git and a terminal editor.

```bash
git init ~/journal             # the journal is a plain git repository
journal doctor                 # confirms git, the editor and the journal are in order
journal today                  # opens today's entry in your editor: write, save and quit
journal commit "first entry"   # adds the message to the entry, then commits it
```

Afterwards the entry, `~/journal/2026/06-jun/28-sun.md`, looks like this:

```markdown
# June 28, 2026 (Sunday 16:43)

Went for a long walk.

> first entry
```

and `git log` in `~/journal` shows the commit `2026-06-28 first entry`.

That is all the setup there is: `journal` works without a config file, keeping entries in `~/journal`.

To change something, such as where entries are kept, the editor or the date formats, run `journal config edit`.
It creates `~/.config/journal/config.toml` from a starter file that lists every setting with its default and a comment, opens it in your editor and checks it when you save.
See [Configuration](docs/configuration.md) for the details.

<details>
<summary>Every setting, with its default</summary>

```toml
# Where entries are kept. An absolute path, or one starting with ~.
journal_dir = "~/journal"

[editor]
# The editor that entries open in. Unset: $VISUAL, then $EDITOR, then vi.
# cmd = "nvim"
# Arguments for the editor. {line} becomes 3, the first line after the header,
# and {file} the entry's path. Unset: editors that accept +N open on line 3.
# args = ["+{line}"]

[entry]
# Where an entry goes under journal_dir. Both are date patterns (see below).
dir  = "%Y/%m-%b"   # -> 2026/06-jun
file = "%d-%a.md"   # -> 28-sun.md
# Letter case of dir and file: "lower", or "keep" for 06-Jun/28-Sun.md.
path_case = "lower"
# The first line of a new entry.
header = "# %B %e, %Y (%A %H:%M)"   # -> # June 28, 2026 (Sunday 16:43)
# The first line of an entry created afterwards for a past day.
header_past = "# %B %e, %Y (%A)"    # -> # June 28, 2026 (Sunday)
# Letter case of both headers: "keep", or "lower" for # june 28, 2026 (sunday).
header_case = "keep"

[open]
# What `journal open` does for a past day that has no entry.
# false: says so and creates nothing, unless you pass -n. true: creates it.
create_past = false

[commit]
# The date that starts the commit message.
date = "%Y-%m-%d"   # -> 2026-06-28 first entry
# Text added to the end of the entry. {message} is your commit message.
append = "\n\n> {message}\n"
# Numbers the commits of a day that has several entries (see `today -n`):
# "off", "index" (2026-06-28 [2] msg) or "fraction" (2026-06-28 [2/3] msg).
numbering = "off"

[commit.formatter]
# true: run a formatter on the entry before it is committed.
enabled = false
# The formatter: a program on your PATH, or a path to one.
cmd = "markdownlint-cli2"
# Its arguments. The entry's path is added after them.
args = ["--fix"]
# If the formatter fails: "abort" commits nothing, "warn" commits anyway.
on_failure = "abort"

[update]
# true: print one line, at most once a day, when a newer release is out.
notify = true
```

Date patterns are the ones `date +...` takes: `%Y` 2026, `%m` 06, `%d` 28, `%e` 28 without a leading zero, `%B` June, `%b` Jun, `%A` Sunday, `%a` Sun, `%H:%M` 16:43.
[`config.example.toml`](internal/config/config.example.toml) has the full list.

</details>

## Usage

```bash
journal today                 # open today's entry (creating it if needed)
journal today -n              # add another entry for today (28-sun2.md, ...)
journal open <date>           # a past day: yesterday, 2026-06-28, -3 (3 days ago)
journal open <date> -n        # create that day's entry if it has none
journal commit <msg>          # append <msg> to today's entry and git-commit it
journal commit <file> <msg>   # the same for the entry you name
journal commit                # write the message in your editor
journal dir                   # print the journal directory
journal doctor                # check the config, journal dir, git, editor and formatter
journal config show|edit      # print or edit the configuration
journal update                # install the latest release (--check only reports)
journal completion <shell>    # print a shell completion script
journal version
journal help [command]
```

Entries are stored as `<journal_dir>/<YYYY>/<MM-mon>/<DD-day>.md`, for example `2026/06-jun/28-sun.md`.
A new entry starts with a header line and opens with the cursor on line 3.
`commit` commits only that one file, with the date taken from the file's path, so anything else you have staged in the repository is left alone.

To go to the journal directory, for example to search it or run `git log`:

```bash
cd "$(journal dir)"
```

## Documentation

- [Command reference](docs/cli/journal.md): every command and flag, also available as `journal help <command>` and as man pages.
- [Configuration](docs/configuration.md): where the config file lives and what it controls.
- [Development](docs/development.md): building, the architecture and how the tests work.
- [Releasing](docs/releasing.md): how a release is cut.

## License

[MIT](LICENSE)
