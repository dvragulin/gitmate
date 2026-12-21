[GitMate](../../../README.md) / [Documentation](../README.md) / [Development](../README.md#development) · [Русский](../../ru/development.md)

# Application architecture

The CLI loads a configuration, takes the data directory lock and opens the application. The TUI consumes snapshots. Workspace assignments and provider metadata have independent lifetimes.

## Project structure

| Location | Responsibility |
| --- | --- |
| [cmd/gitmate](../../../cmd/gitmate) | CLI entry point, initialization and configuration checks |
| [internal/tui](../../../internal/tui) | Bubble Tea input handling, Lip Gloss rendering, themes and translations |
| [internal/app](../../../internal/app) | Snapshots for the UI, background refreshes and repository operations |
| [internal/discovery](../../../internal/discovery) | GitLab and GitHub API clients |
| [internal/domain](../../../internal/domain) and [internal/storage](../../../internal/storage) | Shared types, SQLite catalog and job records |
| [internal/workspace](../../../internal/workspace) | Path planning, assignments and recovery journals |
| [internal/git](../../../internal/git) and [internal/scheduler](../../../internal/scheduler) | Git subprocesses, worker pools, cancellation and job ordering |
| [internal/config](../../../internal/config), [internal/tools](../../../internal/tools) and [internal/logging](../../../internal/logging) | Settings, external programs and logs |
| [themes](../../../themes) | Embedded YAML palettes |

## Follow a local deletion

The TUI requests a review. The application queues a workspace job for each confirmed target. The workspace verifies the checkout, journals the operation and removes its directory. The store clears the cached checkout state. The next snapshot combines the remaining assignments with the server catalog.

Scanned checkouts have independent local IDs. The last matching checkout can disappear while its server project remains. [Deletion tests](../../../internal/app/delete_test.go) cover this transition.

[Build and test](testing.md) · [Publish a release](releasing.md)
