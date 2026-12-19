<p align="center">
  <a href=".media/GitMate-F-terminal-light.png#gh-light-mode-only"><img src=".media/GitMate-F-terminal-light.png" alt="GitMate logo" width="700"></a>
  <a href=".media/GitMate-F-terminal-dark.png#gh-dark-mode-only"><img src=".media/GitMate-F-terminal-dark.png" alt="GitMate logo" width="700"></a>
</p>

**English** · [Русский](README.ru.md)

A TUI for discovering, cloning, organizing and synchronizing Git repositories across GitLab and GitHub.

[Get started](docs/en/getting-started.md) · [Keyboard shortcuts](docs/en/keyboard-shortcuts.md) · [Configuration](docs/en/configuration.md) · [MIT License](LICENSE)

## What is GitMate?

GitMate combines projects from multiple GitLab instances and GitHub accounts in a single catalog. The catalog lists each project’s source and shows the path, current branch and Git status of its local copy. Operations such as Clone, Fetch and Pull can run on one or more selected repositories.

![Project tree and operations in the GitMate demo](.media/GitMate-demo.png)

Run `gitmate demo` to explore a sample catalog. The demo uses synthetic projects, requires no tokens and runs no Git operations. It does not open your workspace or configuration. Press `q` to exit.

The **Projects** tab shows the hierarchy on the server. The **Local** tab shows the directory structure on disk. In this example, the repository is assigned to the `work` category and the `acme/platform` prefix is omitted from its local path.

```text
Projects     gitlab/acme/platform/services/billing
Local        ~/GIT/work/services/billing
```

Inspired by [Lazygit](https://github.com/jesseduffield/lazygit) and [K9s](https://github.com/derailed/k9s). ❤️

## Installation

### Homebrew

GitMate uses this repository as its tap. On macOS or Linux, add the tap once using the full Git URL. The cask is available after the first stable release. If [Casks](Casks) has no `gitmate.rb` yet, use the source build below.

```sh
brew tap dvragulin/gitmate https://github.com/dvragulin/gitmate.git
brew install --cask dvragulin/gitmate/gitmate
gitmate --version
```

To upgrade an existing installation, run `brew update` followed by `brew upgrade --cask dvragulin/gitmate/gitmate`.

### Build from source

Install Git, Make and Go 1.23 or later. Run the following in a terminal. The last line adds the compiled binary to your current shell's path.

```sh
git clone https://github.com/dvragulin/gitmate.git
cd gitmate
make build
export PATH="$PWD/bin:$PATH"
```

## Quick start

```sh
gitmate init
```

1. Open `config.yaml` in the directory listed by `init`. Configure a [GitLab or GitHub source](docs/en/getting-started.md) and export the environment variable specified in `token_env`.
2. Run `gitmate check-config` to validate the configuration, then start GitMate with `gitmate`.
3. Press `r` to refresh the catalog. At startup, GitMate displays cached data. GitMate refreshes overdue sources in the background. New sources wait 15 minutes by default.
4. Press `/`, enter a project name and press `Enter`. Select the repository with `Space`, press `c` and verify the destination before confirming the clone.

On the main screen, `?` opens the keyboard reference, `:` opens the command list and `q` exits GitMate. To change the interface language, open `:settings`, select **Language** and save with `Ctrl+S`.

## Documentation

| Guide | Contents |
| --- | --- |
| [Getting started](docs/en/getting-started.md) | Installation, upgrades, source setup and the first clone |
| [Keyboard shortcuts](docs/en/keyboard-shortcuts.md) | Panel navigation, selection and the Actions menu |
| [Workspace](docs/en/workspace.md) | Categories, path previews, moves and local deletion |
| [Search and commands](docs/en/search.md) | Query syntax, filters and command reference |
| [Synchronization](docs/en/synchronization.md) | Discovery, Fetch, Pull, branch tracking and status indicators |
| [Configuration](docs/en/configuration.md) | Sources, schedules, external tools and local files |
| [Appearance](docs/en/appearance.md) | Themes, colors, columns and keyboard shortcuts |
| [Troubleshooting](docs/en/troubleshooting.md) | Missing projects, authentication errors and interrupted operations |
| [Development](docs/en/development.md) | Architecture, tests and build checks |
