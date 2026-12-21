# GitMate Homebrew tap

The GitMate repository is also its Homebrew tap. The [release workflow](../.github/workflows/release.yml) writes `Casks/gitmate.rb` to `master` after the first stable release and updates it with each newer release. The cask is generated from [GoReleaser configuration](../.goreleaser.yaml).

Compare the [cask version](gitmate.rb) with `gitmate --version` after upgrading.

[Installation and upgrades](../docs/en/getting-started/installation.md) · [Установка и обновление](../docs/ru/getting-started.md)
