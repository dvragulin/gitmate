[GitMate](../../../README.md) / [Documentation](../README.md) / [Guides](../README.md#guides)

# Clone repositories

Connect [GitLab](connect-gitlab.md) or [GitHub](connect-github.md) and configure Git credentials for the chosen protocol. Check that the target workspace is available.

## Select the projects

Open `:remote` or `:starred remote`. Select projects with `Space`. To clone part of a group, filter the tree first and mark the folder. Check `:selected` and press `c`.

## Choose a destination

Use `Tab` and `Shift+Tab` to change sections. Select an option with `↑` or `↓` or click it. GitMate marks the default workspace with ★ and shows available space for the selected root when known. With one workspace, focus starts on the path options. Press `n` to add a workspace by entering its name and root. This saves the workspace immediately, even if you later cancel the operation.

Consider two projects, `platform/services/billing` and `platform/services/catalog`, in a workspace rooted at `~/GIT/work`.

| Choice | First destination | Second destination |
| --- | --- | --- |
| Full repository path | `platform/services/billing` | `platform/services/catalog` |
| Remove prefix `platform` | `services/billing` | `services/catalog` |
| Remove prefix `platform/services` | `billing` | `catalog` |
| Custom parent `sandbox` | `sandbox/billing` | `sandbox/catalog` |

![Clone preview before and after removing the platform/services prefix](../../../.media/demos/clone.gif)

**Clone** keeps existing assignments and applies your choices to unassigned projects. Press `K` to change this. If all eligible projects have assignments, choosing a different workspace or path applies it to them.

Press `e` to enter a path relative to the workspace root. For one project include the final folder name. For multiple projects enter the parent folder. For example, `tools` puts `team/api` and `team/web` in `tools/api` and `tools/web`. Only shared prefixes can be removed. Use `Tab` to complete a directory, `Enter` to apply the edit or `Esc` to undo it.

## Review and start

GitMate checks paths in the background. Use `[` and `]` to switch between the destination tree, conflicts and skipped projects. Scroll with the mouse or arrow keys to inspect each path. The tree marks ready destinations with ✓, retained assignments with = and conflicts with ×.

An occupied folder, overlapping destinations or two projects named `api` under the same custom parent can cause a conflict. Moves must stay on the same filesystem. Already cloned projects are skipped during Clone. Correct the path in the same window or press `r` to check again. Changing tabs, resizing or opening help preserves your choices. If you cancel and reopen the same action for the same selection and workspaces, GitMate restores the last draft in this session and checks the paths again.

Press `Enter` on the action button or click it once. With conflicts, the button explicitly limits the operation to ready projects. Blocked and skipped projects stay selected. If the check finds a change before submission, GitMate shows the revised preview for review. Follow queued work in **[4] Progress**.

## Verify the result

Open `:local` and check the new **Local path** in **[3] Project**. The project keeps its original server namespace. To change the destination later, [move the checkout](move-repositories.md).

[Dialog shortcuts](../reference/keyboard-shortcuts.md#clone-and-move) · [Credential failures](../troubleshooting/authentication.md)
