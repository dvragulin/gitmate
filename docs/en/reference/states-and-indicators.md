[GitMate](../../../README.md) / [Documentation](../README.md) / [Reference](../README.md#reference)

# States and indicators

A row can have multiple flags. A checkout can be behind its upstream while the catalog metadata is stale. Press `Enter` on a project for details or [filter by status](search-filters.md).

## Checkout and branch states

| State | Meaning | What to check |
| --- | --- | --- |
| Remote | No verified local copy | Review a [clone destination](../guides/clone-repositories.md) |
| Checking | GitMate is verifying the assigned path | Wait for the scan |
| Missing | A managed checkout was absent when checked | Inspect the path before forgetting it |
| Offline | The workspace root could not be reached | Check the mount and permissions |
| Local only | Checkout has no `origin` | No provider match is expected |
| Unlinked | `origin` has no unique catalog match | Check provider access and the remote URL |
| Synced | Branch is in sync with its known upstream | Check the last Fetch for freshness |
| Ahead / Behind | Commits exist on one side of the tracking relationship | Inspect both counts before pulling |
| No upstream | Current branch has no tracking branch | [Set an upstream](../guides/manage-branches.md) |
| Detached | HEAD points directly to a commit | Inspect changes before switching branches |
| Dirty | Working tree contains changes | Review tracked and untracked files |
| Archived | Provider marks the project as archived | `H` changes archive visibility |
| Stale | Cached provider data is old or the latest refresh failed | Retry the affected refresh |
| Unavailable | Project was absent from a successful refresh or has yet to be verified | Check access and refresh the source |

## Git column

The indicator `↓34` means that the current branch is 34 commits behind its upstream. Fetch updates remote-tracking references without moving the local branch, so the count may remain unchanged.

The indicator `↑2` means that the local branch is two commits ahead. Both arrows together indicate diverged histories. `●3` means three changed files and `?2` means two untracked files. `*` indicates local changes when counts are unavailable.

## Operations

Queued jobs are waiting for a worker. Cloning, Fetching, Pulling and Deleting identify running operations. **Error** can refer to a status check, Fetch or the latest operation. Open **[4] Progress** and press `Enter` on the affected job for details.

## Reading the counters

**[2] Status** shows Discovery progress by source. At startup, **Local scan** counts assigned paths checked against the number known at launch, including hidden projects and paths that may no longer exist. **Local** counts visible, verified checkouts. New checkouts found by a workspace scan can increase **Local** without changing the startup total.

A provider count such as `1 of 2 online` counts configured sources. An API worker count such as `2 of 8` counts busy worker slots. A single source can have more than one job. The tab counts reflect visibility rules. The result count in the catalog also reflects the active search.

[Background schedules](../concepts/synchronization.md) · [Troubleshooting](../troubleshooting/README.md)
