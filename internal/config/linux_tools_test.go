package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLinuxToolDetection(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("VISUAL", "nvim")
	t.Setenv("EDITOR", "vi")
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	for _, name := range []string{"nvim", "vi", "konsole", "wl-copy", "xclip"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	helpers := Tools{Editor: Tool{Command: "code"}}
	linuxTools(&helpers)
	if helpers.Editor.Command != "nvim" || helpers.Terminal.Command != "konsole" || helpers.Browser.Command != "xdg-open" || helpers.Clipboard.Command != "wl-copy" {
		t.Fatal(helpers)
	}
	t.Setenv("WAYLAND_DISPLAY", "")
	linuxTools(&helpers)
	if helpers.Clipboard.Command != "xclip" {
		t.Fatal("expected X11 clipboard")
	}
}
