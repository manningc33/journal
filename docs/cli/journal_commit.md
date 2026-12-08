## journal commit

Append a message to an entry, lint it and git-commit it

### Synopsis

Appends <message> to the entry, lints it, and commits it with the date
taken from the file's path.

Only the named file is committed: other entries for the same day and anything
else staged or modified in the journal repository are left as they are.
If linting or the commit fails, the entry is restored, so the command can be
run again.

```
journal commit <file.md> <message>
```

### Examples

```
  journal commit 2026/06-jun/28-sun.md wrote about the trip
```

### Options

```
  -h, --help   help for commit
```

### SEE ALSO

* [journal](journal.md)	 - A terminal journaling tool

