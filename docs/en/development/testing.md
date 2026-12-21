[GitMate](../../../README.md) / [Documentation](../README.md) / [Development](../README.md#development)

# Build and test GitMate

## Build and test

Use Git, Make, Go 1.26.0 or later and a C compiler for the race detector. Run commands from the repository root.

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

## Check the documentation

Run the following from the repository root after building the CLI. The checker uses an isolated configuration directory for the examples.

```sh
python3 scripts/ci/check-docs.py ./bin/gitmate
```

The documentation job checks the table of contents, page structure and local links on every pull request. The test job runs the configuration examples through the CLI during full builds. Review diagrams and media separately.

## Review a change

Use local HTTP test servers and temporary Git repositories for integration tests. For UI changes, check both languages, narrow terminals and shortcuts in each affected panel. Review the [keyboard reference](../reference/keyboard-shortcuts.md) and related guides.

Run `bash scripts/check-publication.sh` with Python 3 and [Gitleaks](https://github.com/gitleaks/gitleaks) 8.30.1. The checks cover the working tree and history reachable from HEAD. CI hides matching data. Use `python3 scripts/check-paths.py --history` locally for locations and blob IDs. Review images separately. Use `gitmate demo` for screenshots.
