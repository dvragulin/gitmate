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

Install Git, Make and Go 1.26.0 or later. If you have an existing checkout, run only the last two commands from its root.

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

## Open existing repositories

For local use, set `workspaces` in `config.yaml` to the directories containing your checkouts. The initial configuration scans `~/GIT`. For a checkout at `~/code/team/api`, use `~/code` or `~/code/team` as the workspace. The scanner starts below the workspace root.

```yaml
version: 1
workspaces:
  - name: work
    path: ~/code
    default: true
```

Run `gitmate check-config`, start `gitmate` and open `:local`. If you add a checkout while GitMate is running, open `:workspaces`, highlight its workspace and press `s`. See [Workspaces](workspace.md) for multiple copies and path changes.

## Connect a source

Quit GitMate before editing `config.yaml`. The example below includes two workspaces and both providers. Keep your own workspace paths, add only the providers you use and replace the example GitLab URL.

```yaml
version: 1
workspaces:
  - name: work
    path: ~/GIT/work
    default: true
  - name: personal
    path: ~/GIT/personal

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

Discovery and [Starred](starred.md) use the API tokens. For Starred, give a fine-grained GitHub token the **Starring** user permission with read access. Clone, Fetch and Pull use the system Git credentials. With `ssh`, load the appropriate key into your agent. With `https`, configure a Git credential helper that works without an interactive prompt.

## Initial catalog refresh

```sh
gitmate check-config
gitmate
```

`check-config` checks the local configuration. Press `r` in the catalog to check API access and refresh the projects. Panel **[2]** shows each source. Remote projects appear after the first successful refresh. GitMate links existing checkouts to projects by matching their `origin` URLs.

## Cloning a repository

1. Press `/`, type part of a name and press `Enter`. Select a repository with `Space`. The cursor stays on that row.
2. Press `c`. If several workspaces are configured, select one with `↑` or `↓` and press `Enter`.
3. Choose a path layout or press `e` to enter a relative path. The destination tree updates as you make changes. Use `Tab` to move between sections.
4. Check the destination. Press `Enter` on the **Clone** button or click it. Follow the job in **[4] Progress**.
5. Click **Local** or type `:local` and press `Enter`. Focus the checkout and press `e` to open it in your editor.

[Workspace and paths](workspace.md) · [Keyboard shortcuts](keyboard-shortcuts.md) · [Troubleshooting](troubleshooting.md)
