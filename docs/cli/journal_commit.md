## journal commit

Append a message to an entry, lint it and git-commit it

### Synopsis

Appends <message> to the entry, lints it, and commits it with the date
taken from the file's path. All same-day entries (the canonical file plus
any `today -n` variants) are staged in the commit.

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

