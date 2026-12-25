[GitMate](../../README.md)

# GitMate documentation

GitMate manages repositories across directories, GitLab and GitHub. Start with the task you want to complete.

| I want to… | Start here |
| --- | --- |
| Explore without connecting an account | [Install GitMate](getting-started/installation.md) → [Try the demo](getting-started/quickstart.md) |
| Organize repositories already on disk | [Configure a root](getting-started/first-configuration.md) → [Scan it](guides/discover-local-repositories.md) |
| List repositories in the shell or export checkout paths | [Query the saved catalog with the CLI](reference/cli.md#print-a-saved-catalog-view) |
| Work with remote projects | [Connect GitLab](guides/connect-gitlab.md) or [GitHub](guides/connect-github.md) → [Clone projects](guides/clone-repositories.md) |
| Understand a branch or failed job | [Read the indicators](reference/states-and-indicators.md) → [Troubleshoot](troubleshooting/README.md) |
| Look up a control | [Keyboard](reference/keyboard-shortcuts.md) · [Commands](reference/commands.md) · [Filters](reference/search-filters.md) · [Glossary](glossary.md) |

**Version** · These pages describe the checked-out revision. Run `gitmate --version` and choose the matching [tag](https://github.com/dvragulin/gitmate/tags) to read about a specific release.

## Getting Started

- [Install and upgrade GitMate](getting-started/installation.md)
- [Explore the demo](getting-started/quickstart.md)
- [Open your own repositories](getting-started/first-configuration.md)

## Concepts

- [How GitMate builds the catalog](concepts/overview.md)
- [Projects, checkouts and workspaces](concepts/projects-and-checkouts.md)
- [Sources and discovery](concepts/discovery.md)
- [Background tasks and synchronization](concepts/synchronization.md)

## Interface

- [Read the interface](interface/overview.md)
- [Navigate the catalog](interface/navigation.md)
- [Choose a catalog view](interface/views.md)
- [Select repositories](interface/selection.md)
- [Search the catalog](interface/search.md)
- [Use Actions and Progress](interface/actions.md)
- [Preview a repository](interface/preview.md)

## Guides

- [Connect GitLab](guides/connect-gitlab.md)
- [Connect GitHub](guides/connect-github.md)
- [Manage workspaces](guides/manage-workspaces.md)
- [Find existing repositories](guides/discover-local-repositories.md)
- [Clone repositories](guides/clone-repositories.md)
- [Move repositories between workspaces](guides/move-repositories.md)
- [Fetch and pull updates](guides/synchronize-repositories.md)
- [Manage branches and upstreams](guides/manage-branches.md)
- [Browse starred repositories](guides/starred-repositories.md)
- [Hide and restore repositories](guides/hide-repositories.md)
- [Delete a local checkout](guides/delete-repositories.md)

## Configuration

- [Configure GitMate](configuration/overview.md)
- [Authenticate with providers and Git](configuration/authentication.md)
- [Schedule background tasks](configuration/background-tasks.md)
- [Customize the interface](configuration/interface.md)
- [Choose or create a theme](configuration/themes.md)
- [Define aliases and keyboard shortcuts](configuration/keybindings.md)
- [Configure external tools](configuration/external-tools.md)

## Reference

- [Command-line interface](reference/cli.md)
- [Commands inside GitMate](reference/commands.md)
- [Keyboard shortcuts](reference/keyboard-shortcuts.md)
- [Search filters](reference/search-filters.md)
- [States and indicators](reference/states-and-indicators.md)
- [Configuration reference](reference/configuration.md)
- [Files and directories](reference/files-and-directories.md)

## Troubleshooting

- [Troubleshooting](troubleshooting/README.md)
- [Missing projects and stale data](troubleshooting/discovery.md)
- [Diagnose authentication errors](troubleshooting/authentication.md)
- [Diagnose local checkout problems](troubleshooting/local-repositories.md)
- [Diagnose synchronization problems](troubleshooting/synchronization.md)

## Development

- [Application architecture](development/architecture.md)
- [Build and test GitMate](development/testing.md)
- [Publish a release](development/releasing.md)
