# Configuration

[GitMate](../../README.md) · **English** · [Русский](../ru/configuration.md)

Run `gitmate init` to locate `config.yaml`. The default directory is `~/.config/gitmate`. Set `XDG_CONFIG_HOME` to an absolute path to use `$XDG_CONFIG_HOME/gitmate` instead. Use the same environment for every command.

Start with the [minimal working file](getting-started.md) or the [full example](../../configs/config.example.yaml). Close GitMate before editing. Merge the sections below into your file, keeping each key unique. Run `gitmate check-config` and restart. This validates local settings only.

## Sources and paths

- `version: 1` identifies the configuration format. List at least one workspace under `workspaces`. Each requires a unique `name` and a `path`. Set `default: true` on one entry or the first entry will be used.
- GitMate starts with one workspace named `default` at `~/GIT`. Use `:workspaces` to rename it, change its path or add more roots. Workspace names must be unique regardless of case. The [multi-workspace example](../../examples/workspaces.yaml) uses five independent roots.
- `ui.autoScan` defaults to `true`. Turning it off disables automatic searches for new checkouts. Known paths are still checked. You can [scan a workspace manually](workspace.md#find-existing-repositories).
- Both source sections are optional for local use. Without a configured source, a checkout with an `origin` appears as **Unlinked**.
- Each entry in `gitlab.instances` or `github.instances` needs a stable `name` unique across both providers, ignoring case. Assignments use this name and the numeric project ID. Renaming a source breaks the association.
- For GitLab, set `url` to the server base, such as `https://gitlab.example.com`. GitMate requests projects and groups visible to the token.
- For GitHub, the default API base is `https://api.github.com`. For Enterprise, supply the API base. Discovery requests repositories you own or can access through organization membership (`owner,organization_member`).
- API URLs require HTTPS. Plain HTTP is allowed only with a literal loopback IP for local development.
- Set `token_env` to the **name** of an exported variable. Keep secrets out of YAML and URLs. `clone_protocol` defaults to `ssh`. Use `https` for a Git credential helper.

## Background work

```yaml
workers:
  api: 8
  clone: 3
  fetch: 4

sync:
  discovery: {enabled: true, interval: 15m, on_startup: false}
  starred: {enabled: true, interval: 6h, on_startup: false}
  fetch: {enabled: true, interval: 1h, on_startup: true}
  status: {enabled: true, interval: 30s}
```

Worker counts limit parallel jobs in each pool. Use positive durations with units. Set `sync.fetch.on_startup` to `false` to delay the first automatic Fetch by one interval. To disable automatic network updates, set `enabled: false` under `discovery`, `starred` and `fetch`. Local checks still run. See [Synchronization](synchronization.md).

## External programs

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

## Local files

| File | Contents |
| --- | --- |
| `config.yaml` | Workspace roots, sources, schedules, tools and [interface settings](appearance.md) |
| `assignments.yaml` | Checkout paths, stored origin identifiers and visibility settings |
| `catalog.db` | SQLite catalog, Git state and operation history |
| `ui-state.yaml` | Layout, collapsed folders and search history |
| `logs/gitmate.log` | Rotating log, by default `info`, 10 MB per file and three backups |
| `gitmate.lock` | Prevents two processes from using the same configuration directory |

Back up this directory with GitMate closed. Back up the checkout folders separately.
