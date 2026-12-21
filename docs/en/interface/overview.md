[GitMate](../../../README.md) / [Documentation](../README.md) / [Interface](../README.md#interface)

# Read the interface

Use the number in a panel title to focus that panel. The catalog occupies the upper area. The dashboard below it describes the sources, the focused row and current jobs.

![Sample catalog and dashboard](../../../.media/screenshots/catalog.png)

| Panel | What to inspect | Try this |
| --- | --- | --- |
| **[1] Projects** | Current view, search results and checkout state | Use `[` or `]` to change views. `Tab` switches Tree and List |
| **[2] Status** | Source health, workspace root and scan or discovery progress | Compare source rows after `r` in **[1]** |
| **[3] Project** | Server path, branch, workspace and local path for the focused row | Check the local path before operating on a duplicate |
| **[4] Progress** | Active operations followed by recent results | Focus a job and press `Enter` for details |
| **[5] Preview** | Overview and local repository information | Press `v` to open it and `5` to focus it |

The command field shows the current view or your input. Use `:` for [commands](../reference/commands.md) and `/` for [search](search.md). The bottom line lists shortcuts for the current context. Press `?` for the full list.

## Small terminals

Press a panel number twice to expand it. Press `0` to reset the layout. Use `:columns` to remove columns you rarely inspect. If a tab label disappears, type its command, for example `:starred`.

[Move around the tree](navigation.md) · [Read Git indicators](../reference/states-and-indicators.md)
