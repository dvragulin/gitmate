[GitMate](../../../README.md) / [Documentation](../README.md) / [Configuration](../README.md#configuration) · [Русский](../../ru/appearance.md)

# Choose or create a theme

Open `:settings`, switch to **Appearance** with `[` or `]` and change the skin with `←` or `→`. Preview changes before pressing `Ctrl+S` to save. Press `Esc` to cancel.

Available themes under **Appearance** include `default`, `catppuccin-mocha`, `dracula`, `gruvbox-dark`, `nord` or `tokyo-night`. The default setting `auto` looks for a K9s skin. The variables `K9S_CONFIG_DIR` and `K9S_SKIN` specify the K9s configuration directory and skin name. If glyphs appear as squares, switch from `nerd` to `unicode` or `"off"`.

To create a theme, copy [forest.yaml](../../../examples/themes/forest.yaml) to `themes/forest.yaml` inside the [configuration directory](overview.md). Select `forest` as your skin. See the [example configuration](../../../examples/config.yaml) and [built-in palettes](../../../themes/README.md).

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

Check the contrast of focused and marked rows in Tree and List. Check field labels and values in the three dashboard panels. The [configuration reference](../reference/configuration.md#palette) lists every override.
