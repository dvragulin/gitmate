# Contributing to GitMate

## Before you start

Search existing issues for the behavior you want to change. For a bug, include the GitMate version, operating system, terminal, reproduction steps and expected result. Use [private reporting guidance](SECURITY.md) for security issues.

## Code changes

1. Read the [architecture overview](docs/en/development/architecture.md). Keep a change focused on one user-visible outcome.
2. Add a test that captures the behavior. Use `t.TempDir()` for repositories, local test servers for API responses and synthetic names throughout.
3. Follow the [build and test instructions](docs/en/development/testing.md). Review `git diff` after formatting. Run `git diff --check` before opening a pull request.
4. Explain the behavior, include the checks you ran and identify any changes to configuration or stored data.

## Documentation changes

Write the English page first and link it from the [documentation home](docs/en/README.md). Use **GitMate** for the application and `gitmate` for the executable. Match UI labels exactly. Use bold for panels and code formatting for keys, paths and commands.

- Explain a model in **Concepts**. Keep precise defaults, fields and key lists in **Reference**.
- In **Guides**, state prerequisites, identify the affected selection, describe steps and show how to verify the result. Put warnings before irreversible actions.
- In **Troubleshooting**, start with an observable symptom and give a way to confirm recovery.
- Use relative links and keep translated navigation working when moving a page. Use `gitmate demo` for captures. Check every frame for personal data.
- Run `python3 scripts/ci/check-docs.py` and the Markdown checks from the [CI workflow](.github/workflows/ci.yml). Keep the release process in the [maintainer guide](docs/en/development/releasing.md).
