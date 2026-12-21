[GitMate](../../../README.md) / [Documentation](../README.md) / [Concepts](../README.md#concepts)

# Sources and discovery

A source combines a provider, a stable name, an API address and an account token. GitMate keeps the last successful catalog for each source so you can browse it while the server is unreachable.

## Which projects are included?

| Provider | Regular discovery | Separate Starred refresh |
| --- | --- | --- |
| GitLab | Projects and groups visible to the token | Projects starred by the token owner |
| GitHub | Repositories owned by the account or accessible through organization membership | Repositories starred by the token owner, including external projects |

Regular Discovery determines which server projects appear in **Projects**. A star adds a second way to find an existing project. External repositories returned only by the star query stay outside **Projects**. [Starred](../guides/starred-repositories.md) describes what happens when you remove a star on the provider.

## What triggers a refresh?

Press `r` in **[1]** to request both inventories. Watch the source rows in **[2] Status**. Automatic refreshes have [separate schedules](../configuration/background-tasks.md). A failed refresh leaves the previous inventory intact.

A stale catalog can still contain useful paths. An unavailable project was absent from a successful refresh. Check access before assuming that someone deleted it.

## Local changes

When you add an existing checkout to disk, [scan its workspace](../guides/discover-local-repositories.md). For new commits on a branch, [fetch Git references](../guides/synchronize-repositories.md). Neither operation requires rebuilding the entire provider catalog.
