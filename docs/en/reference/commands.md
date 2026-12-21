[GitMate](../../../README.md) / [Documentation](../README.md) / [Reference](../README.md#reference)

# Commands inside GitMate

Press `:`, enter a command and press `Enter`. Use `Tab` for completion. Commands and filter names are the same in both interface languages.

| Command | View or action |
| --- | --- |
| `:projects` `:local` `:remote` | Main catalog including starred members, local checkouts, or projects without a verified checkout |
| [`:starred`](../guides/starred-repositories.md) | All visible starred projects. Clears the current query |
| `:starred github` `:starred gitlab` | Stars from a specific provider |
| `:starred local` `:starred remote` | Stars with or without a verified local copy |
| `:dirty` `:outdated` `:issues` | Changes, branches behind upstream, or problems such as failures, missing copies and diverged branches |
| `:unassigned` `:hidden` `:selected` | Unassigned, manually hidden, or selected projects |
| `:gitlab` `:github` `:workspace` | Provider trees and assigned local paths |
| `:workspaces` | Manage workspaces. Use `:workspace work` to open one |
| `:instances` `:queue` `:notifications` `:logs` | Source status, job queue, notifications and logs |
| `:settings` `:columns` `:help` | Interface preferences, column order and searchable shortcuts |
| `:q` `:quit` | Exit GitMate |

A project view accepts a filter after its name. For example, `:projects provider:gitlab status:stale` replaces the current query. Switching tabs keeps the filter. From the catalog, `Esc` clears an existing selection first, then the active filter. `:selected` without arguments clears the filter to help review your selection.

[Custom aliases](../configuration/keybindings.md) · [Keyboard shortcuts](keyboard-shortcuts.md) · [Filter fields](search-filters.md) · [Shell commands](cli.md)
