[GitMate](../../../README.md) / [Documentation](../README.md) / [Configuration](../README.md#configuration) · [Русский](../../ru/configuration.md)

# Configure GitMate

Run `gitmate init` to locate `config.yaml`. The default directory is `~/.config/gitmate`. Set `XDG_CONFIG_HOME` to an absolute path to use `$XDG_CONFIG_HOME/gitmate` instead. Use the same environment for every command.

Start with the [minimal working file](../getting-started/first-configuration.md) or the [full example](../../../configs/config.example.yaml). Close GitMate before editing. Merge only the sections you need into your file, keeping each key unique. Run `gitmate check-config` and restart. This validates local settings only.

## Choose what to change

| Setting | Where to start |
| --- | --- |
| Local directories | [Manage workspaces](../guides/manage-workspaces.md) |
| Account tokens and Git credentials | [Authentication](authentication.md) |
| Refresh intervals and worker limits | [Background tasks](background-tasks.md) |
| Tabs, columns, icons and language | [Interface settings](interface.md) |
| Color palette | [Themes](themes.md) |
| Commands and shortcuts | [Aliases and keybindings](keybindings.md) |
| Editor and terminal | [External tools](external-tools.md) |

Use [the configuration reference](../reference/configuration.md) to check types and defaults. The [file inventory](../reference/files-and-directories.md) identifies which files contain settings, assignments and cached data.
