#!/usr/bin/env bash
set -euo pipefail
export HOMEBREW_NO_AUTO_UPDATE=1 HOMEBREW_NO_ANALYTICS=1
(cd assets && sha256sum --check checksums.txt)
version=$(sed -n 's/^  version "\([^"]*\)"$/\1/p' assets/gitmate.rb)
test -n "$version"

# Test the two-argument tap command with the same layout as master. Only
# replace the release URL prefix so CI can install the unpublished archives.
tap=$(mktemp -d "$RUNNER_TEMP/gitmate-test.XXXXXX")
git init -q -b master "$tap"
cp -R Casks "$tap/"
sed -E "s|https://github.com/dvragulin/gitmate/releases/download/[^/]+/|file://$PWD/assets/|g" \
  assets/gitmate.rb > "$tap/Casks/gitmate.rb"
test "$(grep -c 'url "file://' "$tap/Casks/gitmate.rb")" = 4
git -C "$tap" add Casks
git -C "$tap" -c user.name=CI -c user.email=ci@example.org commit -qm "Test GitMate tap"
brew tap dvragulin/gitmate "file://$tap"
brew install --cask dvragulin/gitmate/gitmate
test "$(gitmate --version)" = "GitMate version $version"
echo "Homebrew installed GitMate $version on Linux." >> "$GITHUB_STEP_SUMMARY"
