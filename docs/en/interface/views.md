[GitMate](../../../README.md) / [Documentation](../README.md) / [Interface](../README.md#interface)

# Choose a catalog view

Each view answers a different question about the same catalog. A checkout can match several views. Adding the tab counts will count some repositories more than once.

| View | TUI | CLI | Includes |
| --- | --- | --- | --- |
| Projects | `:projects` | `gitmate projects` | Projects returned by regular Discovery, including starred ones, and local repositories without a matching server project |
| Local | `:local` | `gitmate local` | Verified checkouts in their actual directory structure |
| Remote | `:remote` | `gitmate remote` | Projects without a verified checkout, including those with a planned destination |
| Starred | `:starred` | `gitmate starred` | Stars from the accounts connected to GitMate |
| Hidden | `:hidden` | `gitmate hidden` | Manually hidden projects and copies |
| Outdated | `:outdated` | `gitmate outdated` | Branches behind their upstream |
| Issues | `:issues` | `gitmate issues` | Errors, missing managed copies and diverged histories |

Run the CLI commands in a shell. Add `--tree` to any of them to print the hierarchy, for example `gitmate remote --tree`. The [CLI](../reference/cli.md#print-a-saved-catalog-view) uses saved visibility settings. Searches and selections in the TUI apply only to that session.

## Follow one project across views

A regular project starts in **Projects** and **Remote**. Clone it and it moves from **Remote** to **Local** while staying in **Projects**. Give it a star on the provider and refresh. It now appears in **Projects**, **Starred** and **Local**. Deleting its last checkout leaves it in **Projects**, **Starred** and **Remote**.

An external project found only through the Starred refresh stays outside **Projects**, even if you clone it.

Switching tabs keeps the current filter. If a project appears to be missing, clear the selection and filter with `Esc`, then check `:hidden` and the archive toggle `H`.

[Other views and commands](../reference/commands.md) · [Configure tabs](../configuration/interface.md)
