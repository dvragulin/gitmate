[GitMate](../../../README.md) / [Documentation](../README.md) / [Interface](../README.md#interface)

# Use Actions and Progress

Select the repositories you intend to change. Press `a` to open **Actions**. An action showing `2/3` can run on two of the three selected rows. Check the skipped item before submitting a batch.

In `a`, press `/` to filter actions by name. `Esc` clears the filter, then closes the dialog. Click a row to move the cursor and press `Enter` to choose the action. A fraction shows how many selected repositories are eligible.

![Actions available for two selected checkouts](../../../.media/screenshots/actions.png)

## Choose the right context

| Goal | Keys | Target |
| --- | --- | --- |
| Open a repository page | `b` | Focused project |
| Move a checkout | `m` | Selected rows |
| Return to the default branch | `a m` | Selected local copies |
| Review a combined update | `a s` | Selected local copies |
| Change an upstream | `a u` | Selected local branches |

## Inspect a result

Press `4`, focus an operation and press `Enter`. Active jobs appear first. Use `x` to request cancellation or `r` to retry a supported operation. A cancellation does not roll back jobs that have already finished. Open `:queue` for the full queue and `:logs` for diagnostics.

[All shortcuts](../reference/keyboard-shortcuts.md) · [Resolve update failures](../troubleshooting/synchronization.md)
