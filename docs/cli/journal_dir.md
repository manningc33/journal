## journal dir

Print the journal directory

### Synopsis

Prints the journal directory, the journal_dir setting as an absolute path.

A program cannot change your shell's directory, so to go there:

  cd "$(journal dir)"

```
journal dir [flags]
```

### Examples

```
  cd "$(journal dir)"
  grep -ri "trip" "$(journal dir)"
```

### Options

```
  -h, --help   help for dir
```

### SEE ALSO

* [journal](journal.md)	 - A terminal journaling tool

