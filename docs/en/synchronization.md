# Synchronization and branch tracking

[GitMate](../../README.md) · **English** · [Русский](../ru/synchronization.md)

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

## Starred

Press `r` in **[1]** to refresh the regular catalog and starred projects. Automatic star refreshes follow `sync.starred` independently of Discovery. If a refresh fails, GitMate keeps the last complete list for that source. See [Starred repositories](starred.md) for permissions, filters and scheduling.

## Reading the counters

**[2] Status** shows Discovery progress by source. At startup, **Local scan** counts assigned paths checked against the number known at launch, including hidden projects and paths that may no longer exist. **Local** counts visible, verified checkouts. New checkouts found by a workspace scan can increase **Local** without changing the startup total.

A path marked `Checking` is awaiting verification. GitMate retains the last known state during this check. `Missing` indicates that a managed checkout was absent when checked. `Offline` indicates that the workspace root is unavailable. See [Troubleshooting](troubleshooting.md).

Press `r` in **[1]** to run discovery now. A failed request leaves the previous catalog available. `Stale` means the source data is old or the latest refresh failed. `Unavailable` means a project was absent from a successful refresh. Verify access to the project on the server.

## Git indicators and branch updates

The indicator `↓34` means that the current branch is 34 commits behind its upstream. Fetch updates remote-tracking references without moving the local branch, so the count may remain unchanged.

The indicator `↑2` means that the local branch is two commits ahead. Both arrows together indicate diverged histories. `●3` means three changed files and `?2` means two untracked files. `*` indicates local changes when counts are unavailable.

1. Select the repositories with `Space` and press `F` to fetch. In **[4] Progress**, active operations appear first. Press `Enter` on an operation to see its result.
2. Open `:outdated`. Check the branches, select your targets again and press `p`. Review the plan before confirming Pull.
3. Pull uses fast-forward only. If the histories have diverged, inspect both sides and resolve them in Git. For a combined Fetch and fast-forward Pull, use `a s`.

## Branch actions

Select local copies first. Press `a` to open Actions, then choose a key.

| Key | Action |
| --- | --- |
| `u` | Fix **No upstream**. For one repository, choose the remote branch. Batch mode looks for the same branch name on `origin` |
| `m` | Return to each project's default branch. Check the proposed name, which may be `main`, `master` or another branch. Review Fetch, upstream and Pull options |
| `b` | Switch branches. Use `[` and `]` for local and remote choices and `/` to filter |
| `P` | Prune stale remote-tracking refs for `origin` |
| `D` | Review merged local branches for cleanup |

Save local changes before switching branches. GitMate does not automatically stash changes or push commits.

[Change the schedule](configuration.md) · [Troubleshooting](troubleshooting.md)
