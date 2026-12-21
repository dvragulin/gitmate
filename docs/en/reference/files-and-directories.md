[GitMate](../../../README.md) / [Documentation](../README.md) / [Reference](../README.md#reference)

# Files and directories

Run `gitmate init` to locate `config.yaml`. The default directory is `~/.config/gitmate`. Set `XDG_CONFIG_HOME` to an absolute path to use `$XDG_CONFIG_HOME/gitmate` instead. Use the same environment for every command.

| File | Contents |
| --- | --- |
| `config.yaml` | Workspace roots, sources, schedules, tools and [interface settings](../configuration/interface.md) |
| `assignments.yaml` | Checkout paths, stored origin identifiers and visibility settings |
| `catalog.db` | SQLite catalog, Git state and operation history |
| `ui-state.yaml` | Layout, collapsed folders and search history |
| `logs/gitmate.log` | Rotating log, by default `info`, 10 MB per file and three backups |
| `gitmate.lock` | Prevents two processes from using the same configuration directory |
| `themes/` | User-defined [palettes](../configuration/themes.md) |
| `aliases.yaml`, `hotkeys.yaml` | Optional commands and keybindings |
| `views.yaml` | Saved column choices |
| Recovery journals | Paths involved in interrupted operations. Follow the [recovery instructions](../troubleshooting/local-repositories.md#recovery-after-an-interrupted-operation) |

Back up this directory with GitMate closed. Back up the checkout folders separately. Treat logs, paths and search history as private when sharing a report.
