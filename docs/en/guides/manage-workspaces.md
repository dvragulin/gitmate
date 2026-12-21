[GitMate](../../../README.md) / [Documentation](../README.md) / [Guides](../README.md#guides) · [Русский](../../ru/workspace.md)

# Manage workspaces

## Choose a workspace

A workspace is a named directory containing repositories. Use [one root](../../../examples/config.yaml) for a directory such as `~/GIT`, or list [several roots](../../../examples/workspaces.yaml) such as `~/GIT/work` and `~/GIT/personal`. Use absolute paths or paths starting with `~/`. Each root must be distinct, with no symlinks or overlap. If you list the two subdirectories, leave their parent out of `workspaces`.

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

## Verify an assignment

Type `:workspace work` to inspect paths assigned to `work`. This includes planned destinations. Compare `:local workspace:work` to see only verified checkouts. Clear the filter with `Esc` when you finish.

[Scan a workspace](discover-local-repositories.md) · [Move repositories between workspaces](move-repositories.md)
