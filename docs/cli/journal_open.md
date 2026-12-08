## journal open

Open the entry for any date

### Synopsis

Opens the entry for <date>, creating it if needed.

<date> is one of:
  today, yesterday, tomorrow
  YYYY-MM-DD   a calendar date, e.g. 2026-06-28
  -N           N days ago (e.g. -3)

```
journal open <date> [-n]
```

### Examples

```
  journal open yesterday
  journal open 2026-06-28
  journal open -3
  journal open tomorrow -n   add another entry for tomorrow
```

### Options

```
  -h, --help   help for open
  -n, --new    create an additional new entry for the day (28-sun2.md, 28-sun3.md, ...)
```

### SEE ALSO

* [journal](journal.md)	 - A terminal journaling tool

