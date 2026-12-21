[GitMate](../../../README.md) / [Documentation](../README.md) / [Reference](../README.md#reference) · [Русский](../../ru/keyboard-shortcuts.md)

# Keyboard shortcuts

Press `?` for searchable help. Keys are case-sensitive. `a m` means press `a` and then `m`. Actions depend on the focused panel. [Command reference](commands.md) · [Configure shortcuts](../configuration/keybindings.md)

In `a`, press `/` to filter actions by name. `Esc` clears the filter, then closes the dialog. Click a row to move the cursor and press `Enter` to choose the action. A fraction shows how many selected repositories are eligible.

## Panels and navigation

| Key | Action |
| --- | --- |
| `1` / `2` / `3` / `4` | Focus catalog, status, project details or progress |
| `11` / `22` / `33` / `44` | Press a panel number twice to toggle full screen |
| `+` | Toggle zoom |
| `-` | Toggle the dashboard from the catalog or hide a focused lower panel |
| `0` | Reset panel layout |
| `[` / `]` | Switch tabs in the focused panel or dialog |
| `Tab` | Toggle Tree / List in the catalog |
| `v` / `5` | Toggle preview, focus preview |
| `j` / `k` | Move down or up. Arrow keys work too |
| `Ctrl+D` / `Ctrl+U` | Move half a page down or up |
| `PgDn` / `PgUp` | Move one page. Also `Ctrl+F` and `Ctrl+B` |
| `gg` / `G` | First or last row. Also `Home` and `End` |
| `zz` | Center the cursor in the catalog |
| `Enter` | Open details or toggle a folder |
| `←` / `→` | Fold or go to parent, expand or go to first child |
| `Backspace` | Go to parent folder |
| `Shift+←` / `Shift+→` | On a folder, fold or expand siblings under the same parent. Left goes up when all are folded. On a project, scroll its name |
| `z` / `Z` | Collapse or expand the entire tree |
| `s` / `S` | Choose sort field or reverse order |
| `Esc` | Close a dialog, leave a mode or return to the catalog |
| `q` / `Ctrl+C` | Quit from the main screen. `Ctrl+C` also works in prompts |

## Selection and mouse

| Key | Action |
| --- | --- |
| `Space` | Toggle a project or all matching projects under a folder, including folded descendants. The cursor stays on the row |
| `Click` | Select a row, fold a folder via its icon or switch a header tab |
| `Shift+Click` | Select a range from the previous click |
| `V` | Start a range, move, press again to keep it |
| `Ctrl+A` / `i` | Select all matching projects or invert selection |
| `Alt+Space` | Clear selection under the focused folder |
| `Esc` / `a C` | Clear selection in the catalog or via Actions |
| `h` | Hide selected rows. In `:hidden`, restore the selected rows |
| `H` | Toggle archived projects outside `:hidden` |
| `u` | Undo the last hide |
| `Drag` | Resize lower panels by their borders or columns by the header divider |

## Repository operations

| Key | Action |
| --- | --- |
| `r` | Refresh the server catalog and Starred from panel 1 |
| `m` | Assign a destination or [move selected checkouts](../guides/move-repositories.md) |
| `c` | [Clone selected projects](../guides/clone-repositories.md) and review paths |
| `F` | Fetch remote-tracking references from origin |
| `p` | Review and confirm a fast-forward Pull |
| `d` | Review permanent local deletion or forget a missing checkout |
| `a` / `Ctrl+K` | Open repository actions or search context actions |
| `a m` / `a b` | Return to the default branch or switch to another branch |
| `a u` | Configure the upstream branch |
| `a s` | Fetch and pull with fast-forward only |
| `a P` / `a D` | Prune stale origin refs or clean merged local branches |
| `a a` / `a h` | Choose a workspace or hide and restore projects |
| `a Y` / `a B` | Copy selected paths or open the focused project in the browser |
| `l` / `e` / `t` | Open Lazygit, editor or terminal for a local project |
| `o` / `b` / `y` | Open the file manager, open the browser or copy a path |

## Clone and Move

| Key | Action |
| --- | --- |
| `Tab` / `Shift+Tab` | Focus the next or previous section. During path input, cycle directory completions |
| `↑` / `↓`, `k` / `j` | Choose a workspace or path option, or inspect a preview row |
| `[` / `]` | Switch between Preview, Conflicts and Skipped |
| `e` | Edit the relative path for one project or parent directory for a batch |
| `K` | Toggle keeping assigned paths during Clone |
| `n` | Create and select a workspace |
| `r` | Check paths again |
| `←` / `→` | Switch between the action and Cancel when the buttons have focus |
| `Enter` | Apply an edit, advance to the next control or activate the focused button |
| `Esc` | Cancel an edit or close the window |

## Search, dialogs and settings

| Key | Action |
| --- | --- |
| `:` / `/` | Open commands or filter the catalog |
| `?` | Search shortcuts |
| `Tab` / `↑` / `↓` | Complete input or move through suggestions |
| `Ctrl+P` / `Ctrl+N` | Previous or next search |
| `Enter` / `Esc` | Apply or cancel input |
| `←` / `→` | Choose a button in a confirmation dialog |
| `y` / `n` | Confirm or cancel in Pull, delete and batch review dialogs |
| `Enter` | In `:workspaces` open the highlighted workspace |
| `n` / `e` / `d` | In `:workspaces` add, edit or detach a workspace. Files stay on disk |
| `s` / `D` | In `:workspaces` scan the selected workspace or make it the default |
| `Space` / `←` / `→` | Change a setting or toggle a column |
| `J` / `K` | Move a column down or up in `:columns` |
| `e` / `r` | In settings edit a custom launcher or reset options |
| `Ctrl+S` / `Esc` | Save settings or cancel edits |

## Progress and preview

| Key | Action |
| --- | --- |
| `4 Enter` | Show details for the focused operation |
| `4 x` / `4 r` | Cancel an active job or retry a supported operation |
| `x` | Cancel an active job in `:queue` |
| `5 [` / `5 ]` | Switch preview tabs. Scroll with `j` and `k` |
