<p align="center">
  <a href=".media/GitMate-F-terminal-light.png#gh-light-mode-only"><img src=".media/GitMate-F-terminal-light.png" alt="GitMate logo" width="700"></a>
  <a href=".media/GitMate-F-terminal-dark.png#gh-dark-mode-only"><img src=".media/GitMate-F-terminal-dark.png" alt="GitMate logo" width="700"></a>
</p>

# GitMate

[![CI](https://github.com/dvragulin/gitmate/actions/workflows/ci.yml/badge.svg)](https://github.com/dvragulin/gitmate/actions/workflows/ci.yml)
[Releases](https://github.com/dvragulin/gitmate/releases) · [Documentation](docs/en/README.md) · [Keyboard shortcuts](docs/en/reference/keyboard-shortcuts.md) · [MIT License](LICENSE)

## What is GitMate?

GitMate is a terminal interface for discovering, cloning, organizing and synchronizing Git repositories across GitLab, GitHub and local workspaces.

Browse projects by their server namespace or by their location on disk. Each local copy has its own branch and Git status. You can review changes across several repositories and run an operation on a selection.

![Switch between Tree and List, select two repositories, clone them from Actions, then hide and restore a project in GitMate](.media/demos/overview.gif)

[View a static screenshot](.media/GitMate-demo.png)

## Features

- Connect [GitLab](docs/en/guides/connect-gitlab.md) and [GitHub](docs/en/guides/connect-github.md) sources and browse [starred repositories](docs/en/guides/starred-repositories.md).
- [Find existing checkouts](docs/en/guides/discover-local-repositories.md) under one or more workspace roots.
- Preview paths and resolve conflicts before you [clone](docs/en/guides/clone-repositories.md) or [move](docs/en/guides/move-repositories.md) repositories.
- [Filter the catalog](docs/en/interface/search.md), [select a group](docs/en/interface/selection.md) and [update its branches](docs/en/guides/synchronize-repositories.md).
- Configure [background tasks](docs/en/configuration/background-tasks.md), [themes](docs/en/configuration/themes.md) and [external tools](docs/en/configuration/external-tools.md).

## Installation

### Homebrew

```sh
brew tap dvragulin/gitmate https://github.com/dvragulin/gitmate.git
brew install --cask dvragulin/gitmate/gitmate
```

### Linux

Download a Debian package, Arch Linux package or binary archive from [GitHub Releases](https://github.com/dvragulin/gitmate/releases). See [installation and upgrades](docs/en/getting-started/installation.md) for architectures, checksums and commands.

### Build from source

With Git, Make and Go 1.26.0 or later installed, run the following in a terminal.

```sh
git clone https://github.com/dvragulin/gitmate.git
cd gitmate
make build
export PATH="$PWD/bin:$PATH"
```

## Quick start

Explore a sample catalog without credentials or access to your repositories.

```sh
gitmate demo
```

Press `Tab` to switch between Tree and List, `/` to search, `?` for help and `q` to quit. Follow the [demo walkthrough](docs/en/getting-started/quickstart.md) or [open your own repositories](docs/en/getting-started/first-configuration.md).

## Documentation

[Documentation home](docs/en/README.md) · [Concepts](docs/en/concepts/overview.md) · [Interface](docs/en/interface/overview.md) · [Configuration](docs/en/configuration/overview.md) · [Troubleshooting](docs/en/troubleshooting/README.md)

The documentation on `master` follows development. Check `gitmate --version` and select the corresponding [tag](https://github.com/dvragulin/gitmate/tags) for release-specific instructions.

## Contributing

See [Contributing](CONTRIBUTING.md) for development and documentation checks. Please follow the [security reporting guidelines](SECURITY.md) for sensitive issues.

## License

GitMate is distributed under the [MIT License](LICENSE).

## Acknowledgements

Inspired by [Lazygit](https://github.com/jesseduffield/lazygit) and [K9s](https://github.com/derailed/k9s). ❤️
