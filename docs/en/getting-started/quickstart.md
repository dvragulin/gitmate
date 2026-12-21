[GitMate](../../../README.md) / [Documentation](../README.md) / [Getting Started](../README.md#getting-started)

# Explore the demo

Run `gitmate demo` in a terminal. The demo uses a read-only catalog in memory. It does not read your configuration, scan workspaces or contact a provider. The jobs shown in Progress are examples.

![Switch to List, open Outdated and filter for catalog](../../../.media/demos/navigation.gif)

## Find a checkout that needs an update

1. Press `Tab` to switch from Tree to List.
2. Type `:outdated` and press `Enter`. Look for `catalog` and `dashboard`. Both are three commits behind their upstream.
3. Type `/catalog` and press `Enter`. Focus the row and compare the server path with **Local path** in **[3] Project**.
4. Press `Space` to mark the row. Type `:selected` and press `Enter`. The selection remains visible after the search clears.

## Read the result of an operation

Press `4` to focus Progress. Move to the failed Fetch and press `Enter`. The example timeout belongs to that operation. Press `Esc` to close the details and `1` to return to the catalog.

Open `:starred` to find `metrics`, `playground` and `templates`. Return to `:projects`. The demo includes `metrics` and `templates` in the regular catalog. Only the star query found `playground`, so it stays outside **Projects**. Press `?` to search the shortcuts for the current interface. Close help and press `q` to quit.

**Next** · [Open your own repositories](first-configuration.md) · [Understand the panels](../interface/overview.md)
