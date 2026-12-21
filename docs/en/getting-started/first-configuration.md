[GitMate](../../../README.md) / [Documentation](../README.md) / [Getting Started](../README.md#getting-started)

# Open your own repositories

Start with a directory that contains Git repositories. GitLab and GitHub connections are optional.

## Initialize GitMate

```sh
gitmate init
```

`init` prints the configuration directory. The default is `~/.config/gitmate`. If `XDG_CONFIG_HOME` is set, GitMate uses `$XDG_CONFIG_HOME/gitmate`.

## Open existing repositories

For local use, set `workspaces` in `config.yaml` to the directories containing your checkouts. The initial configuration scans `~/GIT`. For a checkout at `~/GIT/work/team/api`, use `~/GIT/work` or `~/GIT/work/team` as the workspace. The scanner starts below the workspace root.

```yaml
version: 1
workspaces:
  - name: work
    path: ~/GIT/work
    default: true
```

Run `gitmate check-config`, start `gitmate` and open `:local`. If you add a checkout while GitMate is running, open `:workspaces`, highlight its workspace and press `s`. See [Workspaces](../guides/manage-workspaces.md) for multiple copies and path changes.

## Connect a source

Choose [GitLab](../guides/connect-gitlab.md) or [GitHub](../guides/connect-github.md). Both can use the same workspace. Add the provider section to the existing file and export its token before starting GitMate.

## Initial catalog refresh

```sh
gitmate check-config
gitmate
```

`check-config` checks the local configuration. Press `r` in the catalog to check API access and refresh the projects. Panel **[2]** shows each source. Remote projects appear after the first successful refresh. GitMate links existing checkouts to projects by matching their `origin` URLs.

When the same project already exists on disk, inspect **[3] Project** to verify its path. Otherwise [clone a repository](../guides/clone-repositories.md).
