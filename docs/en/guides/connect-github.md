[GitMate](../../../README.md) / [Documentation](../README.md) / [Guides](../README.md#guides)

# Connect GitHub

Start with a [working local configuration](../getting-started/first-configuration.md). Quit GitMate before editing `config.yaml`.

## Add a source

GitMate defaults to `https://api.github.com`. For GitHub Enterprise specify the API base in `url`. Regular discovery requests repositories you own or can access through organization membership. The account and token must have access to those repositories. For a second account, append an entry under `instances` with a distinct name and token variable.

```yaml
github:
  instances:
    - name: github
      token_env: GITMATE_GITHUB_TOKEN
      clone_protocol: ssh
```

## Authenticate and refresh

1. [Export the API token](../configuration/authentication.md) as `GITMATE_GITHUB_TOKEN` in the shell that will run GitMate.
2. Run `gitmate check-config` and then `gitmate`.
3. Press `r` in **[1]**. Inspect the source in **[2] Status** and open `:instances` if the request fails.
4. Type `:github instance:github` to check the provider tree. Replace the instance name if you changed it.

## Verify the result

Look for a project that the account can read. Check `:starred github` separately for stars. If the catalog loads but cloning fails, [check Git authentication](../troubleshooting/authentication.md). The example uses SSH for Git operations.

[Clone a repository](clone-repositories.md) · [Starred permissions](starred-repositories.md#first-refresh)
