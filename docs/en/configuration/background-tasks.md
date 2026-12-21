[GitMate](../../../README.md) / [Documentation](../README.md) / [Configuration](../README.md#configuration)

# Schedule background tasks

Merge these defaults into `config.yaml`, adjusting only the tasks you want to change. Restart GitMate after editing.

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

Worker counts limit parallel jobs in each pool. Use positive durations with units. Set `sync.fetch.on_startup` to `false` to delay the first automatic Fetch by one interval. To disable automatic network updates, set `enabled: false` under `discovery`, `starred` and `fetch`. Local checks still run. See [Synchronization](../concepts/synchronization.md).

## Choose a startup policy

- **Refresh every time** — set `sync.discovery.on_startup` to `true`.
- **Refresh when due** — leave it `false`. An overdue source can refresh immediately after launch. A new source waits one interval.
- **Manual catalog refresh only** — set `sync.discovery.enabled` and `sync.starred.enabled` to `false`. Press `r` in **[1]** when needed.

To stop automatic searches for new folders, set `ui.autoScan` to `false`. GitMate still verifies assigned paths at startup. See [how the tasks interact](../concepts/synchronization.md).
