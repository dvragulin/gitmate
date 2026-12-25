[GitMate](../../../README.md) / [Documentation](../README.md) / [Reference](../README.md#reference)

# Command-line interface

Run these commands in a shell. The `gitmate` executable takes no repository path argument.

| Invocation | Result |
| --- | --- |
| `gitmate` | Open the configured catalog and start scheduled tasks |
| `gitmate <view> [--list \| --tree]` | Print a saved catalog view and exit |
| `gitmate demo [--language en\|ru]` | Open a read-only sample in English (default) or Russian |
| `gitmate init` | Initialize the application directory and print its location |
| `gitmate check-config` | Validate local configuration and print the configuration file path |
| `gitmate --version` | Show the build version |
| `gitmate --help` | List available options and commands |

`init` and `check-config` require access to the configuration lock. Close other GitMate sessions using that directory first. To use an independent configuration, set `XDG_CONFIG_HOME` to an absolute directory before launching any of these commands.

## Print a saved catalog view

Use the name of a catalog tab as a shell command. The default output is a sorted list with one entry per line and no header or colors. Use `--tree` (`-t`) for a directory tree. An empty view produces no output.

```sh
gitmate projects
gitmate local --tree
gitmate local --all --list > checkouts.txt
gitmate hidden -t
gitmate outdated | wc -l
```

By default, the commands respect manually hidden projects and the saved **Hide archived** setting. Use `--all` (`-a`) to include those entries within the requested view. For example, `gitmate local -a` prints every recorded checkout in the configured workspaces. The `hidden` command always shows manually hidden entries, including archived ones.

| Command | Entries |
| --- | --- |
| `gitmate projects` | Main catalog, including local-only projects. External projects added only through Starred stay outside this view |
| `gitmate local` | Absolute paths of checkouts recorded as present, grouped by workspace root in tree mode |
| `gitmate remote` | Entries without a checkout recorded as present |
| `gitmate starred` | Projects starred on GitLab or GitHub |
| `gitmate hidden` | Manually hidden projects and their matching checkouts |
| `gitmate outdated` | Local branches behind their upstream |
| `gitmate issues` | Repository or operation errors, missing managed checkouts and diverged branches |
| `gitmate dirty` | Checkouts with local changes |
| `gitmate unassigned` | Projects without a workspace assignment |
| `gitmate gitlab`, `gitmate github` | Projects from the specified provider |
| `gitmate workspace [name]` | Paths relative to the named workspace or all workspaces, including planned destinations |

Most views print `source/namespace/project`. If multiple checkouts share a name in the output, GitMate appends a tab and the absolute checkout path to distinguish them. The `local` view uses the actual checkout paths instead. The `workspace` view prefixes each relative path with its workspace name.

These commands read `catalog.db`, `config.yaml` and `assignments.yaml` and can run alongside the TUI. They use the last saved state and do not scan directories, fetch changes or call provider APIs. To update the results, [scan workspaces](../guides/discover-local-repositories.md) or refresh the catalog in GitMate. The current search and selection exist only in the running TUI.

[Commands inside GitMate](commands.md) · [Files and directories](files-and-directories.md)
