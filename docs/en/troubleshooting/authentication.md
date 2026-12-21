[GitMate](../../../README.md) / [Documentation](../README.md) / [Troubleshooting](../README.md#troubleshooting)

# Diagnose authentication errors

## The provider cannot load the catalog

Check `token_env` against the variable exported in the shell that launches GitMate. Verify the configured API URL, account permissions and network access. Restart after changing the environment and press `r` in **[1]**. Check **[2] Status** for a successful refresh. A valid configuration alone does not confirm API access.

## Clone or Fetch errors after successful discovery

Open **[4]** and press `Enter` on the failed job. Discovery uses an API token. Git uses the checkout's SSH key or HTTPS credentials. Make sure the configured protocol works without a prompt.

For an existing checkout, run these read-only commands inside its directory. Redact private URLs and credentials before sharing output.

```sh
git status --short --branch
git branch -vv
git remote get-url origin
```

After an authentication error, automatic Fetch pauses for that repository. Fix Git credentials, select the checkout and press `F`. Other failures retry after 1, 5 and 15 minutes, then hourly. See [Synchronization](synchronization.md) if the job succeeds but the branch is still behind.

Verify that Fetch finishes successfully in **[4]**. See [authentication setup](../configuration/authentication.md) if the account token works but your Git credentials still fail.
