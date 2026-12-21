[GitMate](../../../README.md) / [Documentation](../README.md) / [Reference](../README.md#reference)

# Search filters

Start with `/` to filter the active view. Append the same expression to a [catalog command](commands.md) to choose the view explicitly.

| Field | Match |
| --- | --- |
| `instance:` | Source name |
| `provider:` | Provider name, `gitlab` or `github` |
| `workspace:` | Workspace name |
| `path:` | Part of the local path |
| `branch:` | Part of the local branch name |
| `local:` | Whether a verified checkout exists |
| `archived:` | Provider archive flag |
| `status:` | A GitMate state or Git condition |

## Examples

| Input | Result |
| --- | --- |
| `/billing api` | Both words in names, paths, descriptions or topics |
| `/"payment gateway"` | Exact phrase |
| `/~pltfm` | Fuzzy match in the server path |
| `/instance:gitlab workspace:work` | Exact source and workspace names |
| `/provider:github local:false` | GitHub repositories without a verified local copy |
| `/branch:release !status:dirty` | Branch contains release and worktree has no changes |
| `/path:/work/ archived:false` | Assigned path contains /work/ and project is not archived |
| `:hidden path:/cicd/deploy` | Hidden checkouts whose local path contains `/cicd/deploy` |
| `:local status:local_only` | Local repositories with no `origin` |
| `:local status:unlinked` | Checkouts whose `origin` has no unique catalog match |
| `:projects status:offline` | Projects whose workspace root is unavailable |
| `:local status:no_upstream` | Open Local with a status filter |

Terms are case-insensitive and must all match. Double quotes keep spaces together. Prefix a term with `!` to exclude it. `local:` and `archived:` accept `true` or `false`. To find archived projects, first make them visible with `H` if necessary.

Supported `status:` values are `remote`, `checking`, `missing`, `queued`, `deleting`, `cloning`, `synced`, `fetching`, `pulling`, `error`, `stale`, `offline`, `local_only`, `unlinked`, `unavailable`, `archived`, `no_upstream`, `detached`, `dirty`, `outdated`, `ahead`.

[State definitions](states-and-indicators.md) · [Search and fuzzy matching](../interface/search.md)
