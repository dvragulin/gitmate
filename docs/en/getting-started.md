# Getting started

[Gitmate](../../README.md) · **English** · [Русский](../ru/getting-started.md)

## Build and initialize

The build requires Git, Make and Go 1.23 or later. For an existing checkout, run the last two commands from the repository root.

```sh
git clone https://github.com/dvragulin/gitmate.git
cd gitmate
make build
./bin/gitmate init
```

`init` prints the configuration directory. The default is `~/.config/gitmate`. If `XDG_CONFIG_HOME` is set, Gitmate uses `$XDG_CONFIG_HOME/gitmate`. The compiled executable is `bin/gitmate`. To install it in your Go binary directory, run `go install ./cmd/gitmate`.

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

Set each token in the environment of the shell that launches Gitmate. The YAML contains the variable **name**. For a one-session prompt in Bash or Zsh, run `read -rs GITMATE_GITHUB_TOKEN`, paste the token, press Enter, then run `export GITMATE_GITHUB_TOKEN`. Repeat with `GITMATE_GITLAB_TOKEN` if needed.

Discovery uses the API tokens. Clone, Fetch and Pull use the system Git credentials. With `ssh`, load the appropriate key into your agent. With `https`, configure a Git credential helper that works without an interactive prompt.

## Initial catalog refresh

```sh
./bin/gitmate check-config
./bin/gitmate
```

`check-config` checks the local configuration. Press `r` in the catalog to check API access and refresh the projects. Panel **[2]** shows each source. An empty catalog on a fresh install is expected until the first successful discovery.

## Cloning a repository

1. Press `/`, type part of a name and press `Enter`. Select a repository with `Space`. The cursor may move to the next row. Check the selection count.
2. Press `c`. If the project has no assignment, choose a category and press `Enter`.
3. Keep the full path or choose a prefix to remove with `↑` and `↓`. Press `]` to inspect the destination, then `[` to return.
4. Review the paths and confirm. Follow the job in **[4] Progress**.
5. Click **Local** or type `:local` and press `Enter`. Focus the checkout and press `e` to open it in your editor.

[Workspace and paths](workspace.md) · [Keyboard shortcuts](keyboard-shortcuts.md) · [Troubleshooting](troubleshooting.md)
