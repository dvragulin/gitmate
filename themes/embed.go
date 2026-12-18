// Package themes holds the built-in Gitmate palettes.
package themes

import "embed"

//go:embed *.yaml
var Files embed.FS
