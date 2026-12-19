# Getting started

[GitMate](../../README.md) · **English** · [Русский](../ru/getting-started.md)

## Install with Homebrew

The GitMate repository doubles as a Homebrew tap. Use its explicit URL because the repository is named `gitmate`. This installs the release binary for macOS or Linux on arm64 or amd64. No Go toolchain is required. Until [Casks](../../Casks) contains `gitmate.rb`, use the source build below.

```sh
brew tap dvragulin/gitmate https://github.com/dvragulin/gitmate.git
brew install --cask dvragulin/gitmate/gitmate
gitmate --version
```

To update GitMate after a new release, run

```sh
brew update
brew upgrade --cask dvragulin/gitmate/gitmate
```

To remove the cask and disconnect this tap, run

```sh
brew uninstall --cask dvragulin/gitmate/gitmate
brew untap dvragulin/gitmate
```

## Build from source

Install Git, Make and Go 1.23 or later. If you have an existing checkout, run only the last two commands from its root.

```sh
git clone https://github.com/dvragulin/gitmate.git
cd gitmate
make build
export PATH="$PWD/bin:$PATH"
```

The path change lasts for this terminal session. To install into your Go binary directory, run `go install ./cmd/gitmate`.

## Initialize GitMate

```sh
gitmate init
```

`init` prints the configuration directory. The default is `~/.config/gitmate`. If `XDG_CONFIG_HOME` is set, GitMate uses `$XDG_CONFIG_HOME/gitmate`.

## Connect a source

Open `config.yaml` in the directory printed by `init`. The following example defines one GitLab source and one GitHub source. Keep only the providers you use and replace the example GitLab URL. If you have existing assignments, keep their category and source names.

```yaml
version: 1
workspace:
  root: ~/GIT
  categories: [work, personal]

gitlab:
  instances:
    - name: gitlab
      url: https://gitlab.example.com
      token_env: GITMATE_GITLAB_TOKEN
      clone_protocol: ssh

github:
  instances:
    - name: github
      token_env: GITMATE_GITHUB_TOKEN
      clone_protocol: ssh
```

Set each token in the environment of the shell that launches GitMate. The YAML contains the variable **name**. For a one-session prompt in Bash or Zsh, run `read -rs GITMATE_GITHUB_TOKEN`, paste the token, press Enter, then run `export GITMATE_GITHUB_TOKEN`. Repeat with `GITMATE_GITLAB_TOKEN` if needed.

Discovery uses the API tokens. Clone, Fetch and Pull use the system Git credentials. With `ssh`, load the appropriate key into your agent. With `https`, configure a Git credential helper that works without an interactive prompt.

## Initial catalog refresh

```sh
gitmate check-config
gitmate
```

`check-config` checks the local configuration. Press `r` in the catalog to check API access and refresh the projects. Panel **[2]** shows each source. An empty catalog on a fresh install is expected until the first successful discovery.

## Cloning a repository

1. Press `/`, type part of a name and press `Enter`. Select a repository with `Space`. The cursor may move to the next row. Check the selection count.
2. Press `c`. If the project has no assignment, choose a category and press `Enter`.
3. Keep the full path or choose a prefix to remove with `↑` and `↓`. Press `]` to inspect the destination, then `[` to return.
4. Review the paths and confirm. Follow the job in **[4] Progress**.
5. Click **Local** or type `:local` and press `Enter`. Focus the checkout and press `e` to open it in your editor.

[Workspace and paths](workspace.md) · [Keyboard shortcuts](keyboard-shortcuts.md) · [Troubleshooting](troubleshooting.md)
