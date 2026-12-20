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

Mark repositories or folders with `Space`. Use `c` to clone or `m` to move checkouts. For projects without a checkout, `m` assigns a destination for a future clone. Both actions open a single window with the workspace, path options and a live preview. In narrow terminals the preview appears below the options.

### Choose a destination

Use `Tab` and `Shift+Tab` to change sections. Select an option with `↑` or `↓` or click it. GitMate marks the default workspace with ★ and shows available space for the selected root when known. With one workspace, focus starts on the path options. Press `n` to add a workspace by entering its name and root. This saves the workspace immediately, even if you later cancel the operation.

For example, consider `team/cicd/deploy` stored at `~/GIT/work/deploy`. Switching to `personal` gives these choices.

| Path option | Destination |
| --- | --- |
| Keep relative path | `~/GIT/personal/deploy` |
| Full repository path | `~/GIT/personal/team/cicd/deploy` |
| Remove path prefix → `team` | `~/GIT/personal/cicd/deploy` |
| Custom path → `tools/deploy-test` | `~/GIT/personal/tools/deploy-test` |

**Move** keeps relative paths by default when all eligible projects have assignments. **Clone** keeps existing assignments and applies your choices to unassigned projects. Press `K` to change this. If all eligible projects have assignments, choosing a different workspace or path applies it to them.

Press `e` to enter a path relative to the workspace root. For one project include the final folder name. For multiple projects enter the parent folder. For example, `tools` puts `team/api` and `team/web` in `tools/api` and `tools/web`. Only shared prefixes can be removed. Use `Tab` to complete a directory, `Enter` to apply the edit or `Esc` to undo it.

### Review and start

GitMate checks paths in the background. Use `[` and `]` to switch between the destination tree, conflicts and skipped projects. Scroll with the mouse or arrow keys to inspect each path. The tree marks ready destinations with ✓, retained assignments with = and conflicts with ×.

An occupied folder, overlapping destinations or two projects named `api` under the same custom parent can cause a conflict. Moves must stay on the same filesystem. Already cloned projects are skipped during Clone. Correct the path in the same window or press `r` to check again. Changing tabs, resizing or opening help preserves your choices. If you cancel and reopen the same action for the same selection and workspaces, GitMate restores the last draft in this session and checks the paths again.

Press `Enter` on the action button or click it once. With conflicts, the button explicitly limits the operation to ready projects. Blocked and skipped projects stay selected. If the check finds a change before submission, GitMate shows the revised preview for review. Follow queued work in **[4] Progress**.

## Group operations

Filter first, then press `Space` on a folder. Matching descendants are selected even when folded. Selection can include projects outside the current view. Use `:selected` to check the targets and `a C` to clear the selection. For other batch actions such as Fetch, switch between **Summary**, **Preview** and **Conflicts** with `[` and `]`. Check skipped projects before confirming.

## Hiding, restoring and deleting repositories

- `h` hides selected projects. Open `:hidden`, select them and press `h` again to restore them. `u` undoes the last hide.
- If you hide a server project before scanning, its matching checkouts appear in `:hidden` without an extra server row. Restoring one checkout leaves the others hidden.
- `H` changes the archived-project filter independently. Both visibility controls leave files on disk.
- **`d` in the catalog permanently removes the selected checkout folders.** Review every path. This includes `.git`, ignored and untracked files, local branches and stashes. Back up anything you need first. The dialog initially selects Cancel.
- If a managed checkout is already missing, the dialog can forget its local record. A successful deletion clears the assignment and cached local state. The repository on the server is untouched.

[Keyboard shortcuts](keyboard-shortcuts.md) · [Recovery](troubleshooting.md)
