## journal update

Update journal to the latest release

### Synopsis

Downloads the latest release for this system, verifies it against the
release's checksums and replaces the journal binary.

A copy installed with `go install` is not replaced: update prints the
command that updates it. A development build is left alone.

```
journal update [flags]
```

### Options

```
      --check   only report whether a newer release exists
  -h, --help    help for update
```

### SEE ALSO

* [journal](journal.md)	 - A terminal journaling tool

