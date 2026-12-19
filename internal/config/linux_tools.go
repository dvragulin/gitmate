package config

import (
	"os"
	"os/exec"
)

// Prefer the current desktop's helpers. Explicit YAML tools still override these defaults.
func linuxTools(tools *Tools) {
	tools.Browser = Tool{"xdg-open", []string{"{url}"}}
	tools.FileManager = Tool{"xdg-open", []string{"{path}"}}
	first := func(options ...Tool) Tool {
		for _, opt := range options {
			if _, err := exec.LookPath(opt.Command); err == nil {
				return opt
			}
		}
		return options[0]
	}
	tools.Terminal = first(
		Tool{"x-terminal-emulator", nil},
		Tool{"gnome-terminal", []string{"--working-directory", "{path}"}},
		Tool{"konsole", []string{"--workdir", "{path}"}},
		Tool{"kitty", []string{"--directory", "{path}"}},
		Tool{"alacritty", []string{"--working-directory", "{path}"}},
	)
	tools.Editor = first(tools.Editor,
		Tool{os.Getenv("VISUAL"), []string{"{path}"}},
		Tool{os.Getenv("EDITOR"), []string{"{path}"}},
		Tool{"nvim", []string{"{path}"}}, Tool{"vim", []string{"{path}"}}, Tool{"vi", []string{"{path}"}},
	)
	x := Tool{"xclip", []string{"-selection", "clipboard"}}
	wl := Tool{"wl-copy", nil}
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		tools.Clipboard = first(wl, x)
	} else {
		tools.Clipboard = first(x, wl)
	}
}
