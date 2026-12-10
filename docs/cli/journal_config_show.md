## journal config show

Print the effective configuration as TOML

### Synopsis

Prints the configuration journal is using: the built-in defaults with
the config file applied on top. Paths are shown as the file has them, with
~ and $ENV unexpanded; journal doctor shows where they point.

The first line is a comment naming the config file, whether or not it
exists: $JOURNAL_CONFIG if set, else $XDG_CONFIG_HOME/journal/config.toml,
else ~/.config/journal/config.toml.

The output is valid TOML and can be saved as a config file.

```
journal config show [flags]
```

### Options

```
  -h, --help   help for show
```

### SEE ALSO

* [journal config](journal_config.md)	 - Show or edit the configuration

