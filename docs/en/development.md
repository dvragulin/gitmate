# Development

[Gitmate](../../README.md) · **English** · [Русский](../ru/development.md)

## Build and test

Use Git, Make, Go 1.23 or later and a C compiler for the race detector. Run commands from the repository root.

```sh
make build
./bin/gitmate --version
go test ./internal/tui ./internal/config
make check
```

`make build` writes `bin/gitmate` with CGO disabled and embeds the output of `git describe --tags --always --dirty` when available. `make check` runs formatting, vet, tests, race tests and the build. Formatting can change Go files. Review `git diff` afterwards.

## Isolated test configuration

```sh
(
  set -e
  temp="$(mktemp -d)"
  HOME="$(cd "$temp" && pwd -P)"
  export HOME
  export XDG_CONFIG_HOME="$HOME/.config"
  ./bin/gitmate init
  ./bin/gitmate check-config
)
```

The subshell isolates both the configuration directory and the default workspace (`~/GIT`). On macOS, `pwd -P` resolves symlinks in the temporary path. To run the UI in the same environment, add `./bin/gitmate` immediately before the closing parenthesis.

## Project structure

| Location | Responsibility |
| --- | --- |
| [cmd/gitmate](../../cmd/gitmate) | CLI entry point, initialization and configuration checks |
| [internal/tui](../../internal/tui) | Bubble Tea input handling, Lip Gloss rendering, themes and translations |
| [internal/app](../../internal/app) | Snapshots for the UI, background refreshes and repository operations |
| [internal/discovery](../../internal/discovery) | GitLab and GitHub API clients |
| [internal/domain](../../internal/domain) and [internal/storage](../../internal/storage) | Shared types, SQLite catalog and job records |
| [internal/workspace](../../internal/workspace) | Path planning, assignments and recovery journals |
| [internal/git](../../internal/git) and [internal/scheduler](../../internal/scheduler) | Git subprocesses, worker pools, cancellation and job ordering |
| [internal/config](../../internal/config), [internal/tools](../../internal/tools) and [internal/logging](../../internal/logging) | Settings, external programs and logs |
| [themes](../../themes) | Embedded YAML palettes |

Use local HTTP test servers and temporary Git repositories for integration tests. For UI changes, check both languages, narrow terminals and keyboard shortcuts in each affected panel. Keep [English](keyboard-shortcuts.md) and [Russian](../ru/keyboard-shortcuts.md) key references in sync.
