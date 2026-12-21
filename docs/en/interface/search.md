[GitMate](../../../README.md) / [Documentation](../README.md) / [Interface](../README.md#interface) · [Русский](../../ru/search.md)

# Search the catalog

Press `:` to open commands or `/` to filter the current view. Use `Tab` to complete input and `↑` or `↓` to choose a suggestion. `Enter` applies it and `Esc` cancels. In search, `Ctrl+P` and `Ctrl+N` move through previous queries.

Prefix a term with `~` to match paths with the built-in [fzf](https://github.com/junegunn/fzf) algorithm. For example, `/~pltfm` matches `platform`. List view ranks all results by score. Tree view ranks projects within each folder. No separate fzf executable is required.

## Combine a view and a filter

Open `:local`, then type `/workspace:work !status:dirty`. The same query fits on one command line as `:local workspace:work !status:dirty`. Switching tabs carries the filter with you. Press `Esc` to clear the current selection, then again to remove the filter.

## Find a specific checkout

Use `workspace:work` to match a workspace name or `path:` to match part of a local path. For example, `:projects workspace:work path:/cicd/deploy` still finds the copy when its path is omitted from the row. Check **[3] Project** for the full path.

To restore that copy, open `:hidden path:/cicd/deploy`, select it with `Space` and press `h`. Other hidden copies stay hidden. See [Workspaces](../guides/manage-workspaces.md).

## Filtering repositories before a pull

Open `:outdated` to list local branches that are behind their upstream. Apply `/workspace:work !status:dirty` to restrict the list to repositories in the `work` workspace with no local changes. Select repositories with `Space` and press `p` to review the fast-forward pull. Results appear in **[4] Progress**.

[Filter fields and examples](../reference/search-filters.md) · [Command reference](../reference/commands.md)
