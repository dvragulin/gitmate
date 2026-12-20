# Appearance and shortcuts

[GitMate](../../README.md) · **English** · [Русский](../ru/appearance.md)

Open `:settings`. Switch tabs with `[` and `]`, select a row with `↑` or `↓` and change it with `←` or `→`. Press `Ctrl+S` to save or `Esc` to discard the preview. Choose **General → Language** to switch between English and Russian. Command names and search filters stay the same.

Under **Appearance**, turn off **Scrollbar** to hide the position indicator in panel borders (`ui.showScrollbar`). Under **General**, turn off **Folder sizes** to skip disk usage checks on focused folders (`ui.groupDiskUsage`). Both options default to enabled. The startup checkout scan runs independently.

## Themes

Available themes under **Appearance** include `default`, `catppuccin-mocha`, `dracula`, `gruvbox-dark`, `nord` or `tokyo-night`. The default setting `auto` looks for a K9s skin. The variables `K9S_CONFIG_DIR` and `K9S_SKIN` specify the K9s configuration directory and skin name. If glyphs appear as squares, switch from `nerd` to `unicode` or `"off"`.

To create a theme, copy [forest.yaml](../../examples/themes/forest.yaml) to `themes/forest.yaml` inside the [configuration directory](configuration.md). Select `forest` as your skin. See the [example configuration](../../examples/config.yaml) and [built-in palettes](../../themes/README.md).

Override individual colors in **Colors** or merge this example into `config.yaml`. The cursor follows the focused row. The selection colors mark repositories you have explicitly selected.

```yaml
ui:
  language: en
  skin: nord
  icons: unicode
  tabs: [projects, local, remote, starred, hidden, outdated, issues]
  defaultTree: true
  compactFolders: true
  treeGuides: true
  highlightTreePath: true
  enableMouse: true
  theme:
    accent: "#85d9b1"
    cursorBg: "#354d46"
    projectFocusFg: "#92e6a8"
    selectedBg: "#273c36"
    selectedFg: "#abe6c8"
```

## Columns, aliases and hotkeys

Use `:columns` to toggle columns with `Space` and reorder them with `J` and `K`. Save with `Ctrl+S`. The optional files below live next to `config.yaml`. Use a separate file for each block.

**`views.yaml`** sets the columns for Projects. `INSTANCE` is displayed as Source and `STATUS` as State. With one configured workspace, GitMate hides the `WORKSPACE` column automatically.

```yaml
views:
  projects:
    columns: [PROJECT, BRANCH, GIT, INSTANCE, WORKSPACE, STATUS]
```

**`aliases.yaml`** makes `:work` open the assigned paths in the workspace named `work`.

```yaml
aliases:
  work: workspace work
```

**`hotkeys.yaml`** binds `Shift+1` (`!` on a US keyboard) to the queue.

```yaml
hotKeys:
  queue:
    shortCut: Shift-1
    command: queue
```

[Default shortcuts](keyboard-shortcuts.md) · [Commands and filters](search.md)
