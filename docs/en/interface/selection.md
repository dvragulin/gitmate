[GitMate](../../../README.md) / [Documentation](../README.md) / [Interface](../README.md#interface)

# Select repositories

Moving the cursor updates **[3] Project**. Press `Space` to mark the current row for an operation. The cursor stays in place. Press `Space` again to remove the mark.

## Select more than one checkout

- Click a row, then `Shift+Click` another row to select a range.
- Press `V`, move to the other end of a range and press `V` again.
- Press `Ctrl+A` to select matches or `i` to invert the selection.
- On a folder, press `Alt+Space` to clear the selection underneath it.

## Group operations

Filter first, then press `Space` on a folder. Matching descendants are selected even when folded. Selection can include projects outside the current view. Use `:selected` to check the targets and `a C` to clear the selection. For other batch actions such as Fetch, switch between **Summary**, **Preview** and **Conflicts** with `[` and `]`. Check skipped projects before confirming.

![Select examples and sdk in Local, then inspect both in the Selected view](../../../.media/demos/selection.gif)

## After submission

Check **[4] Progress** for results. GitMate clears submitted targets from the selection. Clone and Move keep blocked or skipped rows selected so you can correct their paths. Check `:selected` before starting another operation.

[Open Actions](actions.md) · [Review a batch clone](../guides/clone-repositories.md)
