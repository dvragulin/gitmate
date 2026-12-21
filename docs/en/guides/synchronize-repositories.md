[GitMate](../../../README.md) / [Documentation](../README.md) / [Guides](../README.md#guides)

# Fetch and pull updates

Use Fetch to learn about new remote commits. Use Pull to advance a local branch. Open `:local` and inspect the current branches and working trees before selecting checkouts.

## Review a batch update

1. Select the repositories with `Space` and press `F` to fetch. In **[4] Progress**, active operations appear first. Press `Enter` on an operation to see its result.
2. Open `:outdated`. Check the branches, select your targets again and press `p`. Review the plan before confirming Pull.
3. Pull uses fast-forward only. If the histories have diverged, inspect both sides and resolve them in Git. For a combined Fetch and fast-forward Pull, use `a s`.

## Verify the result

Check **[4] Progress** for each repository. A successful fast-forward moves the branch to the upstream commit known at that time. The checkout leaves **Outdated** when it is no longer behind.

If Fetch succeeds but `↓34` remains, [check what changed](../troubleshooting/synchronization.md). If there is no upstream, [configure branch tracking](manage-branches.md).
