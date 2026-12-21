[GitMate](../../../README.md) / [Documentation](../README.md) / [Guides](../README.md#guides)

# Connect GitLab

Start with a [working local configuration](../getting-started/first-configuration.md). Quit GitMate before editing `config.yaml`.

## Add a source

Use your GitLab base URL in place of `https://gitlab.example.com`. The token must be able to read the projects you want to discover. For personal access tokens see [GitLab token scopes](https://docs.gitlab.com/security/tokens/access_token_scopes/). For a second account, append an entry under `instances` with a distinct name and token variable.

```yaml
gitlab:
  instances:
    - name: gitlab
      url: https://gitlab.example.com
      token_env: GITMATE_GITLAB_TOKEN
      clone_protocol: ssh
```

## Authenticate and refresh

1. [Export the API token](../configuration/authentication.md) as `GITMATE_GITLAB_TOKEN` in the shell that will run GitMate.
2. Run `gitmate check-config` and then `gitmate`.
3. Press `r` in **[1]**. Inspect the source in **[2] Status** and open `:instances` if the request fails.
4. Type `:gitlab instance:gitlab` to check the provider tree. Replace the instance name if you changed it.

## Verify the result

Look for a project that the account can read. Check `:starred gitlab` separately for stars. If the catalog loads but cloning fails, [check Git authentication](../troubleshooting/authentication.md). The example uses SSH for Git operations.

[Clone a repository](clone-repositories.md) · [Starred permissions](starred-repositories.md#first-refresh)
