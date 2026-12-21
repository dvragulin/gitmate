[GitMate](../../../README.md) / [Documentation](../README.md) / [Guides](../README.md#guides)

# Move repositories between workspaces

To relocate a checkout, use `m`. Editing a workspace root changes which paths GitMate manages and leaves the original files in place.

## Before you begin

Make sure both roots are accessible on the same filesystem. Check the source paths in **[3]**. When the same project has multiple copies, `/path:` followed by part of a local path helps identify the intended one.

## Choose the new paths

1. Select the checkouts in `:local` and press `m`. On a project without a checkout, this assigns a destination for a future clone.
2. Choose the destination workspace. If all selected projects already have assignments, Move keeps relative paths by default.
3. Use `Tab` to reach the path options. Press `e` to type a custom relative path.

For a single checkout, consider `team/cicd/deploy` stored at `~/GIT/work/deploy`. Switching to `personal` gives these choices.

| Path option | Destination |
| --- | --- |
| Keep relative path | `~/GIT/personal/deploy` |
| Full repository path | `~/GIT/personal/team/cicd/deploy` |
| Remove path prefix → `team` | `~/GIT/personal/cicd/deploy` |
| Custom path → `tools/deploy-test` | `~/GIT/personal/tools/deploy-test` |

For a batch, compare the destination for each checkout before and after removing the shared prefix.

![Move billing and catalog to personal and compare two path layouts](../../../.media/demos/move.gif)

## Review and verify

Inspect the [destination tree and conflicts](clone-repositories.md#review-and-start). Confirm **Move**, then check **[4] Progress**. Open `:local` and verify the new path. **Projects** continues to use the server hierarchy. If a path is blocked, [check the destination and workspace](../troubleshooting/local-repositories.md).
