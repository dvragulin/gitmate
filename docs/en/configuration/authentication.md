[GitMate](../../../README.md) / [Documentation](../README.md) / [Configuration](../README.md#configuration)

# Authenticate with providers and Git

GitMate uses two independent connections. An account token reads catalog metadata and stars through the provider API. System Git uses your SSH configuration or HTTPS credential helper for repository operations.

## Provide a token

Set `token_env` to the name of a variable exported in the shell that launches GitMate. Keep the token value out of YAML, URLs and shell history. For a single session in Bash or Zsh, run the first line, paste the token and press `Enter`. Then run the second line.

```sh
read -rs GITMATE_GITHUB_TOKEN
export GITMATE_GITHUB_TOKEN
```

For GitLab, use `GITMATE_GITLAB_TOKEN` on both lines. If your source uses a different variable name, use that name instead. See [GitHub](../guides/connect-github.md), [GitLab](../guides/connect-gitlab.md) and [permissions for stars](../guides/starred-repositories.md#first-refresh).

## Check each connection

Run `gitmate check-config` while GitMate is closed to validate local settings. Start GitMate and press `r` in **[1]** to test API access. Open `:instances` to inspect each result.

For SSH, load the appropriate key into your agent. For HTTPS, configure a credential helper. Check that system Git can read the repository without an interactive prompt. In an existing checkout, `git ls-remote origin HEAD` requests the remote HEAD without changing your working tree.

[Diagnose authentication errors](../troubleshooting/authentication.md)
