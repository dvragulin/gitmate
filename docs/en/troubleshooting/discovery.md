[GitMate](../../../README.md) / [Documentation](../README.md) / [Troubleshooting](../README.md#troubleshooting)

# Missing projects and stale data

## Empty catalog or missing project

1. Open `:projects`. Clear the selection and any search with `Esc`. If you starred the project, open [`:starred`](../guides/starred-repositories.md#missing-projects). Check `:hidden` and the archive toggle `H`.
2. Press `r` in **[1]**. By default, a new source waits one interval before its first automatic refresh. Check `:instances` for the status of each configured source.
3. Quit GitMate and run `gitmate check-config`. Check that the token variable is exported in the shell that launches GitMate. For GitHub, check repository access and organization membership. See [Source configuration](../configuration/overview.md).

## Project missing after local deletion

Open `:remote`. Clear filters such as `local:true`, `path:`, `branch:` or `workspace:` that require local data. Search for the server project name, which can differ from the checkout folder. Check `:starred` if you gave it a star. If another copy remains, check `:local` instead.

A checkout that was **Local only** or **Unlinked** may have no corresponding project in the cached catalog. [How projects are matched](../concepts/projects-and-checkouts.md) explains the distinction.

## Unexpected refresh at launch

`sync.discovery.on_startup: false` respects the saved refresh time. An overdue source can start immediately. Check the [background schedule](../configuration/background-tasks.md) before disabling automatic refresh.

## Verify the source

After a successful refresh, check `:instances` and filter the catalog by `instance:` with the configured source name. If the project is still **Unavailable**, confirm that the token owner can read it on the provider.
