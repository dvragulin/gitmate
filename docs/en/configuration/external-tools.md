[GitMate](../../../README.md) / [Documentation](../README.md) / [Configuration](../README.md#configuration)

# Configure external tools

Open `:settings` → **Tools** to change the editor and terminal. This example configures VS Code and iTerm on macOS.

```yaml
tools:
  editor:
    command: open
    args: ["-a", "Visual Studio Code", "{path}"]
  terminal:
    command: open
    args: ["-a", "iTerm", "{path}"]
```

On Linux, GitMate uses `xdg-open` for URLs and directories and prefers `wl-copy` on Wayland or `xclip` on X11. Editor detection checks `code`, `VISUAL`, `EDITOR`, `nvim`, `vim` and `vi` in order. Environment values must be executable names or paths without arguments. Explicit YAML settings take precedence.

## Test a launcher

Focus a checkout in `:local` and press `e` to open the editor or `t` to open the terminal. Check the directory against **Local path** in **[3]**. Set a single executable in `command` and supply arguments separately. GitMate substitutes `{path}` for a checkout directory and `{url}` for the repository page.

[Tool configuration keys](../reference/configuration.md#tools-and-logs) · [All launcher shortcuts](../reference/keyboard-shortcuts.md#repository-operations)
