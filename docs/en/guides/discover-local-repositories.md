[GitMate](../../../README.md) / [Documentation](../README.md) / [Guides](../README.md#guides)

# Find existing repositories

Choose a workspace **above** the checkout directories. For `~/GIT/work/platform/services/catalog`, `~/GIT/work` is a suitable root.

GitMate scans configured roots on startup and when you add a workspace or change its path. A common parent shown in the tree is only a display label. Scanning starts **below each root** and stops at the first `.git` entry. It skips symlinks, GitMate staging directories and linked worktrees with a `.git` file.

To scan on demand, switch off **Settings → General → Auto scan workspaces** or set `ui.autoScan: false`. GitMate still checks known paths. Press `s` in `:workspaces` to find new checkouts. Press `r` in **[1]** to refresh the server catalog.

| Command | What it shows |
| --- | --- |
| `:projects` | Projects returned by regular Discovery, including starred ones, and local repositories without a matching server project |
| `:local` | Verified checkouts in their actual directory structure |
| `:workspace work` | Paths assigned to `work`, including destinations awaiting a clone |
| `:hidden` | Manually hidden projects and their matching checkouts |

## List saved checkouts from the shell

Run `gitmate local` for one absolute path per line or `gitmate local --tree` for the workspace directory structure. Add `--all` to include hidden and filtered archived checkouts. Both formats use the last saved scan. See [catalog commands](../reference/cli.md#print-a-saved-catalog-view) for other views.

## Verify a manual scan

1. Open `:workspaces`, focus the root and press `s`.
2. Follow the scan in **[4] Progress**. Open `:local` and search for the checkout.
3. Compare **Local path** in **[3]** with the directory on disk.

Check `:local status:unlinked` if the server association is missing. GitMate matches a unique `origin` URL even when the checkout has a different folder name.

[Understand origin matching](../concepts/projects-and-checkouts.md) · [Troubleshoot a missing folder](../troubleshooting/local-repositories.md)
