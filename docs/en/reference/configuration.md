[GitMate](../../../README.md) / [Documentation](../README.md) / [Reference](../README.md#reference)

# Configuration reference

GitMate reads one YAML document from `config.yaml`. Keys are case-sensitive. Unknown fields fail validation. Use `gitmate check-config` after editing. [Example file](../../../configs/config.example.yaml) · [Configuration guide](../configuration/overview.md)

## Workspaces and sources

| Key | Type | Default or requirement |
| --- | --- | --- |
| `version` | integer | `1` |
| `workspaces` | list | One workspace named `default` at `~/GIT` |
| `workspaces[].name` | string | Unique name |
| `workspaces[].path` | string | Absolute path or a path starting with `~/`. Roots cannot overlap |
| `workspaces[].default` | boolean | At most one. The first is used if omitted throughout |
| `gitlab.instances`, `github.instances` | lists | Empty. Each entry uses the fields below |
| `name` | string | Unique across both providers. Keep it stable because project keys use it |
| `url` | string | GitLab base URL or GitHub API base (default `https://api.github.com` for GitHub). HTTPS required except for literal loopback IPs |
| `token_env` | string | Name of the environment variable holding the token |
| `clone_protocol` | string | `ssh` by default. Also accepts `https` and `http` |

## Workers and schedules

| Key | Type | Default |
| --- | --- | --- |
| `workers.api`, `workers.clone`, `workers.fetch` | positive integers | `8`, `3`, `4` concurrent workers respectively |
| `sync.discovery` | period | Enabled, `15m`, `on_startup: false` |
| `sync.starred` | period | Enabled, `6h`, `on_startup: false` |
| `sync.fetch` | period | Enabled, `1h`, `on_startup: true` |
| `sync.status` | period | Enabled, `30s`. Does not accept `on_startup` |

Each period has a boolean `enabled` and a positive duration `interval`. Startup behavior is specific to the task. See [scheduling](../configuration/background-tasks.md).

## Interface

The following keys belong under `ui`.

| Key | Type | Default and behavior |
| --- | --- | --- |
| `language` | string | `en` or `ru`, default `en` |
| `skin` | string | `auto`. Choose a [theme](../configuration/themes.md) by name |
| `icons` | string | `nerd` by default, `unicode` or `"off"` |
| `tabs` | list | `[projects, local, remote, starred, hidden, outdated, issues]` by default. Also supports `dirty`, `unassigned` and `selected`. Use at least one entry and no duplicates |
| `autoScan` | boolean | `true`. Discover new local checkouts |
| `defaultTree` | boolean | `true`. Open the catalog as a tree |
| `compactFolders` | boolean | `true`. Combine consecutive folder levels |
| `treeGuides`, `highlightTreePath` | boolean | Both `true`. Draw guides and highlight the current path |
| `showDashboard`, `showScrollbar` | boolean | Both `true`. Display the lower panels and position indicator |
| `groupDiskUsage` | boolean | `true`. Calculate size for the focused folder |
| `scrollOffset` | integer | `3`. Non-negative cursor margin |
| `liveSearch` | boolean | `true`. Update results while typing |
| `confirmFetch` | boolean | `false`. Enable to request confirmation |
| `squareBorders` | boolean | `false`. Enable for square panel corners |
| `enableMouse` | boolean | `true`. Activate mouse events at startup |
| `reactive` | boolean | `true`. Watch interface settings for changes |
| `sidebarWidth` | integer | `32`. Valid range 25–55 columns |
| `refreshRate` | duration | `1s`. Positive UI polling interval |

## Palette

`ui.theme` is an optional map of color overrides. Unset colors come from the active skin. Quote hexadecimal color values such as `"#85d9b1"`.

| Purpose | Keys |
| --- | --- |
| Base colors | `foreground`, `background`, `accent`, `muted` |
| Focus | `cursorBg`, `cursorFg`, `projectFocusFg` |
| Selection | `selectedBg`, `selectedFg` |
| Labels and matching | `shortcutsFg`, `matchFg` |
| States | `archivedFg`, `dirtyFg`, `behindFg`, `runningFg`, `errorFg` |

## Tools and logs

Each entry under `tools` accepts a `command` string and an `args` list of strings. Configure `lazygit`, `editor`, `terminal`, `file_manager`, `browser` and `clipboard` independently. [Platform defaults and examples](../configuration/external-tools.md).

| Key | Type | Default |
| --- | --- | --- |
| `logging.level` | string | `info`. Accepts `debug`, `info`, `warn` or `error` |
| `logging.max_size_mb` | positive integer | `10` MB per log file |
| `logging.max_backups` | positive integer | `3` rotated files |
