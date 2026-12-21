[GitMate](../../../README.md) / [Documentation](../README.md) / [Troubleshooting](../README.md#troubleshooting)

# Diagnose local checkout problems

## A checkout is missing from Local

1. Open `:hidden` and search for the project. If it was hidden before the scan, matching checkouts are hidden too. Select the required copy with `Space` and press `h` to restore it.
2. Open `:workspaces` and check the root. A checkout at `~/GIT/work/team/api` belongs under a root such as `~/GIT/work`. The scanner skips the root itself, symlinks, nested repositories and linked worktrees.
3. If the root is offline, mount the volume. Press `s` on the workspace and check `:local` after the scan finishes. This works even when `ui.autoScan` is off.

## A project appears twice or has an extra path

Compare the local paths in **[3] Project**. Two checkouts of the same project have separate rows. Filter by `/path:` followed by part of the local path, for example `/path:/cicd/deploy`. The path beside the name disappears when only one copy matches.

If a checkout appears as **Unlinked** alongside a remote project, run `git remote get-url origin` in that checkout. Compare it with the project's clone URLs and press `r` to refresh the catalog. GitMate leaves the copy unlinked if several sources match. See [Workspaces](../concepts/projects-and-checkouts.md#multiple-checkouts-of-one-project).

## Missing checkouts and blocked moves

Check the assigned path in **[3]** and make sure the volume is mounted. Compare `origin` with the project URL. GitMate checks ordinary clones under the workspace root. Linked worktrees, shared Git directories and conflicting destinations can prevent a move or deletion.

If you intentionally removed the directory, select the missing managed checkout and press `d`. Confirm only after the dialog shows the expected missing path. **For an existing checkout, this deletes the folder on disk.** See [Delete a local checkout](../guides/delete-repositories.md).

If startup reports `not a directory` for a path that exists, check for symlinks in `workspaces[].path` and its parents. Use the physical path reported by `pwd -P` from the workspace directory.

## Recovery after an interrupted operation

Restart with the same configuration and workspace root. GitMate checks the journals for interrupted moves, clones and deletions. It never resumes recursive deletion at startup. If recovery requests review, preserve the journal and remaining files, inspect the reported paths and check `:logs` before retrying.

If the configuration is locked, close the other GitMate process. The lock file can remain after a clean exit. Leave it in place.
