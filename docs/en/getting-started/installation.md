[GitMate](../../../README.md) / [Documentation](../README.md) / [Getting Started](../README.md#getting-started) · [Русский](../../ru/getting-started.md)

# Install and upgrade GitMate

GitMate runs on macOS and Linux. Install Git for local repository operations. The release binaries support amd64 (x86-64) and arm64 (AArch64). Check `uname -m` if you are unsure which to use.

## Homebrew

GitMate uses its repository as a Homebrew tap. Add the tap once using the full URL. Homebrew installs a prebuilt binary.

```sh
brew tap dvragulin/gitmate https://github.com/dvragulin/gitmate.git
brew install --cask dvragulin/gitmate/gitmate
gitmate --version
```

## Debian and Arch Linux

Download the package and `checksums.txt` from the **same** [release](https://github.com/dvragulin/gitmate/releases). Choose the file for your architecture. In the following commands replace the sample version and architecture with the ones you downloaded.

```sh
package=gitmate_0.0.2_linux_amd64.deb
grep -F "  $package" checksums.txt | sha256sum --check -
```

Proceed only if the result is `OK`. On Debian, run `sudo apt install "./$package"`. On Arch Linux, set `package` to the matching `.pkg.tar.zst` filename, repeat the checksum check and run `sudo pacman -U "./$package"`.

## Binary archive

Choose the `.tar.gz` archive for your platform, such as `gitmate_0.0.2_darwin_arm64.tar.gz` for Apple silicon. Compare `shasum -a 256 gitmate_0.0.2_darwin_arm64.tar.gz` with the corresponding line in `checksums.txt`. Extract `gitmate` into a directory on your `PATH`. The `_source.tar.gz` archive contains source code.

## Build from source

Install Git, Make and Go 1.26.0 or later. If you have an existing checkout, run only the last two commands from its root.

```sh
git clone https://github.com/dvragulin/gitmate.git
cd gitmate
make build
export PATH="$PWD/bin:$PATH"
```

The path change lasts for this terminal session. To install into your Go binary directory, run `go install ./cmd/gitmate`.

## Verify the installation

Run `gitmate --version` and [try the demo](quickstart.md). If a feature is missing, use `command -v gitmate` to check which executable your shell runs. Compare its version with the [tap cask](../../../Casks/gitmate.rb) or release you installed.

## Upgrade or uninstall

Quit GitMate and [back up its data](../reference/files-and-directories.md) before upgrading. For packages and archives, repeat the installation with the new release.

For Homebrew, update the tap before upgrading the cask.

```sh
brew update
brew upgrade --cask dvragulin/gitmate/gitmate
```

To uninstall, remove the cask before disconnecting the tap.

```sh
brew uninstall --cask dvragulin/gitmate/gitmate
brew untap dvragulin/gitmate
```

Removing the executable leaves your workspace directories and application data in place.
