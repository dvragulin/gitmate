[GitMate](../../../README.md) / [Documentation](../README.md) / [Development](../README.md#development)

# Publish a release

[CI](../../../.github/workflows/ci.yml) runs on pull requests, pushes to `master` and `main`, and manual runs. The runner uses the Go version in [.go-version](../../../.go-version). CI checks formatting, modules, lint, both UI languages, tests with the race detector, history and documentation. Pull requests check local links and anchors. Trusted pushes also check external links. Documentation-only changes skip Go and packaging jobs.

Full runs upload a seven-day snapshot artifact named `gitmate`. CI installs the generated cask on Linux from the built archives using a temporary local tap. The published cask points to GitHub Releases. Each platform binary has a separate SPDX JSON software bill of materials (SBOM).

To publish a stable release, tag a commit already in `master`. Replace the example version.

```sh
git tag -a v1.2.3 -m "GitMate 1.2.3"
git push origin v1.2.3
```

[Release](../../../.github/workflows/release.yml) validates the tag, runs CI again and publishes the verified artifact. Only the release publication and tap update jobs have write access. GitHub generates release notes from merged pull requests and [label categories](../../../.github/release.yml). A retry can complete a draft owned by GitHub Actions. Published releases and manually created drafts are left unchanged. Download all assets into one directory and run `shasum -a 256 -c checksums.txt`.

## Homebrew tap

GitMate is its own tap. See [installation and upgrades](../getting-started/installation.md). After the release is public, the [tap update job](../../../.github/workflows/release.yml) checks out `master`, downloads the published `gitmate.rb` and `checksums.txt`, verifies the SHA-256 checksum and version, and commits only `Casks/gitmate.rb`. Snapshots never update the tap.

The built-in `GITHUB_TOKEN` needs permission to push to `master`. If branch rules block the push, use a pull request to add the verified cask from the published release. A failed tap update leaves the GitHub release intact. Retry the failed job once the issue is resolved. An identical cask or an older release will not create a commit.

## Verify the published version

Compare the tag with the release archive and the [tap cask](../../../Casks/gitmate.rb). The cask is updated in a separate commit. After upgrading through Homebrew, check `gitmate --version`. Open the documentation at the tag to confirm that its commands and examples match the released binary.
