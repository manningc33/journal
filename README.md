# journal

A small terminal journaling tool. It opens dated markdown entries in your editor
and records them as git commits.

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

```bash
git init ~/journal             # the journal is a plain git repository
journal doctor                 # confirms git, the editor and the journal are in order
journal today                  # write
journal commit "first entry"   # adds the message to the entry, then commits it
```

That is all the setup there is: `journal` works without a config file, keeping entries in `~/journal`.

To change something, such as where entries are kept, the editor or the date formats, run `journal config edit`.
It creates `~/.config/journal/config.toml` from a starter file that lists every setting with its default and a comment, opens it in your editor and checks it when you save.
See [Configuration](docs/configuration.md) for the details.

<details>
<summary>The default configuration</summary>

```toml
journal_dir = "~/journal"

[editor]

[entry]
dir = "%Y/%m-%b"
file = "%d-%a.md"
path_case = "lower"
header = "# %B %e, %Y (%A %H:%M)"
header_past = "# %B %e, %Y (%A)"
header_case = "keep"

[open]
create_past = false

[commit]
date = "%Y-%m-%d"
append = "\n\n> {message}\n"
numbering = "off"
[commit.formatter]
enabled = false
cmd = "markdownlint-cli2"
args = ["--fix"]
on_failure = "abort"

[update]
notify = true
```

Each setting is explained in [`config.example.toml`](internal/config/config.example.toml).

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
A new entry starts with a header line (`# June 28, 2026 (Sunday 16:43)`) and opens with the cursor on line 3.
`commit` appends your message to the entry and commits that one file as `YYYY-MM-DD <msg>`, with the date taken from the file's path.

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
