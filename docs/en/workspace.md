# Workspace and repository management

[Gitmate](../../README.md) · **English** · [Русский](../ru/workspace.md)

## Catalog views

| View | What it shows |
| --- | --- |
| `:projects` | Source name and namespace from GitLab or GitHub |
| `:workspace` | Categories and assigned paths, even before a clone exists |
| `:local` | Verified checkouts under the name of the workspace root, for example `GIT` |

Gitmate checks assigned paths. It does not recursively import every Git repository on disk. A category is a physical directory under `workspace.root`. The source name identifies a server in the catalog and is not automatically added to the checkout path.

## Local path prefixes

The following example uses `~/GIT` as the workspace root and `work` as the category.

```text
Projects          gitlab/acme/platform/services/billing
Full              ~/GIT/work/acme/platform/services/billing
− acme            ~/GIT/work/platform/services/billing
− acme/platform   ~/GIT/work/services/billing
```

1. Select the repository with `Space` and press `m`. Choose `work` and press `Enter`.
2. Select **Full repository path** or a group under **Remove path prefix**. Removing `acme/platform` keeps `services/billing`.
3. Switch to **Preview** with `]`. Compare the current and proposed paths. Use `[` to change the prefix.
4. Confirm the plan. A local checkout moves on disk. An uncloned project gets a destination for its next clone. The server namespace stays the same.

For several repositories, the prefix choices come from their common path. Inspect every destination. Two different servers can have a project with the same path. Resolve collisions by choosing another category or keeping more of the prefix. Gitmate checks existing folders against the expected origin.

Use `:categories` to create a category (`n`), rename it (`R`), or remove an empty one (`d`). Review moves before renaming a category that contains checkouts.

## Group operations

Filter first, then press `Space` on a folder. Matching descendants are selected even when folded. Selection can include projects outside the current view. Use `:selected` to check the targets and `a C` to clear the selection. For a batch, switch between **Summary**, **Preview** and **Conflicts** with `[` and `]`. Check skipped projects before confirming.

## Hiding, restoring and deleting repositories

- `h` hides selected projects. Open `:hidden`, select them and press `h` again to restore them. `u` undoes the last hide.
- `H` changes the archived-project filter independently. Both visibility controls leave files on disk.
- **`d` in the catalog permanently removes the selected checkout folders.** Review every path. This includes `.git`, ignored and untracked files, local branches and stashes. Back up anything you need first. The dialog initially selects Cancel.
- If a managed checkout is already missing, the dialog can forget its local record. A successful deletion clears the assignment and cached local state. The repository on the server is untouched.

[Keyboard shortcuts](keyboard-shortcuts.md) · [Recovery](troubleshooting.md)
