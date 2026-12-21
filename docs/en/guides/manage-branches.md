[GitMate](../../../README.md) / [Documentation](../README.md) / [Guides](../README.md#guides)

# Manage branches and upstreams

Select local copies first. Press `a` to open Actions, then choose a key.

| Key | Action |
| --- | --- |
| `u` | Fix **No upstream**. For one repository, choose the remote branch. Batch mode looks for the same branch name on `origin` |
| `m` | Return to each project's default branch. Check the proposed name, which may be `main`, `master` or another branch. Review Fetch, upstream and Pull options |
| `b` | Switch branches. Use `[` and `]` for local and remote choices and `/` to filter |
| `P` | Prune stale remote-tracking refs for `origin` |
| `D` | Review merged local branches for cleanup |

Save local changes before switching branches. GitMate does not automatically stash changes or push commits.

## Repair a branch with no upstream

Open `:local status:no_upstream`. Select one checkout, press `a u` and review the remote branch. After confirmation, check the tracking relationship with `git branch -vv` inside the checkout. For a batch, review any skipped branches individually.

## Return to the default branch

Select the checkouts and press `a m`. Verify each proposed branch before confirming. Reopen `:local`, clear any active filter and check **Branch**. The default may differ between projects.

[Fetch and pull updates](synchronize-repositories.md)
