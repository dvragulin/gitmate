# Development

[GitMate](../../README.md) · **English** · [Русский](../ru/development.md)

Before publishing, run `bash scripts/check-publication.sh` with Python 3 and [Gitleaks](https://github.com/gitleaks/gitleaks) 8.30.1 installed. CI reports only the failing check. Run `python3 scripts/check-paths.py` locally for file and line numbers. These checks cover the current files. Review Git history and images separately. Use `gitmate demo` for screenshots.

## Build and test

Use Git, Make, Go 1.23 or later and a C compiler for the race detector. Run commands from the repository root.

```sh
make build
./bin/gitmate --version
go test ./internal/tui ./internal/config
make check
```

`make build` writes `bin/gitmate` with CGO disabled and embeds the output of `git describe --tags --always --dirty` when available. `make check` runs formatting, vet, tests, race tests and the build. Formatting can change Go files. Review `git diff` afterwards.

## GitHub releases

[CI and release](../../.github/workflows/ci.yml) runs on pull requests, pushes to `master` or `main`, and manual runs from the Actions tab. These runs test the code and upload the `gitmate` artifact for seven days. Snapshot builds use `0.0.0-dev.<commit>`. The Homebrew cask needs published release URLs, so use a binary archive to try a snapshot.

To publish, push a new stable tag on the tested commit. Replace the example version with the intended release version.

```sh
git tag -a v1.2.3 -m "GitMate 1.2.3"
git push origin v1.2.3
```

Only a tag push matching `vMAJOR.MINOR.PATCH` publishes a GitHub Release. The publish job uses the built-in `GITHUB_TOKEN` with `contents: write`. No personal token or external tap is required. [GoReleaser](../../.goreleaser.yaml) builds macOS and Linux archives for amd64 and arm64, Debian and Arch Linux packages, a Homebrew cask and a source archive. Verify downloads with `shasum -a 256 -c checksums.txt` in the directory containing all assets.

For Homebrew, download `gitmate.rb` from the release, create a local tap once and copy the cask into it.

```sh
brew tap-new --no-git local/gitmate
casks="$(brew --repository local/gitmate)/Casks"
mkdir -p "$casks"
cp gitmate.rb "$casks/"
brew install --cask local/gitmate/gitmate
```

For later releases, replace the cask and run `brew upgrade --cask local/gitmate/gitmate`. This workflow publishes files only to GitHub Releases. It does not update Homebrew’s public catalog, an APT repository or the AUR.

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
