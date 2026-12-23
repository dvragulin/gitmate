#!/usr/bin/env bash
set -euo pipefail
export GH_REPO="$GITHUB_REPOSITORY"
tag=${RELEASE_TAG:?missing release tag}
commit=$(git rev-parse HEAD)
cd assets
sha256sum --check checksums.txt

verify_tag() {
  test "$(gh api "repos/$GH_REPO/commits/$tag" --jq .sha)" = "$commit" || {
    echo "::error::Release tag moved during build"
    exit 1
  }
}
verify_tag
# Listing includes drafts for the publishing token. API failures must not be
# mistaken for an absent release.
lookup_release() {
  gh api --paginate "repos/$GH_REPO/releases?per_page=100" |
    jq -sc --arg tag "$tag" 'add | map(select(.tag_name == $tag)) | first // empty'
}
release=$(lookup_release)
if [[ -n "$release" ]]; then
  if [[ $(jq -r .draft <<< "$release") == false ]]; then
    echo "Release $tag is already published. No assets changed." >> "$GITHUB_STEP_SUMMARY"
    exit 0
  fi
  jq -e '.author.login == "github-actions[bot]"' <<< "$release" >/dev/null || {
    echo "::error::A manually created draft exists. Review it before retrying."
    exit 1
  }
else
  gh release create "$tag" --verify-tag --draft --generate-notes --title "GitMate $tag"
fi

# A retry can repair an interrupted draft. Never overwrite published assets.
gh release upload "$tag" ./* --clobber
remote=$(lookup_release)
jq -e '.draft' <<< "$remote" >/dev/null
diff -u <(printf '%s\n' * | LC_ALL=C sort) <(jq -r '.assets[].name' <<< "$remote" | LC_ALL=C sort)
for asset in *; do
  digest=$(sha256sum "$asset" | cut -d' ' -f1)
  jq -e --arg file "$asset" --arg digest "sha256:$digest" \
    'any(.assets[]; .name == $file and .digest == $digest and .state == "uploaded")' <<< "$remote" >/dev/null
done
verify_tag
gh release edit "$tag" --draft=false
echo "Published [GitMate $tag](https://github.com/$GH_REPO/releases/tag/$tag) from $commit." >> "$GITHUB_STEP_SUMMARY"
