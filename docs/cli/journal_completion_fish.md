## journal completion fish

Generate the autocompletion script for fish

### Synopsis

Generate the autocompletion script for the fish shell.

To load completions in your current shell session:

	journal completion fish | source

To load completions for every new session, execute once:

	journal completion fish > ~/.config/fish/completions/journal.fish

You will need to start a new shell for this setup to take effect.


```
journal completion fish [flags]
```

### Options

```
  -h, --help              help for fish
      --no-descriptions   disable completion descriptions
```

### SEE ALSO

* [journal completion](journal_completion.md)	 - Generate the autocompletion script for the specified shell

