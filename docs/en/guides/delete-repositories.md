[GitMate](../../../README.md) / [Documentation](../README.md) / [Guides](../README.md#guides)

# Delete a local checkout

> [!WARNING]
> Deleting a checkout permanently removes its directory, including `.git`, ignored and untracked files, local branches and stashes. Back up anything you need first. GitMate cannot undo a deletion.

## Review the selection

1. Open `:local`. Check the path in **[3] Project** and press `Space` on each copy to delete.
2. Open `:selected`. Check for selections outside the previous view, including folded folders.
3. Press `d`. Review **every directory** in the confirmation window, including any local changes. Cancel is selected initially.
4. Confirm only when the paths are correct. Check each outcome in **[4] Progress**.

## Check submodules

The confirmation shows the number of initialized submodules and lists their paths under each checkout. Deleting the parent also removes these submodules, including their Git data and ignored files.

GitMate checks each submodule before confirmation and again before removal. It stops if the worktree has uncommitted changes or untracked files, if a stash exists, or if `HEAD` differs from the commit recorded in the parent index. It also stops if a commit on `HEAD` or a local branch is missing from all remote-tracking branches. This check uses local refs. Fetch in the submodule if those refs are out of date.

Independent nested repositories, linked worktrees and submodule metadata that GitMate cannot match to an initialized checkout block deletion. Moving a checkout with `.git/modules` remains unsupported.

## Verify what remains

| Situation | Expected result |
| --- | --- |
| Another checkout remains | Its path and branch remain visible in **Local** |
| Last copy of a known regular project | The checkout leaves **Local**. The project remains in **Projects** and **Remote** without waiting for Discovery |
| Last copy of a starred project | It remains in **Starred** and **Remote**. If regular Discovery found it, it also remains in **Projects** |
| Local-only checkout | The local entry disappears. There is no corresponding server project |

If GitMate has a saved server ID but no cached provider metadata, it retains the known project path. The row can show **Unavailable** until a successful refresh confirms access. A scanned **Unlinked** folder has no unique server identity to retain.

Deleting a checkout leaves the server repository untouched. If an assigned folder is already missing, `d` offers to forget the missing local record. Verify that the workspace is mounted first.

In `:workspaces`, `d` detaches a workspace and leaves files in place. To keep the files and remove a row from the catalog, [hide it](hide-repositories.md).

[Recover after an interruption](../troubleshooting/local-repositories.md#recovery-after-an-interrupted-operation)
