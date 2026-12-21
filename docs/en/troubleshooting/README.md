[GitMate](../../../README.md) / [Documentation](../README.md) / [Troubleshooting](../README.md#troubleshooting) · [Русский](../../ru/troubleshooting.md)

# Troubleshooting

Start with the symptom. In **[4] Progress**, press `Enter` on an operation to read its result. For source errors, inspect `:instances` and `:queue`.

| Symptom | Check |
| --- | --- |
| The catalog is empty or a project disappeared | [Discovery and visibility](discovery.md) |
| Stars are missing | [Star permissions and filters](../guides/starred-repositories.md#missing-projects) |
| Discovery works but Git fails | [Authentication](authentication.md) |
| A checkout is missing, duplicated, unlinked or offline | [Local repositories](local-repositories.md) |
| A move failed or GitMate closed during a deletion | [Recovery](local-repositories.md#recovery-after-an-interrupted-operation) |
| Fetch succeeded but the branch is still behind | [Synchronization](synchronization.md) |
| I see an unfamiliar flag or counter | [States and indicators](../reference/states-and-indicators.md) |

## Configuration errors

Close other GitMate sessions and run `gitmate check-config` in the shell you normally use. Check the directory selected by `XDG_CONFIG_HOME`. If a key or value is rejected, compare its spelling, case and indentation with the [configuration reference](../reference/configuration.md).

For a bug report, include `gitmate --version`, your operating system, the steps to reproduce and the relevant sanitized error. Remove private names, paths, URLs and tokens. See [Contributing](../../../CONTRIBUTING.md).
