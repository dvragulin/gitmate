# Search and commands

[GitMate](../../README.md) · **English** · [Русский](../ru/search.md)

Press `:` to open commands or `/` to filter the current view. Use `Tab` to complete input and `↑` or `↓` to choose a suggestion. `Enter` applies it and `Esc` cancels. In search, `Ctrl+P` and `Ctrl+N` move through previous queries.

Prefix a term with `~` to match paths with the built-in [fzf](https://github.com/junegunn/fzf) algorithm. For example, `/~pltfm` matches `platform`. List view ranks all results by score. Tree view ranks projects within each folder. No separate fzf executable is required.

## Examples

| Input | Result |
| --- | --- |
| `/billing api` | Both words in names, paths, descriptions or topics |
| `/"payment gateway"` | Exact phrase |
| `/~pltfm` | Fuzzy match in the server path |
| `/instance:gitlab category:work` | Exact source and category names |
| `/provider:github local:false` | GitHub repositories without a verified local copy |
| `/branch:release !status:dirty` | Branch contains release and worktree has no changes |
| `/path:/work/ archived:false` | Assigned path contains /work/ and project is not archived |
| `:local status:no_upstream` | Open Local with a status filter |

Terms are case-insensitive and must all match. Double quotes keep spaces together. Prefix a term with `!` to exclude it. `local:` and `archived:` accept `true` or `false`. To find archived projects, first make them visible with `H` if necessary.

Supported `status:` values are `remote`, `checking`, `missing`, `queued`, `deleting`, `cloning`, `synced`, `fetching`, `pulling`, `error`, `stale`, `unavailable`, `archived`, `no_upstream`, `detached`, `dirty`, `outdated`, `ahead`.

## Filtering repositories before a pull

Open `:outdated` to list local branches that are behind their upstream. Apply `/category:work !status:dirty` to restrict the list to repositories in the `work` category with no local changes. Select repositories with `Space` and press `p` to review the fast-forward pull. Results appear in **[4] Progress**.

## Command reference

| Command | View or action |
| --- | --- |
| `:projects` `:local` `:remote` | All visible projects, checkouts, or projects without a verified checkout |
| `:dirty` `:outdated` `:issues` | Changes, branches behind upstream, or problems such as failures, missing copies and diverged branches |
| `:uncategorized` `:hidden` `:selected` | Unassigned, manually hidden, or selected projects |
| `:gitlab` `:github` `:workspace` | Provider trees and assigned local paths |
| `:categories` | Manage categories. Use `:category work` to open one |
| `:instances` `:queue` `:notifications` `:logs` | Source status, job queue, notifications and logs |
| `:settings` `:columns` `:help` | Interface preferences, column order and searchable shortcuts |
| `:q` `:quit` | Exit GitMate |

A project view accepts a filter after its name. For example, `:projects provider:gitlab status:stale` replaces the current query. Switching tabs keeps the filter. From the catalog, `Esc` clears an existing selection first, then the active filter. `:selected` without arguments clears the filter to help review your selection.

[Custom aliases](appearance.md) · [Keyboard shortcuts](keyboard-shortcuts.md)
