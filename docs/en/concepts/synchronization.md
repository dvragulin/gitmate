[GitMate](../../../README.md) / [Documentation](../README.md) / [Concepts](../README.md#concepts) · [Русский](../../ru/synchronization.md)

# Background tasks and synchronization

To find a repository added on disk, open `:workspaces`, highlight its workspace and press `s`. To refresh projects on GitLab or GitHub, press `r` in **[1]**. To update the remote-tracking branches of selected checkouts, press `F`. Follow operations in **[4] Progress**.

## Background task schedule

| Task | Default schedule | What changes |
| --- | --- | --- |
| Discovery | 15 minutes after each source’s last successful refresh | Refreshes the server catalog from the GitLab and GitHub APIs |
| Starred | Every 6 hours while GitMate is running | Loads your stars separately for each source |
| Local scan | At startup | Checks paths already assigned to projects |
| Workspace scan | At startup, when adding a workspace or changing its root, and when enabling `ui.autoScan` | Finds new checkouts under configured roots |
| Status | Every 30 seconds | Checks the current branch, working tree and distance from the known upstream |
| Fetch | Due repositories at startup, then hourly per repository | Updates remote-tracking refs from `origin` |

GitMate saves the last successful Discovery time for each source, including manual refreshes. With `sync.discovery.on_startup: false`, overdue sources refresh immediately in the background. Other sources wait out the remaining interval. A new source waits one full interval. After an API failure, GitMate waits one interval before retrying. Set `on_startup: true` to refresh all sources on each launch, or `enabled: false` for manual refreshes only.

Automatic Fetch runs for managed checkouts linked to configured sources with a supported `origin`. Repositories marked **Local only** or **Unlinked** are skipped. Hiding a project changes its visibility and leaves the schedule in place.

When a source reports **connection error**, GitMate pauses scheduled and manual Fetch, including the Fetch step of Sync. Other sources continue normally. Press `r` in the catalog to retry Discovery for all sources. After a successful refresh, due repositories resume on their existing schedule.

## How the tasks interact

```mermaid
flowchart LR
    API[Discovery] --> Catalog[Project metadata]
    Scan[Local scan] --> Status[Git status]
    Fetch --> Refs[Remote-tracking refs]
    Refs --> Status
    Status --> Counts[Ahead and behind]
    Pull[Confirmed fast-forward pull] --> Branch[Local branch]
    Branch --> Status
```

The status check compares the current branch with the last known upstream. A successful Fetch can increase the number of commits behind. Use [Pull or Sync](../guides/synchronize-repositories.md) when you want to advance the local branch.

[Configure schedules](../configuration/background-tasks.md) · [Read the counters](../reference/states-and-indicators.md)
