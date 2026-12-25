[GitMate](../../../README.md) / [Documentation](../README.md) / [Development](../README.md#development)

# Publish a release

A push to `master` starts [Release](../../../.github/workflows/release.yml). By default GitMate increments the patch number of the highest stable tag. For example, the next release after `v0.1.1` is `v0.1.2`. GitHub publishes one release per eligible push.

## Choose a version

For a normal patch, commit the change and push as usual. To set the exact version, put a `Release-As` line in the same commit as the change.

```sh
git commit -m "Add workspace management" -m "Release-As: 0.2.0"
git push origin master
```

This creates `v0.2.0` on that commit. The next automatic patch will be `v0.2.1`. Both `0.2.0` and `v0.2.0` are accepted. Versions must have three numeric parts, without leading zeros or prerelease suffixes. An invalid, repeated or lower override stops the run.

For a push containing multiple commits, only the tip commit controls the version. On a pull request, put the instruction in the final squash or merge commit. To distribute changes already on `master`, open **Actions → Release → Run workflow**, select **master** and enter a version. You can also push a stable tag manually on a commit in `master` that has no other release tag.

## Skip publication

Use `[skip release]` anywhere in the tip commit message to run CI without publishing.

```sh
git commit -m "Refactor internal code [skip release]"
git push origin master
```

Pushes that only change Markdown, `docs/`, `.media/` or `Casks/gitmate.rb` skip automatic version increments. An explicit `Release-As` can request a release even on an empty commit. Bot pushes and `[skip release]` take precedence. The Homebrew update never triggers another automatic release.

If a force push makes the previous tip unavailable, GitMate compares the current tree with the highest stable tag reachable from `HEAD`. This includes any earlier unreleased changes. With no reachable stable tag, it checks the entire tree. A retry of an already tagged release reuses its version.

## Build and publish

[CI](../../../.github/workflows/ci.yml) runs directly for pull requests, pushes to `main` and manual CI runs. Release calls the same workflow for `master`, manual releases and stable tags. The runner uses [.go-version](../../../.go-version). Checks cover formatting, Go modules, lint, both UI languages, tests with the race detector, release selection, history and documentation. Documentation-only changes skip Go and packaging jobs unless a release was requested.

The build job creates the proposed tag locally, builds the packages and SPDX software bills of materials, and uploads a seven-day artifact named `gitmate`. CI tests the cask on Linux from these archives using a temporary local tap. Full CI runs without a release version produce snapshots.

Release runs share a queue. After CI passes, the publication job verifies the checksums, rechecks the version and pushes the tag to the tested commit. It publishes the tested files in the same run using `GITHUB_TOKEN`. The repository must allow GitHub Actions to create release tags and publish releases. GitHub generates release notes from merged pull requests and [label categories](../../../.github/release.yml).

If publication fails, rerun the failed jobs. A retry of the latest tagged commit uses the same version and can complete a draft owned by GitHub Actions. Published assets and manually created drafts are left untouched. Download the assets into one directory and run `shasum -a 256 -c checksums.txt`.

## Homebrew tap

GitMate is its own tap. See [installation and upgrades](../getting-started/installation.md). After the release is public, the [tap update job](../../../.github/workflows/release.yml) checks out `master`, downloads the published `gitmate.rb` and `checksums.txt`, verifies the SHA-256 checksum and version, and commits only `Casks/gitmate.rb`. Snapshots never update the tap.

The built-in `GITHUB_TOKEN` needs permission to push to `master`. If branch rules block the push, use a pull request to add the verified cask from the published release. A failed tap update leaves the GitHub release intact. Retry the failed job once the issue is resolved. An identical cask or an older release will not create a commit.

## Verify the published version

Compare the tag with the release archive and the [tap cask](../../../Casks/gitmate.rb). The cask is updated in a separate commit. After upgrading through Homebrew, check `gitmate --version`. Open the documentation at the tag to confirm that its commands and examples match the released binary.
