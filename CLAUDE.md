# CLAUDE.md

`journal` is a Go CLI for terminal journaling, a rewrite of two Bash scripts (`today.sh` / `jcommit.sh`).

The build commands, architecture and testing guide are in `docs/development.md`, imported here:

@docs/development.md

## Rules

- **Parity.** The default entry path and commit message must stay what the original scripts wrote: `2026/06-jun/28-sun.md` and `2026-06-28 <msg>`.
  With `header_case = "lower"` the header must be theirs too: `# june 28, 2026 (sunday 16:43)`.
  Tests in `config`/`entry`/`datefmt` assert this exact output - update them deliberately, not to make red go green.
- **Config schema.** Existing config files depend on every key name, so never rename or remove one; adding a key is safe.
  `TestSchemaIsStable` in `internal/config` pins the keys and defaults.
- **External commands** go through `run.Runner`, never `os/exec` directly outside `internal/run`.
- **`commit`** must derive its date from the path (validated), commit exactly one entry, and mutate the file only after validation succeeds.
  "Exactly one" means the named file only: never same-day variants, never whatever else is staged.
  Any failure after the append must restore the file's original bytes and leave the index as it was, so a rerun appends the message once.
  The message, when it comes from the editor, is read before the append.
  Add a case to `commit_scope.txtar` or `commit_retry.txtar` when touching this.
- **`config edit`** never overwrites an existing config.
- **Generated files.** Never edit `docs/cli` by hand; it is generated from the command help.
- **Docs.** User-facing behavior is documented in command help, and settings in `config.example.toml`; the hand-written docs link to those instead of repeating them.
  Keep `docs/development.md` current when a package's role changes.
