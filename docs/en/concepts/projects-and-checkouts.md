[GitMate](../../../README.md) / [Documentation](../README.md) / [Concepts](../README.md#concepts)

# Projects, checkouts and workspaces

A **source** identifies a configured GitLab or GitHub connection. GitMate identifies a server project by source name and numeric project ID. The same repository name can appear in different groups or on different servers.

A **workspace** is a named directory that contains checkouts. An **assignment** records a workspace and relative destination. You can assign a project before cloning it. The assigned path alone does not establish that a checkout exists.

## Multiple checkouts of one project

GitMate matches a checkout’s `origin` to a unique SSH or HTTP(S) URL in the catalog. The folder name can differ from the server path. A checkout without `origin` appears as **Local only**. If the URL has no unique match, the checkout appears as **Unlinked**.

For example, the same project can have two checkouts in `work`. In the **Projects** tree, both appear under the same server group.

```text
deploy · work/deploy
deploy · work/cicd/deploy
```

Each row has its own branch, state and selection. Apply `/path:/cicd/deploy` to see only the second copy. When a single copy is visible, the tree and list omit the extra path. Panel **[3] Project** still shows the local path.

## What survives a local deletion?

A checkout has its own Git state and path. When you delete one copy, other copies keep theirs. When you delete the last copy of a known server project, its membership in **Projects** and **Starred** stays the same. A local-only repository has no server entry to show after its last copy is gone.

[Manage workspaces](../guides/manage-workspaces.md) · [Compare catalog views](../interface/views.md) · [Delete a checkout](../guides/delete-repositories.md)
