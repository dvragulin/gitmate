#!/usr/bin/env bash
# Run from a checkout of master, after publishing the tagged release.
set -euo pipefail

tag=${RELEASE_TAG:?missing release tag}
[[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]
version=${tag#v}
cask=Casks/gitmate.rb
work=$(mktemp -d "$RUNNER_TEMP/gitmate-tap.XXXXXX")
trap 'rm -rf "$work"' EXIT

# Use the published asset even on reruns, where a new build may differ.
gh release download "$tag" --repo "$GITHUB_REPOSITORY" --dir "$work" \
  --pattern gitmate.rb --pattern checksums.txt
(
  cd "$work"
  grep -E '^[0-9a-f]{64}  gitmate\.rb$' checksums.txt | sha256sum --check
  grep -Fxq "  version \"$version\"" gitmate.rb
  ruby -c gitmate.rb
)

if [[ -f "$cask" ]]; then
  current=$(sed -n 's/^  version "\([0-9.]*\)"$/\1/p' "$cask")
  [[ "$current" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]
  if [[ "$current" != "$version" && $(printf '%s\n' "$version" "$current" | sort -V | tail -1) == "$current" ]]; then
    echo "Homebrew already has a newer release ($current)." >> "$GITHUB_STEP_SUMMARY"
    exit 0
  fi
fi

mkdir -p Casks
cp "$work/gitmate.rb" "$cask"
git add -- "$cask"
if git diff --cached --quiet -- "$cask"; then
  echo "Homebrew is already at $tag." >> "$GITHUB_STEP_SUMMARY"
  exit 0
fi
git -c user.name='github-actions[bot]' \
    -c user.email='41898282+github-actions[bot]@users.noreply.github.com' \
    commit -m "Update GitMate Homebrew cask to $tag" -- "$cask"
git push origin HEAD:refs/heads/master
echo "Updated Homebrew to $tag in Casks/gitmate.rb." >> "$GITHUB_STEP_SUMMARY"
