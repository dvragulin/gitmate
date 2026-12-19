#!/usr/bin/env bash
# Install only verified Linux x86_64 release binaries on the runner.
set -euo pipefail
case "$1" in
  gitleaks)
    asset=gitleaks/gitleaks/releases/download/v8.30.1/gitleaks_8.30.1_linux_x64.tar.gz
    digest=551f6fc83ea457d62a0d98237cbad105af8d557003051f41f3e7ca7b3f2470eb ;;
  golangci-lint)
    asset=golangci/golangci-lint/releases/download/v2.16.0/golangci-lint-2.16.0-linux-amd64.tar.gz
    digest=9bb2f6f4a1d527a30f4dbf185efcb6435e86578f3bef62eb0a476467ca15e758 ;;
  lychee)
    asset=lycheeverse/lychee/releases/download/lychee-v0.24.2/lychee-x86_64-unknown-linux-gnu.tar.gz
    digest=1f4e0ef7f6554a6ed33dd7ac144fb2e1bbed98598e7af973042fc5cd43951c9a ;;
  syft)
    asset=anchore/syft/releases/download/v1.58.0/syft_1.58.0_linux_amd64.tar.gz
    digest=8bf6b1b9f1cd0b9eaca595f8f4b45f5d2815850a5b0f78d31fac0023772d24e8 ;;
  *) exit 2 ;;
esac
dir=$(mktemp -d "$RUNNER_TEMP/tool.XXXXXX")
curl -fsSL --retry 3 "https://github.com/$asset" -o "$dir/tool.tgz"
echo "$digest  $dir/tool.tgz" | sha256sum --check
entry=$(tar -tzf "$dir/tool.tgz" | grep -Ex "(.*/)?$1")
tar -xzOf "$dir/tool.tgz" "$entry" > "$dir/$1"
chmod +x "$dir/$1"
echo "$dir" >> "$GITHUB_PATH"
