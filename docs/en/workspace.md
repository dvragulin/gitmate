# Workspaces and local checkouts

[GitMate](../../README.md) · **English** · [Русский](../ru/workspace.md)

## Choose a workspace

A workspace is a named directory containing repositories. Use [one root](../../examples/config.yaml) for a directory such as `~/GIT`, or list [several roots](../../examples/workspaces.yaml) such as `~/GIT/work` and `~/GIT/personal`. Use absolute paths or paths starting with `~/`. Each root must be distinct, with no symlinks or overlap. If you list the two subdirectories, leave their parent out of `workspaces`.

Open `:workspaces` and use the following keys.

| Key | Action |
| --- | --- |
| `Enter` | Show paths assigned to this workspace |
| `n` | Add a workspace by entering its name and directory |
| `D` | Set the default (★) for projects without a destination |
| `s` | Scan for new checkouts and check existing paths in this workspace |
| `e` | Edit the name or root directory |
| `d` | Detach the workspace after confirmation. At least one workspace must remain |

Changing the root detaches the old paths. Both changing the root and detaching a workspace leave files in place. To move files, select checkouts in the catalog and press `m`.

## Find existing repositories

GitMate scans configured roots on startup and when you add a workspace or change its path. A common parent shown in the tree is only a display label. Scanning starts **below each root** and stops at the first `.git` entry. It skips symlinks, GitMate staging directories and linked worktrees with a `.git` file.

To scan on demand, switch off **Settings → General → Auto scan workspaces** or set `ui.autoScan: false`. GitMate still checks known paths. Press `s` in `:workspaces` to find new checkouts. Press `r` in **[1]** to refresh the server catalog.

| Command | What it shows |
| --- | --- |
| `:projects` | Server groups and projects, plus local repositories without a matching server project |
| `:local` | Verified checkouts in their actual directory structure |
| `:workspace work` | Paths assigned to `work`, including destinations awaiting a clone |
| `:hidden` | Manually hidden projects and their matching checkouts |

## Multiple checkouts of one project

GitMate matches a checkout’s `origin` to a unique SSH or HTTP(S) URL in the catalog. The folder name can differ from the server path. A checkout without `origin` appears as **Local only**. If the URL has no unique match, the checkout appears as **Unlinked**.

For example, the same project can have two checkouts in `work`. In the **Projects** tree, both appear under the same server group.

```text
deploy · work/deploy
deploy · work/cicd/deploy
```

Each row has its own branch, state and selection. Apply `/path:/cicd/deploy` to see only the second copy. When a single copy is visible, the tree and list omit the extra path. Panel **[3] Project** still shows the local path.

## Moving checkouts

Select checkouts with `Space` and press `m`. Choose the destination workspace and press `Enter`. For a project named `team/cicd/deploy` currently at `~/GIT/work/deploy`, the following choices give different destinations in `personal`.

| Path choice | Destination |
| --- | --- |
| Keep relative path | `~/GIT/personal/deploy` |
| Full repository path | `~/GIT/personal/team/cicd/deploy` |
| Remove path prefix → `team` | `~/GIT/personal/cicd/deploy` |

**Keep relative path** is the default when all selected checkouts already have paths. For multiple projects, only shared prefixes can be removed. Press `]` to preview the paths and `[` to return. Resolve occupied or overlapping destinations before confirming. Moves must stay on the same filesystem.

Use `c` to clone. GitMate asks for a destination only for projects without an assigned path. Existing assignments are kept.

## Group operations

Filter first, then press `Space` on a folder. Matching descendants are selected even when folded. Selection can include projects outside the current view. Use `:selected` to check the targets and `a C` to clear the selection. For a batch, switch between **Summary**, **Preview** and **Conflicts** with `[` and `]`. Check skipped projects before confirming.

## Hiding, restoring and deleting repositories

- `h` hides selected projects. Open `:hidden`, select them and press `h` again to restore them. `u` undoes the last hide.
- If you hide a server project before scanning, its matching checkouts appear in `:hidden` without an extra server row. Restoring one checkout leaves the others hidden.
- `H` changes the archived-project filter independently. Both visibility controls leave files on disk.
- **`d` in the catalog permanently removes the selected checkout folders.** Review every path. This includes `.git`, ignored and untracked files, local branches and stashes. Back up anything you need first. The dialog initially selects Cancel.
- If a managed checkout is already missing, the dialog can forget its local record. A successful deletion clears the assignment and cached local state. The repository on the server is untouched.

[Keyboard shortcuts](keyboard-shortcuts.md) · [Recovery](troubleshooting.md)
