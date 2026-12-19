# Development

[GitMate](../../README.md) · **English** · [Русский](../ru/development.md)

Run `bash scripts/check-publication.sh` with Python 3 and [Gitleaks](https://github.com/gitleaks/gitleaks) 8.30.1. The checks cover the working tree and history reachable from HEAD. CI hides matching data. Use `python3 scripts/check-paths.py --history` locally for locations and blob IDs. Review images separately. Use `gitmate demo` for screenshots.

## Build and test

Use Git, Make, Go 1.26.0 or later and a C compiler for the race detector. Run commands from the repository root.

```sh
make build
./bin/gitmate --version
go test ./internal/tui ./internal/config
make check
```

`make build` writes `bin/gitmate` with CGO disabled and embeds the output of `git describe --tags --always --dirty` when available. `make check` runs formatting, vet, tests, race tests and the build. Formatting can change Go files. Review `git diff` afterwards.

## GitHub releases

[CI](../../.github/workflows/ci.yml) runs on pull requests, pushes to `master` and `main`, and manual runs. The runner uses the Go version in [.go-version](../../.go-version). CI checks formatting, modules, lint, both UI languages, tests with the race detector, history and documentation. Pull requests check local links and anchors. Trusted pushes also check external links. Documentation-only changes skip Go and packaging jobs.

Full runs upload a seven-day snapshot artifact named `gitmate`. CI installs the generated cask on Linux from the built archives using a temporary local tap. The published cask points to GitHub Releases. Each platform binary has a separate SPDX JSON software bill of materials (SBOM).

To publish a stable release, tag a commit already in `master`. Replace the example version.

```sh
git tag -a v1.2.3 -m "GitMate 1.2.3"
git push origin v1.2.3
```

[Release](../../.github/workflows/release.yml) validates the tag, runs CI again and publishes the verified artifact. Only the release publication and tap update jobs have write access. GitHub generates release notes from merged pull requests and [label categories](../../.github/release.yml). A retry can complete a draft owned by GitHub Actions. Published releases and manually created drafts are left unchanged. Download all assets into one directory and run `shasum -a 256 -c checksums.txt`.

### Homebrew tap

GitMate is its own tap. See [installation and upgrades](getting-started.md). After the release is public, the [tap update job](../../.github/workflows/release.yml) checks out `master`, downloads the published `gitmate.rb` and `checksums.txt`, verifies the SHA-256 checksum and version, and commits only `Casks/gitmate.rb`. The first stable release creates the file. Snapshots never update the tap.

The built-in `GITHUB_TOKEN` needs permission to push to `master`. If branch rules block the push, use a pull request to add the verified cask from the published release. A failed tap update leaves the GitHub release intact. Retry the failed job once the issue is resolved. An identical cask or an older release will not create a commit.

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

## Follow-up work

- Add tags for grouping projects independently of filesystem layout.
- Revisit automatic workspace selection and clone placement after testing multiple checkouts.
- Refine management of standalone repositories and manual linking to remote projects.
