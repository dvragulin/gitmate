[GitMate](../../../README.md) / [Documentation](../README.md) / [Guides](../README.md#guides) · [Русский](../../ru/starred.md)

# Browse starred repositories

**★ Starred** collects repositories you starred on GitHub and GitLab, including projects outside your organizations. GitMate reads the stars of the account associated with each source token. Add or remove stars on the provider's website.

## First refresh

1. [Connect GitHub or GitLab](../getting-started/first-configuration.md#connect-a-source). If you already have a source, check its token permissions below.
2. Start GitMate and press `r` in panel **[1]**. This refreshes both the regular catalog and your stars. Check Discovery in **[2] Status** and the Starred job in `:queue`.
3. Open **★ Starred** after **Remote**, or type `:starred` and press `Enter`. Use `Tab` to switch between Tree and List.

| Provider | Access required to read stars |
| --- | --- |
| GitHub | For a fine-grained personal access token, select **User permissions → Starring → Read-only**. See [permissions for `GET /user/starred`](https://docs.github.com/en/rest/activity/starring#list-repositories-starred-by-the-authenticated-user). |
| GitLab | Use your account's personal access token with the [`read_api` scope](https://docs.gitlab.com/security/tokens/access_token_scopes/). GitMate requests [projects filtered by `starred=true`](https://docs.gitlab.com/api/projects/#list-all-projects). |

## Search and clone

| Command | Result |
| --- | --- |
| `:starred` | All visible starred projects. Clears the current search filter |
| `:starred github` | Stars across all configured GitHub sources |
| `:starred gitlab` | Stars across all configured GitLab sources |
| `:starred local` | Projects with a verified local checkout |
| `:starred remote` | Projects without a verified local checkout |
| `:starred instance:work` | Stars from the source named `work` |

For example, type `:starred github local:false` to find GitHub stars without a local checkout. Use [regular filters](../interface/search.md) after the provider name. While entering a command, press `Tab` to complete it.

Select one or more projects with `Space` and press `c`. Choose a workspace in the [Clone window](clone-repositories.md), review the destination tree and confirm. Git uses your SSH key or HTTPS credentials for cloning.

## Where projects appear

- **Projects** keeps every project from regular Discovery. A ★ marks projects that also appear in **Starred**.
- External repositories found only through **Starred** stay outside **Projects**. If regular Discovery later finds one, it appears in both views.
- **Local** shows cloned projects. A gold ★ beside the name identifies a starred project. **Remote** shows projects without a verified local checkout.
- `Space` selects a project for an operation in GitMate. It leaves the star on the server unchanged.

If you remove a star on the website and press `r`, the project leaves Starred after a successful refresh. Projects in the regular catalog remain in **Projects**. External repositories outside the catalog stay out of **Projects**. In both cases, local files remain in place.

## Automatic refresh

By default GitMate opens the cached list and refreshes stars after six hours of runtime. Stars have their own schedule. To change it, edit the `sync.starred` section of `config.yaml` and restart GitMate.

```yaml
sync:
  starred:
    enabled: true
    interval: 6h
    on_startup: false
```

Set `on_startup: true` to refresh at every launch. Set `enabled: false` for manual refreshes with `r` only. Keep the other `sync` settings unchanged. See the [example configuration](../../../configs/config.example.yaml).

## Missing projects

- **The tab is missing.** A narrow window may show only ★. Type `:starred` to open the view. If you customized [`ui.tabs`](../configuration/interface.md), add `starred` after `remote`.
- **Some stars are missing.** Type `:starred` to clear the filter. Check `:hidden` and the archive toggle `H`. Confirm that the token belongs to the account you used to star the project.
- **The catalog refreshed but stars did not.** Open `:queue`, select the **Starred** job for the affected source and press `Enter`. For access errors, check the token permissions above. GitMate keeps the last complete list for each source in SQLite. If the first request failed, there is no cached list yet.
