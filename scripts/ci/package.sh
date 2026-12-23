#!/usr/bin/env bash
set -euo pipefail

goreleaser check
if [[ -n "${RELEASE_TAG:-}" ]]; then
  # Build a release from the exact tested commit without publishing a tag yet.
  [[ "$RELEASE_TAG" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]
  if ! git show-ref --verify --quiet "refs/tags/$RELEASE_TAG"; then
    git tag --no-sign "$RELEASE_TAG" HEAD
  fi
  test "$(git rev-parse "refs/tags/$RELEASE_TAG^{commit}")" = "$(git rev-parse HEAD)"
  goreleaser release --clean --skip=publish
  test "v$(jq -er .version dist/metadata.json)" = "$RELEASE_TAG"
else
  goreleaser release --clean --snapshot
fi

work=$(mktemp -d "$RUNNER_TEMP/sbom.XXXXXX")
version=$(jq -er .version dist/metadata.json)
mkdir assets
cp dist/gitmate_*.tar.gz dist/*.deb dist/*.pkg.tar.zst dist/checksums.txt assets/
cp dist/homebrew/Casks/gitmate.rb assets/
cd assets
ruby -c gitmate.rb
if [[ -n "${RELEASE_TAG:-}" ]]; then
  test "$(grep -Fc 'url "https://github.com/dvragulin/gitmate/releases/download/v#{version}/gitmate_#{version}_' gitmate.rb)" = 4
fi
tar -tzf "gitmate_${version}_source.tar.gz" "gitmate-${version}/go.mod"
for arch in amd64 arm64; do
  for os in linux darwin; do
    base="gitmate_${version}_${os}_${arch}"
    grep -Fq "$(sha256sum "$base.tar.gz" | cut -d' ' -f1)" gitmate.rb
    tar -xzOf "$base.tar.gz" gitmate > "$work/gitmate"
    SYFT_CHECK_FOR_APP_UPDATE=false syft scan "file:$work/gitmate" --quiet \
      --source-name "$base" --source-version "$version" -o "spdx-json=$base.spdx.json"
    jq -e '(.spdxVersion | startswith("SPDX-")) and (.packages | length > 1)' "$base.spdx.json" >/dev/null
  done
  base="gitmate_${version}_linux_${arch}"
  test "$(dpkg-deb -f "$base.deb" Architecture)" = "$arch"
  tar --zstd -xOf "$base.pkg.tar.zst" .PKGINFO | grep -Fx 'pkgname = gitmate'
done
dpkg-deb -x "gitmate_${version}_linux_amd64.deb" "$RUNNER_TEMP/pkg"
test "$("$RUNNER_TEMP/pkg/usr/bin/gitmate" --version)" = "GitMate version $version"

sha256sum -- gitmate.rb *.spdx.json >> checksums.txt
sha256sum --check checksums.txt
{
  echo "## GitMate $version"
  echo '| Asset | Bytes |'
  echo '| --- | ---: |'
  for file in *; do
    printf '| %s | %s |\n' "$file" "$(stat -c %s "$file")"
  done
} >> "$GITHUB_STEP_SUMMARY"
