## journal config path

Print the path of the config file in use

### Synopsis

Prints the path of the config file in use, whether or not it exists.

It is $JOURNAL_CONFIG if set, else $XDG_CONFIG_HOME/journal/config.toml,
else ~/.config/journal/config.toml.

```
journal config path [flags]
```

### Options

```
  -h, --help   help for path
```

### SEE ALSO

* [journal config](journal_config.md)	 - Show, locate or edit the configuration

