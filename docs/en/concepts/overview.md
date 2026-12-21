[GitMate](../../../README.md) / [Documentation](../README.md) / [Concepts](../README.md#concepts)

# How GitMate builds the catalog

GitMate combines two inventories. Providers supply project metadata. Workspaces supply local checkouts. You can use either inventory on its own.

```mermaid
flowchart TD
    GitLab --> Discovery
    GitHub --> Discovery
    Discovery --> Catalog[Cached projects]
    Stars[Starred refresh] --> Catalog
    Workspaces --> Scan[Workspace scan]
    Scan --> Copies[Local checkouts]
    Catalog --> Match[Match project IDs and origin URLs]
    Copies --> Match
    Match --> Projects[Server hierarchy]
    Match --> Local[Directory hierarchy]
    Match --> Starred[Starred projects]
```

For example, `platform/services/catalog` on GitLab can live at `~/GIT/work/catalog`. In **Projects** you navigate through `platform/services`. In **Local** you navigate through `work`. Both rows describe the same checkout.

## What changes when you run an action?

| Action | Effect |
| --- | --- |
| Refresh the catalog | Update project and star metadata from a provider |
| Scan a workspace | Register local folders and check known paths |
| Hide | Change visibility in GitMate |
| Clone or Move | Create or relocate directories in a workspace |
| Fetch | Update Git references and objects in a checkout |
| Pull | Advance a local branch when a fast-forward is possible |
| Delete a checkout | Remove the selected local directory and its assignment |

Read about [projects and checkouts](projects-and-checkouts.md), [sources and discovery](discovery.md) or [background synchronization](synchronization.md).
