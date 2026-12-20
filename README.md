<p align="center">
  <a href=".media/GitMate-F-terminal-light.png#gh-light-mode-only"><img src=".media/GitMate-F-terminal-light.png" alt="GitMate logo" width="700"></a>
  <a href=".media/GitMate-F-terminal-dark.png#gh-dark-mode-only"><img src=".media/GitMate-F-terminal-dark.png" alt="GitMate logo" width="700"></a>
</p>

**English** · [Русский](README.ru.md)

A TUI for discovering, cloning, organizing and synchronizing Git repositories across GitLab and GitHub.

[Get started](docs/en/getting-started.md) · [Keyboard shortcuts](docs/en/keyboard-shortcuts.md) · [Configuration](docs/en/configuration.md) · [MIT License](LICENSE)

## What is GitMate?

GitMate lists repositories from local directories, GitLab instances and GitHub accounts in one catalog. Each local checkout has its own path, branch and Git status. You can select one or more repositories to clone, fetch or pull.

![Project tree and operations in the GitMate demo](.media/GitMate-demo.png)

Run `gitmate demo` to explore a sample catalog. The demo uses synthetic projects, requires no tokens and runs no Git operations. It does not open your workspace or configuration. Press `q` to exit.

The **Projects** tab shows the hierarchy on the server. The **Local** tab shows the directory structure on disk. In this example, the repository is in the `work` workspace and the `acme/platform` prefix is omitted from its local path.

```text
Projects     gitlab/acme/platform/services/billing
Local        ~/GIT/work/services/billing
```

A [workspace](docs/en/workspace.md) is a directory that contains repositories. GitMate scans only the workspaces you configure. If several checkouts of the same project appear together, **Projects** shows their paths next to the name. Use `:hidden` to find and restore hidden checkouts.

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

Install Git, Make and Go 1.26.0 or later. Run the following in a terminal. The last line adds the compiled binary to your current shell's path.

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

1. In the directory printed by `init`, open `config.yaml`. Set `workspaces` to the folders that contain your repositories. The default is `~/GIT`. See the [example with several workspaces](examples/workspaces.yaml).
2. Run `gitmate check-config`, then `gitmate`. Open `:local` to see your existing checkouts. Local scanning works without API tokens.
3. To browse remote projects, [configure GitLab or GitHub](docs/en/getting-started.md#connect-a-source), restart GitMate and press `r` in **[1]**. A new source waits 15 minutes by default before its first automatic refresh.
4. Press `/`, enter a project name and press `Enter`. Select it with `Space`, press `c` and review the destination before confirming the clone.

On the main screen, `?` opens the keyboard reference, `:` opens the command list and `q` exits GitMate. To change the interface language, open `:settings`, select **Language** and save with `Ctrl+S`.

[Clone and Move](docs/en/workspace.md#moving-checkouts) show the workspace, path options and destination tree in one window. Use `e` to enter a custom path. For a batch, review conflicts and skipped projects before starting.

Open [★ Starred](docs/en/starred.md) with `:starred` to browse repositories you starred on GitHub and GitLab, including projects outside your organizations. They are excluded from **Projects**. Local copies remain in **Local**.

## Documentation

| Guide | Contents |
| --- | --- |
| [Getting started](docs/en/getting-started.md) | Installation, upgrades, source setup and the first clone |
| [Keyboard shortcuts](docs/en/keyboard-shortcuts.md) | Panel navigation, selection and the Actions menu |
| [Workspaces](docs/en/workspace.md) | Local scans, multiple checkouts, moves, hiding and deletion |
| [Search and commands](docs/en/search.md) | Query syntax, filters and command reference |
| [Starred](docs/en/starred.md) | GitHub and GitLab stars, token permissions, filters and refresh settings |
| [Synchronization](docs/en/synchronization.md) | Discovery, Fetch, Pull, branch tracking and status indicators |
| [Configuration](docs/en/configuration.md) | Sources, schedules, external tools and local files |
| [Appearance](docs/en/appearance.md) | Themes, colors, columns and keyboard shortcuts |
| [Troubleshooting](docs/en/troubleshooting.md) | Missing projects, authentication errors and interrupted operations |
| [Development](docs/en/development.md) | Architecture, tests and build checks |
