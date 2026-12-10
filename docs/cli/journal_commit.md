## journal commit

Append a message to an entry and git-commit it

### Synopsis

Appends <message> to the entry and commits it with the date taken from the
file's path.

Formatting is optional: with [commit.formatter] enabled in the config, the entry is
run through the formatter before it is committed. If the formatter fails,
nothing is committed, unless on_failure = "warn" is set.

Both arguments are optional:
  - With no file, today's entry is committed. If today has several entries,
    the one with uncommitted changes is used; if that does not single one
    out, the entries are listed so you can name the file.
  - With no message, your editor opens to write one.

The first argument is the file if it names an existing file. If it does not
exist but looks like a path (it contains a path separator or ends in .md),
the command fails. Otherwise every argument is message text. To start a
message with a dash and no file, put -- first: journal commit -- -5 pushups

Only that one file is committed: other entries for the same day and anything
else staged or modified in the journal repository are left as they are.
Whenever nothing is committed, the entry is restored, so the command can be
run again.

```
journal commit [file.md] [message]
```

### Examples

```
  journal commit 2026/06-jun/28-sun.md wrote about the trip
  journal commit wrote about the trip     today's entry
  journal commit                          today's entry, message from the editor
```

### Options

```
  -h, --help   help for commit
```

### SEE ALSO

* [journal](journal.md)	 - A terminal journaling tool

