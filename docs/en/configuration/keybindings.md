[GitMate](../../../README.md) / [Documentation](../README.md) / [Configuration](../README.md#configuration)

# Define aliases and keyboard shortcuts

Create the optional files below in the [configuration directory](../reference/files-and-directories.md). Save each block in its own file.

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

[Default shortcuts](../reference/keyboard-shortcuts.md) · [Commands and filters](../reference/commands.md)

Restart GitMate and try `:work` and the configured key. If the terminal sends a different character for `Shift+1`, choose a shortcut that matches your keyboard layout.
