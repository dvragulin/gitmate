[GitMate](../../../README.md) / [Documentation](../README.md) / [Configuration](../README.md#configuration)

# Customize the interface

Open `:settings`. Switch tabs with `[` and `]`, select a row with `↑` or `↓` and change it with `←` or `→`. Press `Ctrl+S` to save or `Esc` to discard the preview. Choose **General → Language** to switch between English and Russian. Command names and search filters stay the same.

Under **Appearance**, turn off **Scrollbar** to hide the position indicator in panel borders (`ui.showScrollbar`). Under **General**, turn off **Folder sizes** to skip disk usage checks on focused folders (`ui.groupDiskUsage`). Both options default to enabled. The startup checkout scan runs independently.

![Settings dialog with the available interface options](../../../.media/screenshots/settings.png)

## Choose tabs and columns

Edit `ui.tabs` in `config.yaml` to choose which catalog views appear and in what order. Omitted views remain accessible by [command](../reference/commands.md).

```yaml
ui:
  language: en
  icons: unicode
  tabs: [projects, local, remote, starred, hidden, outdated, issues]
  compactFolders: true
  defaultTree: true
```

Use `:columns` to toggle columns with `Space` and reorder them with `J` and `K`. Save with `Ctrl+S`. The optional `views.yaml` lives next to `config.yaml`.

**`views.yaml`** sets the columns for Projects. `INSTANCE` is displayed as Source and `STATUS` as State. With one configured workspace, GitMate hides the `WORKSPACE` column automatically.

```yaml
views:
  projects:
    columns: [PROJECT, BRANCH, GIT, INSTANCE, WORKSPACE, STATUS]
```

[Themes](themes.md) · [Keyboard customization](keybindings.md)
