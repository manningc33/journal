# Configuration

The config file is optional.
Without it, the built-in defaults apply, and usually only `journal_dir` (default `~/journal`) needs setting.

[`config.example.toml`](../internal/config/config.example.toml) is the reference: it lists every setting with its default and explains it, including the date format specifiers.
`journal config edit` writes that file as your starter config.
This page covers where the file lives and how a few of the settings behave.

## Where the file is

`journal` reads the first of these:

1. the file named by `$JOURNAL_CONFIG`
2. `$XDG_CONFIG_HOME/journal/config.toml`
3. `~/.config/journal/config.toml`

| Command | What it does |
|---|---|
| `journal config path` | prints which file is read |
| `journal config show` | prints the configuration in effect |
| `journal config edit` | opens the file in your editor, creating it from the example if it is missing |

The config is checked when it loads.
A misspelt key, or a path format that could not be mapped back to a date, is an error that names the file and the setting.

## Editor

The editor is the first of these that is set:

1. `[editor] cmd` in the config
2. `$VISUAL`
3. `$EDITOR`
4. `nvim`

`$VISUAL` and `$EDITOR` may include arguments, such as `code --wait`.

## Past and future days

`journal open <date>` opens the entry for a past day.
If that day has no entry, it says so and creates nothing, so looking back through the journal never leaves empty files behind.
To create the entry, add `-n`; to always create, set `create_past = true` under `[open]`.

An entry created for a past day gets the `header_past` header, which by default has no time of day: `# june 27, 2026 (saturday)`.
If you change `header`, change `header_past` to match.

Entries are never created for a future date.

## Formatter

Formatting is optional and off by default.
With `enabled = true` under `[formatter]`, `commit` runs the formatter on the entry after appending the message.
If the formatter is not installed, `commit` prints a warning and carries on.
If the formatter runs and exits with an error, `on_failure` decides what happens:

| `on_failure` | Result |
|---|---|
| `"abort"` (default) | the entry is put back as it was and nothing is committed |
| `"warn"` | the error is printed and the entry is committed as the formatter left it |

`"warn"` suits a tool like `markdownlint-cli2 --fix`, which fixes what it can and then exits with an error for whatever it could not fix.

## Update notice

The daily "new version" notice only appears in a terminal and outside CI.
The check behind it runs in the background, so it never delays a command.
