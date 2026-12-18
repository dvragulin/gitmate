# Configuration

[Gitmate](../../README.md) · **English** · [Русский](../ru/configuration.md)

Run `./bin/gitmate init` from the repository root to locate `config.yaml`. The default directory is `~/.config/gitmate`. Set `XDG_CONFIG_HOME` to an absolute path to use `$XDG_CONFIG_HOME/gitmate` instead. Use the same environment for every command.

Start with the [minimal working file](getting-started.md) or the [full example](../../configs/config.example.yaml). Close Gitmate before editing. Merge the sections below into your file, keeping each key unique. Run `./bin/gitmate check-config` and restart. This validates local settings only.

## Sources and paths

- `version: 1` is the configuration schema. Set `workspace.root` to the parent directory for checkouts. Each entry in `workspace.categories` is a single folder name. Manage existing categories through `:categories` so Gitmate can plan moves.
- Each entry in `gitlab.instances` or `github.instances` needs a stable `name` unique across both providers, ignoring case. Assignments use this name and the numeric project ID. Renaming a source breaks the association.
- For GitLab, set `url` to the server base, such as `https://gitlab.example.com`. Gitmate requests projects and groups visible to the token.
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
  fetch: {enabled: true, interval: 1h, on_startup: true}
  status: {enabled: true, interval: 30s}
```

Worker counts limit parallel jobs in each pool. Use positive durations with units. Set `sync.fetch.on_startup` to `false` to delay the first automatic Fetch by one interval. To disable automatic network updates, set `enabled: false` under both `discovery` and `fetch`. Local checks still run. See [Synchronization](synchronization.md).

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

On Linux, use `command: code` with `args: ["{path}"]` for VS Code. Configure `file_manager` and `browser` with an installed opener such as `xdg-open` and arguments `["{path}"]` and `["{url}"]` respectively. Each argument goes directly to the program. The clipboard command receives the path on standard input.

## Local files

| File | Contents |
| --- | --- |
| `config.yaml` | Sources, schedules, tools and [interface settings](appearance.md) |
| `assignments.yaml` | Project paths, categories, managed checkouts and visibility |
| `catalog.db` | SQLite catalog, Git state and operation history |
| `ui-state.yaml` | Layout, collapsed folders and search history |
| `logs/gitmate.log` | Rotating log, by default `info`, 10 MB per file and three backups |
| `gitmate.lock` | Prevents two processes from using the same configuration directory |

Back up this directory with Gitmate closed. Back up the checkout folders separately.
