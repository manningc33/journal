## journal init

Set up the journal directory, its git repository and a starter config

### Synopsis

Creates the journal directory, makes it a git repository, and writes a
commented starter config.

Each step is skipped if it is already done, so init is safe to run again:
an existing config is never overwritten and an existing repository is never
re-initialized.

With [dir], the starter config points journal_dir at it. Without it, the
journal directory comes from the config, or is ~/journal by default.

```
journal init [dir] [flags]
```

### Examples

```
  journal init
  journal init ~/notes/journal
```

### Options

```
  -h, --help   help for init
```

### SEE ALSO

* [journal](journal.md)	 - A terminal journaling tool

