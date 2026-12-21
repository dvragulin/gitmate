[GitMate](../../../README.md) / [Documentation](../README.md) / [Troubleshooting](../README.md#troubleshooting)

# Diagnose synchronization problems

## Fetch succeeds but the branch is still behind

`↓34` means your branch is 34 commits behind its known upstream. Fetch updates the remote-tracking references. The local branch stays at the same commit.

1. Check the Fetch result in **[4] Progress**.
2. Run `git status --short --branch` and `git branch -vv` in that checkout. Check which upstream is being compared.
3. If you want to advance the current branch, select the checkout again and press `p`. Review the fast-forward plan.
4. Verify the Pull result and updated count. Local changes or divergent histories may require work in Git first.

## Pull cannot fast-forward

If both arrows have nonzero counts, the branches have diverged. Inspect the commits on each side before choosing how to reconcile them. GitMate does not choose a merge or rebase strategy for you. If the branch lacks an upstream, [configure tracking](../guides/manage-branches.md).

## Automatic Fetch did not run

Check [the schedule](../configuration/background-tasks.md) and whether the copy is linked to a configured source. A source reporting **connection error** pauses Fetch, including manual requests and Sync. Restore connectivity, press `r` in the catalog and check the source state. If only one checkout fails, [check its Git credentials](authentication.md).
