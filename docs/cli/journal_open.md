## journal open

Open the entry for a date, or the journal directory

### Synopsis

Opens the entry for <date>, or the journal directory when no date is given.

<date> is one of:
  today, yesterday
  YYYY-MM-DD   a calendar date, e.g. 2026-06-28
  -N           N days ago (e.g. -3)

A past day that has no entry is reported, not created: pass -n to create it,
or set [open] create_past = true to always create. An entry created for a
past day gets the [entry] header_past header, which by default has no time
of day. Entries are never created for a future date.

```
journal open [date] [-n]
```

### Examples

```
  journal open             the journal directory
  journal open yesterday
  journal open 2026-06-28
  journal open -3
  journal open -3 -n   create an entry for that day, or add another to it
```

### Options

```
  -h, --help   help for open
  -n, --new    create a new entry for the day, in addition to any it has (28-sun2.md, 28-sun3.md, ...)
```

### SEE ALSO

* [journal](journal.md)	 - A terminal journaling tool

