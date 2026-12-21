[GitMate](../../../README.md) / [Documentation](../README.md) / [Reference](../README.md#reference)

# Command-line interface

Run these commands in a shell. The `gitmate` executable takes no repository path argument.

| Invocation | Result |
| --- | --- |
| `gitmate` | Open the configured catalog and start scheduled tasks |
| `gitmate demo [--language en\|ru]` | Open a read-only sample in English (default) or Russian |
| `gitmate init` | Initialize the application directory and print its location |
| `gitmate check-config` | Validate local configuration and print the configuration file path |
| `gitmate --version` | Show the build version |
| `gitmate --help` | List available options and commands |

`init` and `check-config` require access to the configuration lock. Close other GitMate sessions using that directory first. To use an independent configuration, set `XDG_CONFIG_HOME` to an absolute directory before launching any of these commands.

[Commands inside GitMate](commands.md) · [Files and directories](files-and-directories.md)
